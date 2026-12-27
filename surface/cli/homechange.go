package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// repositoryNamed is the path of the one repository that a person names, by
// its path or by the end of it.
func repositoryNamed(r home.Rows, name string) (string, error) {
	var found []string
	for _, x := range r.Repositories {
		if x.Path == name {
			return name, nil
		}
		if strings.HasSuffix(x.Path, "/"+name) {
			found = append(found, x.Path)
		}
	}
	switch len(found) {
	case 0:
		return "", usageError{fmt.Errorf("%s: no repository of this name in %s", name, r.Folder)}
	case 1:
		return found[0], nil
	}
	return "", usageError{fmt.Errorf("%s: more than one: %s", name, strings.Join(found, ", "))}
}

// looked opens home, reads its folder, and finds the repository.
func looked(cmd *cobra.Command, open func() (*home.Home, error), name string) (*home.Home, string, error) {
	h, err := open()
	if err != nil {
		return nil, "", err
	}
	r, err := h.Look(cmd.Context(), nil)
	if err != nil || name == "" {
		return h, "", err
	}
	path, err := repositoryNamed(r, name)
	return h, path, err
}

func newHomeClone() *cobra.Command {
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "clone <address>",
		Short: "Get the code of any repository, in its place in the folder",
		Long: `Clones a repository in <folder>/<host>/<organization>/<name>, with your own git
and your own login, and prints the folder. The address is host/path, a clone's
address, or the address of a page of the repository on its forge.`,
		Example: `  cd "$(git board home clone --folder ~/git github.com/lab-a/maps)"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			ctx, _, end := homeWork(cmd)
			dir, err := h.Clone(ctx, args[0])
			if err = end(err); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			return nil
		},
	}
	open = homeFolder(cmd)
	return cmd
}

func newHomeDeclone() *cobra.Command {
	var yes bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "declone <repository>",
		Short: "Remove a clone's code from this computer, when all of it is on its origin",
		Long: `Looks for what is on this computer only: files not committed, commits, tags
and stashes that origin does not have, worktrees, changes of the board that
were not sent. It asks origin what it has, now. When there is something, it
says what, and removes nothing. No option changes that.

Else it names the files that git ignores there, as they are in no commit, and
asks. Nothing changes on the forge.`,
		Example: `  git board home declone --folder ~/git heat-map`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, path, err := looked(cmd, open, args[0])
			if err != nil {
				return err
			}
			says := cmd.ErrOrStderr()
			stops := func(d home.Declone) error {
				if len(d.Blocks) == 0 {
					return nil
				}
				for _, b := range d.Blocks {
					line := b.Why
					if b.Where != "" {
						line = b.Where + ": " + b.Why
					}
					fmt.Fprintln(says, app.PlainLine(line))
				}
				return &app.Error{Class: app.Usage, Err: errors.New("nothing was removed: " + app.PlainLine(path) + " has what is only on this computer, or is in use")}
			}
			would, err := h.Declone(cmd.Context(), path, false)
			if err != nil {
				return err
			}
			if err := stops(would); err != nil {
				return err
			}
			if len(would.Ignored) > 0 {
				fmt.Fprintln(says, "These are in no commit, and are deleted too:")
				for _, f := range would.Ignored {
					fmt.Fprintln(says, "  "+app.PlainLine(f))
				}
			}
			if err := confirm(cmd, yes, "Remove "+app.PlainLine(would.Dir)+"?"); err != nil {
				return err
			}
			did, err := h.Declone(cmd.Context(), path, true)
			if err != nil {
				return err
			}
			return stops(did)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	open = homeFolder(cmd)
	return cmd
}

func newHomeWorktree() *cobra.Command {
	var dry bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "worktree <repository> <branch>",
		Short: "Make a worktree for a branch, with the tool that the repository uses",
		Long: `Makes a folder with a branch of its own. A repository with a wtx.toml gets it
from wtx, one with a .config/wt.toml from Worktrunk (wt), when they are
installed: they run in your terminal program. Else git makes it, beside the
clone, from origin's main branch when the branch is new.

It prints the folder that git made, or the command that runs.`,
		Example: `  git board home worktree --folder ~/git heat-map 28-read-files
  git board home worktree heat-map 28-read-files --dry-run`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, path, err := looked(cmd, open, args[0])
			if err != nil {
				return err
			}
			t, err := h.NewTree(cmd.Context(), path, args[1], !dry)
			if err != nil {
				return err
			}
			if dry || t.Terminal {
				fmt.Fprintln(cmd.OutOrStdout(), strings.Join(t.Command, " "))
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), t.Dir)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dry, "dry-run", false, "print the command, and run nothing")
	open = homeFolder(cmd)
	return cmd
}

func newHomeTidy() *cobra.Command {
	var yes bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "tidy",
		Short: "Remove the worktrees whose work is on origin's main branch",
		Long: `Lists the worktrees that are done: their last commit is on origin's main
branch, as last fetched, nothing in them is uncommitted, and no tmux pane is in
them. It asks, and removes those. Their branches stay.

A branch that was squashed when it was merged is not known to be done: its
worktree stays.`,
		Example: `  git board home tidy --folder ~/git`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			h, _, err := looked(cmd, open, "")
			if err != nil {
				return err
			}
			done, err := h.Tidy(cmd.Context(), nil)
			if err != nil {
				return err
			}
			says := cmd.ErrOrStderr()
			if len(done) == 0 {
				fmt.Fprintln(says, "No worktree is done.")
				return nil
			}
			dirs := []string{}
			for _, d := range done {
				line := d.Dir + "  " + d.Branch
				if len(d.Ignored) > 0 {
					line += "  (with files in no commit: " + strings.Join(d.Ignored, ", ") + ")"
				}
				fmt.Fprintln(says, app.PlainLine(line))
				dirs = append(dirs, d.Dir)
			}
			if err := confirm(cmd, yes, "Remove these worktrees?"); err != nil {
				return err
			}
			_, err = h.Tidy(cmd.Context(), dirs)
			return err
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	open = homeFolder(cmd)
	return cmd
}

func newHomeFork() *cobra.Command {
	var yes bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "fork <repository>",
		Short: "Fork a repository to your own account on its forge, and get the fork's code",
		Long: `Makes a copy of a repository of the folder in your own account on its forge,
which others can see there when the repository is public. Then it gets the
fork's code, with the first repository as the remote "upstream", and prints the
folder. It says where the fork goes, and asks.`,
		Example: `  git board home fork --folder ~/git maps`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, path, err := looked(cmd, open, args[0])
			if err != nil {
				return err
			}
			ctx, _, end := homeWork(cmd)
			would, err := h.Fork(ctx, path, false)
			if err = end(err); err != nil {
				return err
			}
			if err := confirm(cmd, yes, app.PlainLine("Fork "+would.From+" to "+would.To+"? This writes on the forge.")); err != nil {
				return err
			}
			ctx, _, end = homeWork(cmd)
			did, err := h.Fork(ctx, path, true)
			if err = end(err); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), did.Dir)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	open = homeFolder(cmd)
	return cmd
}

func newHomeRun() *cobra.Command {
	var yes bool
	var branch string
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "run <repository> [start|stop|install|build|test]",
		Short: "Run what a repository's own files say starts, installs, builds or tests it",
		Long: `Without a second word it lists the commands that the repository gives: of
Docker Compose, its Makefile, package.json, uv, Poetry, Go and Cargo, in its
own folder and the folders in it.

With one it shows the first such command, asks, and runs it in this terminal.
It is the repository's own code: run it for one that you trust.`,
		Example: `  git board home run --folder ~/git maps
  git board home run maps start --worktree 28-read-files`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, path, err := looked(cmd, open, args[0])
			if err != nil {
				return err
			}
			dir, err := worktreeOn(h, path, branch)
			if err != nil {
				return err
			}
			all, _, err := h.Recipes(path, dir)
			if err != nil {
				return err
			}
			line := func(r home.Recipe) string {
				out := strings.Join(r.Command, " ")
				if r.In != "" {
					out += "  (in " + r.In + ")"
				}
				if r.Does != "" {
					out += "  # " + r.Does
				}
				return app.PlainLine(out)
			}
			if len(args) == 1 {
				for _, r := range all {
					fmt.Fprintf(cmd.OutOrStdout(), "%-8s %s\n", r.What, line(r))
				}
				return nil
			}
			for _, r := range all {
				if r.What != args[1] {
					continue
				}
				if err := confirm(cmd, yes, "Run "+line(r)+"?"); err != nil {
					return err
				}
				return h.RunHere(cmd.Context(), path, dir, r.ID, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
			}
			return usageError{fmt.Errorf("%s gives no command to %s it", path, args[1])}
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	cmd.Flags().StringVar(&branch, "worktree", "", "run it in the worktree on this branch")
	open = homeFolder(cmd)
	return cmd
}

// worktreeOn is the folder of a repository's worktree on a branch, "" for
// no branch.
func worktreeOn(h *home.Home, path, branch string) (string, error) {
	if branch == "" {
		return "", nil
	}
	repo, _ := h.Repo(path)
	for _, w := range repo.Worktrees {
		if w.Branch == branch {
			return w.Dir, nil
		}
	}
	return "", usageError{fmt.Errorf("%s has no worktree on the branch %s", path, branch)}
}

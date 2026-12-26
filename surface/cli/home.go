package cli

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// newHome is home: many repositories at once (docs/plans/257-home.md).
func newHome() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "home",
		Short: "What waits for you in all the repositories of a folder",
		Long: `Reads the boards of all the repositories under a folder, from this
computer alone: nothing is fetched, no forge is asked, and no file of a
repository is changed. "git board home ls" prints it.`,
	}
	cmd.AddCommand(newHomeLs())
	return cmd
}

func newHomeLs() *cobra.Command {
	var me string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "ls [folder]",
		Short: "Print what waits, what is at work, and the repositories of a folder",
		Long: `Walks down from the folder (default: this one) to each repository, and
prints three lists:

  what waits for you, then what waits for anyone, the oldest first;
  what is at work: each worktree, and each checkout on an issue's branch;
  the repositories, with their counts, or why one is not read.

You are who board.me names in each clone. In a clone without one, you are
the login of --me.

It reads the disk alone, and changes no repository. A PostgreSQL board is
listed, not read. What it computes is kept in your user cache folder
(git-board/home), which can be deleted at any time.

A repository that is broken is a line that says why: the exit code is 0.`,
		Example: `  git board home ls ~/git
  git board home ls --json waits --jq '.waits[] | select(.yours) | .address'`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			folder := "."
			if len(args) == 1 {
				folder = args[0]
			}
			if st, err := os.Stat(folder); err != nil {
				return usageError{err}
			} else if !st.IsDir() {
				return usageError{fmt.Errorf("%s is not a folder", folder)}
			}
			if me == "" {
				me = os.Getenv("GIT_BOARD_ME")
			}
			h, err := home.New(home.Options{Folder: folder, Me: me, Panes: home.TmuxPanes})
			if err != nil {
				return err
			}
			r, err := h.Look(cmd.Context())
			if err != nil {
				return err
			}
			if js.on() {
				return js.write(cmd.OutOrStdout(), r)
			}
			printHome(cmd.OutOrStdout(), r)
			return nil
		},
	}
	cmd.Flags().StringVar(&me, "me", "", "the login that is you in a clone without a board.me (env GIT_BOARD_ME)")
	js = addJSON(cmd, "print the lists as JSON", jsonFields(home.Rows{}), true)
	return cmd
}

// printHome prints the lists. Every text comes from a repository: none
// moves the cursor or hides another.
func printHome(out io.Writer, r home.Rows) {
	list := func(title string, rows [][]string) {
		if len(rows) == 0 {
			return
		}
		fmt.Fprintln(out, title)
		for _, row := range rows {
			for i := range row {
				row[i] = app.PlainLine(row[i])
			}
			row[0] = "  " + row[0]
		}
		writeColumns(out, rows)
		fmt.Fprintln(out)
	}
	step := func(s *home.Step) string {
		if s == nil {
			return ""
		}
		return fmt.Sprintf("%d/%d %s", s.Number, s.Of, s.Name)
	}
	day := func(t time.Time) string { return t.Local().Format(time.DateOnly) }

	var yours, anyone [][]string
	for _, w := range r.Waits {
		row := []string{w.Address, clip(w.Title), step(w.Step), "since " + day(w.Since), w.What}
		if w.Yours {
			yours = append(yours, row)
		} else {
			anyone = append(anyone, row)
		}
	}
	list("Waits for you", yours)
	list("Waits for anyone", anyone)

	var work [][]string
	for _, c := range r.Work {
		name, last, who := c.Repository, "", c.Agent
		if c.Address != "" {
			name = c.Address
		}
		if c.Commit != nil {
			last = day(c.Commit.At) + " " + clip(c.Commit.Subject)
		}
		if c.Terminal {
			if who != "" {
				who += ", "
			}
			who += "terminal open"
		}
		branch := c.Branch
		if branch == "" {
			branch = "(no branch)"
		}
		work = append(work, []string{name, clip(c.Title), step(c.Step), branch, who, last})
	}
	list("At work", work)

	var repos [][]string
	for _, x := range r.Repositories {
		var what string
		if x.State == home.Read {
			what = fmt.Sprintf("%d open, %d for you, %d for anyone", x.Open, x.Yours, x.Anyone)
			if x.Reason != "" {
				what += ": " + x.Reason
			}
		} else if what = x.Reason; x.State == home.Broken {
			what = "broken: " + what
		}
		repos = append(repos, []string{x.Path, what})
	}
	list("Repositories", repos)
	if len(repos) == 0 {
		fmt.Fprintf(out, "No repository under %s.\n", app.PlainLine(r.Folder))
	}
	if r.Cut != "" {
		fmt.Fprintln(out, "Not all is here: "+app.PlainLine(r.Cut)+".")
	}
	if len(repos) > 0 {
		fmt.Fprintln(out, "From this computer, without pull requests.")
	}
}

// clip is a title short enough for a column.
func clip(s string) string {
	if r := []rune(app.PlainLine(s)); len(r) > 50 {
		return string(r[:49]) + "…"
	}
	return s
}

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// The commands of home that ask a forge (ADR 0026).
// They read there, and never write: home sync (synclook.go) does, after a yes.

// homeWork is the context of a command that Ctrl-C stops between two
// writes, and what it says on the way: on a terminal, one line.
func homeWork(cmd *cobra.Command) (ctx context.Context, tell func(what string, done, total int), end func(error) error) {
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	out := cmd.ErrOrStderr()
	shows, on := isTerminal(out), false
	return ctx, func(what string, done, total int) {
			if shows {
				on = true
				fmt.Fprintf(out, "\r\x1b[K%s %d of %d", what, done, total)
			}
		}, func(err error) error {
			if on {
				fmt.Fprint(out, "\r\x1b[K")
				on = false
			}
			if err != nil && ctx.Err() != nil && errors.Is(err, context.Canceled) {
				err = errors.New("stopped: nothing is broken, and git board home refresh goes on")
			}
			stop()
			return err
		}
}

func newHomeAdd() *cobra.Command {
	var kind string
	var yes bool
	var js *jsonOut
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "add <host/organization>",
		Short: "Add a GitHub organization, a GitLab group or your account to a folder",
		Long: `Asks the forge which repositories an organization has, a group with its
subgroups, or your own account. Then it says what it will do, and does it
when you say yes:

  a folder for each repository that you have not cloned, at
  <folder>/<host>/<path>: a git repository with its origin, and no code;
  the boards of all of them, fetched, and the issues of those without one.

Nothing is written on the forge. Your clones are found by their origin and
stay as they are: what is new for their boards is kept beside them, in your
user cache folder. An archived repository is listed, without a folder.

The login is the one that git board finds for the forge: git's credential
helper, gh, or GITHUB_TOKEN and GITLAB_TOKEN. It goes to that host alone, and
no file has it. The list of your organizations is in
~/.config/git-board/home.toml. Stopped on the way, "git board home refresh"
goes on.`,
		Example: `  git board home add --folder ~/git github.com/lab-a
  git board home add --folder ~/git --kind gitlab git.example.org/lab-a/maps`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			o, err := home.ParseOrganization(args[0], kind)
			if err != nil {
				return err
			}
			ctx, tell, end := homeWork(cmd)
			a, err := h.LookAt(ctx, o, func(done, total int) { tell("looking for boards:", done, total) })
			if err = end(err); err != nil {
				return err
			}
			says := cmd.ErrOrStderr()
			fmt.Fprintln(says, a.Says())
			for _, x := range a.Refused {
				fmt.Fprintln(says, "no folder: "+x)
			}
			if err := confirm(cmd, yes, "Add "+a.Place+"?"); err != nil {
				return err
			}
			ctx, tell, end = homeWork(cmd)
			err = h.Add(ctx, a, func(done, total int) { tell("making folders:", done, total) })
			var did []home.Refreshed
			if err == nil {
				did, err = h.Refresh(ctx, a.Place, func(_ string, done, total int) { tell("fetching boards:", done, total) })
			}
			if err = end(err); err != nil {
				return err
			}
			if js.on() {
				sayWrong(cmd, did)
				return js.write(cmd.OutOrStdout(), a)
			}
			sayRefreshed(cmd, did)
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().StringVar(&kind, "kind", "", "the kind of forge: github, gitlab or forgejo (default: what the host's name says)")
	cmd.Flags().BoolVar(&yes, "yes", false, "don't ask")
	_ = cmd.RegisterFlagCompletionFunc("kind", cobra.FixedCompletions([]string{"github", "gitlab", "forgejo"}, cobra.ShellCompDirectiveNoFileComp))
	js = addJSON(cmd, "print what it did as JSON", jsonFields(home.Adding{}), true)
	return cmd
}

func sayRefreshed(cmd *cobra.Command, did []home.Refreshed) {
	for _, r := range did {
		fmt.Fprintln(cmd.OutOrStdout(), app.PlainLine(r.Says()))
	}
	sayWrong(cmd, did)
}

// sayWrong says how old an answer is: a forge that fails is no failure of
// the command, as the disk has the rest.
func sayWrong(cmd *cobra.Command, did []home.Refreshed) {
	for _, r := range did {
		if why := r.Wrong(); why != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), app.PlainLine(why))
		}
		if r.Later != "" {
			fmt.Fprintln(cmd.ErrOrStderr(), app.PlainLine(r.Place+": "+r.Later))
		}
	}
}

func newHomeRm() *cobra.Command {
	var yes bool
	var js *jsonOut
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "rm <host/organization>",
		Short: "Take an organization out of a folder",
		Long: `Deletes the folders that home made for the organization and that have nothing
of yours, and what home read of it. It says first how many, and asks.

A folder stays when it has code, another file, a setting that you changed, or
a change of its board that was not sent: each is named, with the reason. Your
clones stay as they are. Nothing is asked of the forge, and nothing changes
there.`,
		Example: `  git board home rm --folder ~/git github.com/lab-a`,
		Args:    cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return homePlaces(open)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			if err := h.StandAside(); err != nil {
				return err
			}
			ctx, tell, end := homeWork(cmd)
			would, err := h.Remove(ctx, args[0], false, func(done, total int) { tell("looking at folders:", done, total) })
			if err = end(err); err != nil {
				return err
			}
			says := cmd.ErrOrStderr()
			stays := func(r home.Removing) {
				for _, k := range r.Kept {
					fmt.Fprintln(says, app.PlainLine("stays: "+k.Path+": "+k.Why))
				}
			}
			fmt.Fprintln(says, app.PlainLine(would.Says()))
			stays(would)
			if err := confirm(cmd, yes, "Remove "+would.Place+"?"); err != nil {
				return err
			}
			ctx, tell, end = homeWork(cmd)
			did, err := h.Remove(ctx, would.Place, true, func(done, total int) { tell("deleting folders:", done, total) })
			err = end(err)
			if fmt.Sprint(did.Kept) != fmt.Sprint(would.Kept) { // it is another list than the one said before
				stays(did)
			}
			if err != nil {
				return err
			}
			if js.on() {
				if err := js.write(cmd.OutOrStdout(), did); err != nil {
					return err
				}
			}
			if did.Stays != "" {
				return errors.New(app.PlainLine(did.Stays))
			}
			if js.on() {
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %s: %d folders deleted, %d stay\n", did.Place, did.Folders, len(did.Kept))
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().BoolVar(&yes, "yes", false, "don't ask")
	js = addJSON(cmd, "print what it did as JSON", jsonFields(home.Removing{}), true)
	return cmd
}

// homePlaces completes the folder's organizations.
func homePlaces(open func() (*home.Home, error)) ([]string, cobra.ShellCompDirective) {
	h, err := open()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return h.Places(), cobra.ShellCompDirectiveNoFileComp
}

func newHomeRefresh() *cobra.Command {
	var js *jsonOut
	var alone string
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "refresh [host/organization]",
		Short: "Fetch what is new in the organizations of a folder",
		Long: `Asks the forge of each organization that you added (git board home add), or
of the one you name, which repositories it has, and fetches their boards. It
only reads there. A repository without a board is looked at once a day, and its
issues are read from the forge: first the lists, then the comments. Home uses
half of the forge's limit at most. What is left is said, and the next refresh
goes on there.

What comes goes in the folders that home made. For a clone of yours it goes in
your user cache folder: the clone does not change, and home shows both joined.

A forge that does not answer, or asks to wait, stops no other: a line on stderr
says why and how old the state is that you see. The exit code is then 0.

--alone, on or off, says whether the page and the app do it by themselves every 15
minutes. The command then refreshes nothing.`,
		Example: `  git board home refresh --folder ~/git
  git board home refresh --folder ~/git github.com/lab-a`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return homePlaces(open)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			if alone != "" {
				if alone != "on" && alone != "off" {
					return usageError{errors.New("--alone is on or off")}
				}
				if err := home.RefreshAlone(cmd.Context(), alone == "on"); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), map[string]string{"on": "The organizations are refreshed every 15 minutes, by a page that you look at and by the app.", "off": "The organizations are refreshed when you ask."}[alone])
				return nil
			}
			ctx, tell, end := homeWork(cmd)
			did, err := h.Refresh(ctx, strings.Join(args, ""), func(place string, done, total int) { tell(place+":", done, total) })
			if err = end(err); err != nil {
				return err
			}
			if js.on() {
				sayWrong(cmd, did)
				return js.write(cmd.OutOrStdout(), did)
			}
			if len(did) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No organization in this folder: git board home add adds one.")
			}
			sayRefreshed(cmd, did)
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().StringVar(&alone, "alone", "", "on or off: whether the page and the app refresh by themselves, every 15 minutes")
	js = addJSON(cmd, "print what it did as JSON", jsonFields(home.Refreshed{}), true)
	return cmd
}

func newHomeGet() *cobra.Command {
	var yes bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "get <host/path>",
		Short: "Get the code of a repository that home lists, or of a whole organization",
		Long: `Fetches the code of a repository of an organization that you added, in the
folder that home made for it, and checks out its default branch. It prints
the folder. From then on the folder is yours, as after a git clone: home
writes there no more. An archived repository gets its folder now.

With the name of an organization it says how many repositories have no code
here and how much that is, and gets them all when you say yes. The archived
ones stay out.`,
		Example: `  cd "$(git board home get --folder ~/git github.com/lab-a/project)"
  git board home get --folder ~/git github.com/lab-a --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			ctx, tell, end := homeWork(cmd)
			if w, err := h.Wants(ctx, args[0]); err == nil {
				if fmt.Fprintln(cmd.ErrOrStderr(), w.Says()); w.Repositories > 0 {
					if err = confirm(cmd, yes, "Get it all?"); err == nil {
						err = h.GetAll(ctx, w.Place, func(done, total int) { tell("repositories got", done, total) })
					}
				}
				return end(err)
			}
			dir, err := h.Get(ctx, args[0])
			if err = end(err); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			return nil
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().BoolVar(&yes, "yes", false, "don't ask, for an organization")
	return cmd
}

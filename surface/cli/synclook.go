package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// syncForHome is the whole sync of this folder's repository in two processes,
// for git board home sync, which asks one question about many boards. The look
// prints what a sync would send (app.Looked), and writes nothing. asLooked
// takes that look's promise on stdin: it sends what the look showed, and
// prints what waits. What it does on the way is told to nobody.
func syncForHome(cmd *cobra.Command, asLooked bool) error {
	ctx := cmd.Context()
	var sending *app.Sending
	if asLooked {
		data, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return err
		}
		if sending, err = app.Promised(data); err != nil {
			return err
		}
	}
	b, err := app.Open(ctx, ".", app.Options{Who: true, Notice: func(format string, args ...any) { fmt.Fprintf(cmd.ErrOrStderr(), format+"\n", args...) }})
	if err != nil {
		return fmt.Errorf("opening: %w", err)
	}
	defer b.Close()
	tables, err := b.Forges(ctx, func(string) {})
	if err != nil {
		return err
	}
	w := app.Whole{Remote: "origin"}
	var left []app.SendingLeft
	if hasSyncOn(tables) {
		w.Forges = func(ctx context.Context) error {
			fs, err := b.OpenForges(ctx, tables)
			if err != nil {
				return err
			}
			_, err = b.SyncForges(ctx, app.WaySync, app.ForgeRun{Forges: fs, Sending: w.Sending, See: func(e app.SyncEvent) { left = leftOut(left, e) }})
			return err
		}
	}
	var answer any
	if asLooked {
		if w.Sending = sending; !b.MaySend(w) {
			w.Sending = nil
		}
		if err := b.SyncWhole(ctx, w); err != nil {
			return err
		}
		answer = append([]string{}, app.EndWords(w.Sending, left)...)
	} else {
		s := app.NewSending()
		if b.MaySend(w) {
			if s, err = lookWhole(ctx, b, w, tables, app.ForgeRun{}); err != nil {
				return err
			}
		}
		if answer, err = s.Look(); err != nil {
			return err
		}
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(answer)
}

func newHomeSync() *cobra.Command {
	var yes, check bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "sync <host/organization>",
		Short: "Sync all the boards of an organization, both ways",
		Long: `Syncs each board of an organization that you added, as git board sync does in
its folder: a git pull, the forges whose sync is on, then a git push. It first
looks at all of them, and writes nothing. It then says how many boards there
are, and which of them write on the issues of a forge, with who can read them
there, and asks once. Only what it showed goes there: what is newer waits for
the next sync.

Boards of repositories without code here are synced too. Archived repositories
and boards that are not kept in git stay out. One that fails holds no other up.
In a script, with no terminal to ask at, it writes nothing and exits 2: pass
--yes. --check only looks.`,
		Example: `  git board home sync --folder ~/git github.com/lab-a
  git board home sync --folder ~/git github.com/lab-a --check`,
		Args: cobra.ExactArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return homePlaces(open)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := open()
			if err != nil {
				return err
			}
			ctx, tell, end := homeWork(cmd)
			s, err := h.LookAtSync(ctx, args[0], func(done, total int) { tell("boards looked at:", done, total) })
			if err != nil {
				return end(err)
			}
			out := cmd.ErrOrStderr()
			if shows := isTerminal(out); shows {
				fmt.Fprint(out, "\r\x1b[K")
			}
			for _, x := range s.Sends {
				fmt.Fprintln(out, app.PlainLine(x.Repository))
				fmt.Fprintln(out, strings.Join(x.Lines, "\n"))
				if check {
					fmt.Fprintln(out, strings.Join(x.Details, "\n"))
				}
			}
			for _, f := range s.Failed {
				fmt.Fprintln(out, "not looked at:", f)
			}
			fmt.Fprintln(out, s.Says())
			if check || s.Boards == 0 {
				return end(nil)
			}
			if err := confirm(cmd, yes, "Sync them?"); err != nil {
				return end(err)
			}
			notes, err := h.SyncAll(ctx, s, func(done, total int) { tell("boards synced:", done, total) })
			if err = end(err); err != nil && errors.Is(ctx.Err(), context.Canceled) {
				err = errors.New("stopped: the boards that were synced stay so, and the next sync goes on")
			}
			for _, n := range notes {
				fmt.Fprintln(out, n)
			}
			if err == nil {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %d synced\n", s.Place, s.Boards)
			}
			return err
		},
	}
	open = homeFolder(cmd)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "sync without the question")
	cmd.Flags().BoolVar(&check, "check", false, "only look, with each write that a sync would make: write nothing")
	return cmd
}

// program is the path of this program, for what home starts; "" when the
// system doesn't say.
func program() string {
	self, _ := os.Executable()
	return self
}

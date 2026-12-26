package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

// The forges alone: GitHub's and GitLab's issues, a translation of the
// board made both ways, as v1's git board forge. No git step.

func newForge() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "forge",
		Short: "The forges alone: pull, push or sync their issues, with no git step",
		Long: `The forges alone: the issues on GitHub and GitLab, which git board sync
moves between its git pull and its git push. These run that step on its
own, one way or both, with the forges of .git-board.toml, or those found
in the git remotes, whose sync is on.`,
	}
	cmd.AddCommand(
		newForgeWay(app.WayPull, "Take the forges' changes, and send nothing",
			`Take the forges' changes: new issues and comments, edits, closings. Nothing
goes to a forge.`),
		newForgeWay(app.WayPush, "Send this clone's changes to the forges, and take nothing",
			`Send this clone's changes to the forges. Nothing comes back from them. A
forge this repository never synced with, or 50 creations or more on one,
gets no issue created without --allow-create.

`+asksHelp),
		newForgeWay(app.WaySync, "Take the forges' changes, then send this clone's",
			`Take the forges' changes, then send this clone's: the forge step of git
board sync, alone. Creations wait for consent as push says.

`+asksHelp),
		newForgeBackup(), newForgeStatus(), newForgeLogin(),
	)
	return cmd
}

// asksHelp says, in a command's help, that it asks before it sends.
const asksHelp = `It first says what it sends, and who can read it there, then asks; it
sends only what it showed. --yes sends without a question, but not a text
that names a private project: that one waits for a person. With no terminal
to ask at, no --yes, and something to send, it writes nothing and exits 2.`

func newForgeWay(way app.Way, short, long string) *cobra.Command {
	var check, allowCreate, yes bool
	cmd := &cobra.Command{
		Use:   string(way),
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, ctx := cmd.OutOrStdout(), cmd.Context()
			b, err := open(cmd, true)
			if err != nil {
				return err
			}
			defer b.Close()
			tables, err := b.Forges(cmd.Context(), func(s string) { fmt.Fprintln(out, s) })
			if err != nil {
				return err
			}
			fs, err := b.OpenForges(cmd.Context(), tables)
			if err != nil {
				return err
			}
			say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
			for _, t := range tables { // a way that states the other direction is told, not silently skipped
				switch {
				case way == app.WayPull && t.Direction() == forge.WayPush:
					say("%s is a backup (way push): nothing is pulled from it", t.Name)
				case way == app.WayPush && t.Direction() == forge.WayPull:
					say("%s is read-only (way pull): nothing is pushed to it", t.Name)
				}
			}
			run, way := app.ForgeRun{Forges: fs, AllowCreate: allowCreate, DryRun: check}, way
			if way != app.WayPull && !check && !yes {
				if way, err = askForges(cmd, b.Board, way, &run); err != nil {
					return err
				}
				cmd.SetContext(b.Kernel.Snapshot(ctx)) // the board as it is after the answer
			}
			var left []app.SendingLeft
			err = forgeWay(cmd, b.Board, way, run, say, func(e app.SyncEvent) { left = leftOut(left, e) })
			if err == nil && check {
				say("checked: nothing written")
			} else if err == nil {
				say("done")
			}
			for _, l := range app.EndWords(run.Sending, left) {
				say("%s", l)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "the dry run: say what it would do, write nothing")
	cmd.Flags().BoolVar(&allowCreate, "allow-create", false, "create issues on a forge never synced with, or 50 or more on one")
	if way != app.WayPull {
		cmd.Flags().BoolVarP(&yes, "yes", "y", false, yesUsage)
	}
	return cmd
}

// askForges checks what run would send, one way, and asks. It answers the
// way the person chose, and gives run its summary.
func askForges(cmd *cobra.Command, b *app.Board, way app.Way, run *app.ForgeRun) (app.Way, error) {
	asker, check := newSendAsker(cmd), *run
	check.DryRun, check.Sending = true, app.NewSending()
	err := asker.look("", func(ctx context.Context) error {
		_, err := b.SyncForges(ctx, way, check)
		return err
	})
	if err != nil {
		return way, err
	}
	run.Sending = check.Sending
	if run.Sending.Nothing() {
		return way, nil // no question; the run still sends nothing newer
	}
	a, err := asker.ask(run.Sending, "", way == app.WaySync)
	if a == receiveOnly {
		way, run.Sending = app.WayPull, nil
	}
	return way, err
}

// forgeWay runs one way of the forge step, each event told in a line,
// and heard by also, when it is not nil.
func forgeWay(cmd *cobra.Command, b *app.Board, way app.Way, run app.ForgeRun, say func(format string, a ...any), also func(app.SyncEvent)) error {
	run.See = func(e app.SyncEvent) {
		if e.What == "progress" {
			return
		}
		if also != nil {
			also(e)
		}
		name := ""
		if e.Issue != "" {
			name = b.EventIssue(cmd.Context(), e.Issue)
		}
		line := e.Text(run.DryRun, name)
		if e.What == "held" {
			line += " (--allow-create)"
		}
		if line != "" {
			say("  %s: %s", app.PlainLine(e.Forge), app.PlainLine(line)) // a title of the forge's: it must not redraw the next question
		}
	}
	_, err := b.SyncForges(cmd.Context(), way, run)
	return err
}

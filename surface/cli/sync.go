package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

func newSync() *cobra.Command {
	var remote, migrate, alone string
	var only []string
	var check, gitOnly, allowCreate, receive, yes, look, asLooked bool
	cmd := &cobra.Command{
		Use:   "sync [path...]",
		Short: "Sync the issues: git, the forges, then git again",
		Long: `Sync the issues of one or more repositories: a git pull from the remote,
the forge sync of every forge whose sync is on, then a git push to the
remote, which numbers the issues origin has. A failed pull stops the
steps after it; a failed forge step is told, and the push still runs; a
forge that can't be read is left out, told, and the others go on.
Without the remote, the git steps are skipped. --git syncs with git
alone: git board pull, then git board push. --check runs the same steps
and writes nothing: a fetch and compare, the forges' dry run, the
Project's check. A check goes on past a failed fetch.

A sync that would write on a forge or on the GitHub Project first says
what it sends, and who can read it there, then asks. Only what it
showed goes there: a change made since waits for the next sync. The git
push at the end sends the whole board, that change too. [r]eceive only is
--receive. With nothing to send it asks nothing, and so does --git. --yes
sends without a question, but not a text that names a private project to a
forge that others can read: that one waits for a person. In a script, with no terminal to ask at, a sync
with something to send writes nothing and exits 2: pass --yes. A board kept
outside plain git can't be looked at first: it always asks, so a script
there passes --yes even with nothing to send. --migrate never asks.

--receive takes the changes of the others and sends nothing: a git pull,
the forges' changes and the GitHub Project's. Nothing is written on a forge
or on the Project, and nothing is pushed.

--alone, on or off, says whether git-board reads the forges by itself in this
clone: as the page or the TUI opens, then every 15 minutes while it is open. That
takes in what changed there and sends nothing. The command then syncs nothing.

--migrate <field> moves a field's values to the home its forge mappings
now name, once a mapping changed and a sync ran: the old labels off the
forge's issues, and the assignees set when they are the new home.

A forge this repository never synced with, or 50 creations or more on
one, gets no issue created without --allow-create.

--only <parts> runs some parts of the forges' sync, and leaves the others
for the next sync: pull-changes (the forge issues that changed, pulled
into their issues), pull-new (the forge issues new to the board), create
(the issues created on a forge), send (the changes sent to the linked
forge issues). --only pull-changes,pull-new pushes nothing to the forges.
The Project pulls with a pull part, and is written to with send. A
release is published with send. --check counts each part, and says the issues of each.

Each path is a directory of a git repository (the current directory if
none given), synced in turn: a failure on one doesn't stop the others.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if look || asLooked {
				return syncForHome(cmd, asLooked)
			}
			if alone != "" {
				return setAlone(cmd, alone)
			}
			paths := args
			if len(paths) == 0 {
				paths = []string{"."}
			}
			out := cmd.OutOrStdout()
			parts, err := app.ParseParts(only)
			if err != nil {
				return err
			}
			if receive && migrate != "" {
				return usageError{errors.New("--migrate writes on the forges: --receive sends nothing")}
			}
			if receive {
				if err := app.ReceivesOnly(parts); err != nil {
					return err
				}
			}
			asker := newSendAsker(cmd)
			if yes {
				asker = nil
			}
			var failed, declined []string
			refused := false
			for _, path := range paths {
				one := func() error {
					return syncOne(cmd, out, path, remote, app.ForgeRun{AllowCreate: allowCreate, DryRun: check, Only: parts}, gitOnly, receive, asker)
				}
				if migrate != "" {
					one = func() error { return migrateOne(cmd, out, path, migrate) }
				}
				err := one()
				if err == nil {
					continue
				}
				if errors.Is(err, errInterrupted) { // the paths after it too
					return err
				}
				fmt.Fprintf(out, "%s: %s\n", path, app.NoCredentials(err.Error()))
				if errors.Is(err, errNotConfirmed) {
					declined = append(declined, path)
					continue
				}
				refused = refused || errors.Is(err, errNoOneToAsk)
				failed = append(failed, path)
			}
			switch {
			case len(failed) > 0:
				err := fmt.Errorf("sync failed for %d of %d repo(s): %v", len(failed), len(paths), failed)
				if refused {
					return usageError{fmt.Errorf("%w; --yes sends without a question", err)}
				}
				return err
			case len(declined) > 0:
				return fmt.Errorf("not synced, as you answered: %v", declined)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&remote, "remote", "origin", "git remote to pull from / push to")
	cmd.Flags().BoolVar(&check, "check", false, "the dry run: say what a sync would do, write nothing")
	cmd.Flags().BoolVar(&gitOnly, "git", false, "sync with git alone: pull, then push")
	cmd.Flags().StringVar(&migrate, "migrate", "", "move one field's values to the home its forge mappings name: the old labels off the forge, the assignees set")
	cmd.Flags().BoolVar(&allowCreate, "allow-create", false, "create issues on a forge never synced with, or 50 or more on one")
	cmd.Flags().StringSliceVar(&only, "only", nil, "the parts the sync runs, the others left for the next: pull-changes, pull-new, create, send")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, yesUsage)
	cmd.Flags().BoolVar(&receive, "receive", false, "only receive: write nothing on a forge or the Project, push nothing")
	cmd.Flags().StringVar(&alone, "alone", "", "on or off: read the forges by itself, every 15 minutes, while the page or the TUI is open")
	cmd.Flags().BoolVar(&look, "look", false, "for git board home sync")
	cmd.Flags().BoolVar(&asLooked, "as-looked", false, "for git board home sync")
	_, _ = cmd.Flags().MarkHidden("look"), cmd.Flags().MarkHidden("as-looked")
	return cmd
}

// syncOne is the whole sync of the repository at path, each step told.
// run says the forges' run: its consent, its check and its parts; receive
// sends nothing. asker asks before a sync that sends; nil doesn't.
func syncOne(cmd *cobra.Command, out io.Writer, path, remote string, run app.ForgeRun, gitOnly, receive bool, asker *sendAsker) error {
	if at, err := os.Stat(path); err != nil || !at.IsDir() {
		return fmt.Errorf("%s: there is no such folder", path)
	}
	check := run.DryRun
	ctx := cmd.Context()
	b, err := app.Open(ctx, path, app.Options{Who: true,
		Notice: func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }})
	if err != nil {
		return fmt.Errorf("opening: %w", err)
	}
	defer b.Close()
	say := func(format string, a ...any) { fmt.Fprintf(out, path+": "+format+"\n", a...) }
	labels := map[string]string{app.StepPull: "git pull from " + remote, app.StepForges: "the forges",
		app.StepProject: "the GitHub Project", app.StepPush: "git push to " + remote, app.StepPlace: "the private place of the findings", app.StepCopies: "the copies"}
	if check {
		labels[app.StepPull] = "git fetch from " + remote
	}
	w := app.Whole{Remote: remote, DryRun: check, NoProject: gitOnly, Only: run.Only, Receive: receive, Step: func(name, state, note string) {
		switch {
		case state == "running":
			say("%s...", labels[name])
		case state == "failed":
			say("%s failed: %s", labels[name], note)
		case state == "skipped" && gitOnly && (name == app.StepForges || name == app.StepProject):
		case state == "skipped":
			say("%s: skipped, %s", labels[name], note)
		case note != "":
			say("%s: %s", labels[name], note)
		}
	}}
	var tables []forge.Table
	if !gitOnly {
		if tables, err = b.Forges(ctx, func(s string) { fmt.Fprintln(out, s) }); err != nil {
			return err
		}
	}
	parts := map[app.Part]int{}
	var left []app.SendingLeft
	if hasSyncOn(tables) {
		w.Forges = func(ctx context.Context) error {
			fs, err := b.OpenForges(ctx, tables)
			if err != nil {
				return err
			}
			way := app.WaySync
			if w.Receive {
				way = app.WayPull
			}
			run.Forges, run.Only, run.Sending = fs, w.Only, w.Sending
			return forgeWay(cmd, b, way, run, say, func(e app.SyncEvent) {
				parts[e.Part]++
				left = leftOut(left, e)
			})
		}
	}
	if asker != nil && b.MaySend(w) {
		if err := askWhole(b, &w, tables, run, path+": ", asker); err != nil {
			return err
		}
	}
	err = b.SyncWhole(ctx, w)
	end := func() {
		for _, l := range app.EndWords(w.Sending, left) {
			say("%s", l)
		}
	}
	if err != nil {
		end()
		return err
	}
	if check {
		if w.Forges != nil {
			say("parts: %d pull-changes, %d pull-new, %d create, %d send: run some with --only",
				parts[app.Parts[0]], parts[app.Parts[1]], parts[app.Parts[2]], parts[app.Parts[3]])
		}
		say("checked: nothing written")
	} else if w.Receive {
		say("received: nothing sent")
	} else {
		say("synced")
	}
	end()
	return nil
}

// askWhole checks what the whole sync w would send and asks; w is then the
// sync the person chose: this summary's, or one that only receives.
func askWhole(b *app.Board, w *app.Whole, tables []forge.Table, run app.ForgeRun, prefix string, asker *sendAsker) error {
	var s *app.Sending
	if err := asker.look(prefix, func(ctx context.Context) (err error) {
		s, err = lookWhole(ctx, b, *w, tables, run)
		return err
	}); err != nil {
		return err
	}
	w.Sending = s
	if s.Nothing() {
		return nil // no question; the sync still sends nothing newer
	}
	pulls := app.Pulls(w.Only)
	a, err := asker.ask(s, prefix, w.Only == nil || len(pulls) > 0)
	if err != nil {
		return err
	}
	if a == receiveOnly {
		w.Receive, w.Only, w.Sending = true, pulls, nil
	}
	return nil
}

// lookWhole is what the whole sync check would send. It writes nothing.
func lookWhole(ctx context.Context, b *app.Board, check app.Whole, tables []forge.Table, run app.ForgeRun) (*app.Sending, error) {
	s := app.NewSending()
	forges := check.Forges != nil
	check.DryRun, check.Sending, check.Step = true, s, nil
	if forges {
		check.Forges = func(ctx context.Context) error {
			fs, err := b.OpenForges(ctx, tables)
			if err != nil {
				return err
			}
			run.Forges, run.DryRun, run.Sending = fs, true, s
			_, err = b.SyncForges(ctx, app.WaySync, run)
			return err
		}
	}
	return s, b.SyncWhole(ctx, check)
}

// leftOut adds the forge an event says the run left out.
func leftOut(left []app.SendingLeft, e app.SyncEvent) []app.SendingLeft {
	if e.What != "left" {
		return left
	}
	return append(left, app.SendingLeft{Name: e.Forge, Why: e.Line})
}

// migrateOne is sync --migrate: the migration a forge mapping's change
// needs after its first sync run (app.MigrateField), each forge told.
func migrateOne(cmd *cobra.Command, out io.Writer, path, field string) error {
	b, err := app.Open(cmd.Context(), path, app.Options{Who: true,
		Notice: func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }})
	if err != nil {
		return fmt.Errorf("opening: %w", err)
	}
	defer b.Close()
	_, err = b.MigrateField(cmd.Context(), app.MigrateReq{Field: field, Say: func(line string) { fmt.Fprintln(out, path+": "+line) }})
	return err
}

func hasSyncOn(tables []forge.Table) bool {
	for _, f := range tables {
		if f.Sync {
			return true
		}
	}
	return false
}

// setAlone is sync --alone: whether this clone reads the forges by itself.
func setAlone(cmd *cobra.Command, v string) error {
	if v != "on" && v != "off" {
		return usageError{errors.New("--alone is on or off")}
	}
	b, err := open(cmd, false)
	if err != nil {
		return err
	}
	defer b.Close()
	if err := b.ReadAlone(cmd.Context(), v == "on"); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), map[string]string{
		"on":  "The forges are read by itself, every 15 minutes, while the page or the TUI is open.",
		"off": "The forges are read when you sync.",
	}[v])
	return nil
}

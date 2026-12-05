package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// A git remote's board, as v1's git board fetch, pull and push.

func remoteArg(args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	return "origin"
}

func newFetch() *cobra.Command {
	return &cobra.Command{
		Use:   "fetch [remote]",
		Short: "Fetch the remote's board and say what waits, changing nothing here",
		Long: `Fetch the remote's issues, people and release records (origin by default) into their
copies here, refs/board-remotes/<remote>/, and say what a pull would
receive and a push would send. Nothing of this clone's board changes:
git board pull merges them.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := open(cmd, false)
			if err != nil {
				return err
			}
			defer b.Close()
			remote := remoteArg(args)
			w, err := b.Fetch(cmd.Context(), remote)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s: issues %d to receive, %d to send; people %d to receive, %d to send; releases %d to receive, %d to send\n",
				remote, w.Issues.Receive, w.Issues.Send, w.People.Receive, w.People.Send, w.Releases.Receive, w.Releases.Send)
			return nil
		},
	}
}

func newPull() *cobra.Command {
	return &cobra.Command{
		Use:   "pull [remote]",
		Short: "Pull the remote's board: fetch, then merge",
		Long: `Pull the remote's issues and people (origin by default): fetch them,
then merge them into this clone's, every clone's operations kept. From
origin it also takes the project's numbers. It is git board sync's first
step, alone: no forge.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := open(cmd, false)
			if err != nil {
				return err
			}
			defer b.Close()
			remote := remoteArg(args)
			note, err := b.Pull(cmd.Context(), remote)
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "pulled from "+remote)
			if note != "" {
				fmt.Fprintln(cmd.OutOrStdout(), note)
			}
			return nil
		},
	}
}

func newPush() *cobra.Command {
	var prune bool
	cmd := &cobra.Command{
		Use:   "push [remote]",
		Short: "Push this clone's board to the remote",
		Long: `Push this clone's issues and people to the remote (origin by default),
then, on origin, number the issues it now has. The push isn't forced: when
the remote holds changes this clone doesn't have, it refuses, and git
board pull merges them first. It is git board sync's last step, alone.

--prune makes the remote's board this clone's: what the remote has and
this clone doesn't is deleted there, and a ref the remote moved is
overwritten, but for a numbers' counter the remote moved on, which is
taken, so that no number is handed out twice. The remote's board is first
written to a bundle in the git directory, which it names. It is how a
board started over with git board reset --hard reaches origin, and it
refuses on a clone that didn't start over, or whose start-over the remote
has already. Every other clone then runs git board reset --hard origin.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := open(cmd, false)
			if err != nil {
				return err
			}
			defer b.Close()
			remote := remoteArg(args)
			out := cmd.OutOrStdout()
			if prune {
				rep, err := b.PushPrune(cmd.Context(), remote)
				if err != nil {
					if rep.Backup != "" { // written before the failure: say where
						fmt.Fprintf(cmd.ErrOrStderr(), "%s's board as it was: %s\n  git fetch %s 'refs/board-pruned/*:refs/board/*' brings it here\n", remote, rep.Backup, rep.Backup)
					}
					return err
				}
				fmt.Fprintf(out, "pushed to %s, and deleted there %d refs this clone doesn't have\n", remote, rep.Deleted)
				if rep.Warn != "" {
					fmt.Fprintln(out, rep.Warn)
				}
				if rep.Backup != "" {
					fmt.Fprintf(out, "  %s's board as it was: %s; git fetch %s 'refs/board-pruned/*:refs/board/*' brings it here\n", remote, rep.Backup, rep.Backup)
				}
				return nil
			}
			note, err := b.Push(cmd.Context(), remote)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, "pushed to "+remote)
			if note != "" {
				fmt.Fprintln(out, note)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&prune, "prune", false, "make the remote's board this clone's, deleting there what isn't here")
	return cmd
}

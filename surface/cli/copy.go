package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
)

func newCopy() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "copy",
		Short: "Keep the whole project in other places too, and go on when the forge is gone",
		Long: `A copy is another place that holds the whole project: the board, the code and
the tags. It can be a repository on another forge, on your own server, or a
folder on a disk. Each git board sync brings it up to date.

When origin does not answer, a sync goes on through the copies: you and your
team still get each other's changes, and origin gets them when it is back.
When origin is lost, git board copy use makes a copy the main place.

With no command, it lists the copies.`,
		Example: `  git board copy
  git board copy add git@gitlab.com:lab-a/maps.git --team
  git board copy add /Volumes/disk/maps.git
  git board copy use git@gitlab.com:lab-a/maps.git`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withBoard(cmd, func(b *app.Board) error { return printCopies(cmd, b) })
		},
	}
	var team bool
	add := &cobra.Command{
		Use:   "add <address>",
		Short: "Add a copy: the address of an empty repository, or of one that is a copy already",
		Long: `Add a copy for this clone, or with --team for everyone: then its address is
written in .git-board.toml, and counts once that is on the base branch. The
repository must be there: make an empty one first. The code does not go to a
copy that more people can read than origin.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withBoard(cmd, func(b *app.Board) error {
				if err := b.AddCopy(cmd.Context(), args[0], team); err != nil {
					return err
				}
				if team {
					fmt.Fprintf(cmd.OutOrStdout(), "written in .git-board.toml: it counts once it is on %s\n", b.Config.Branches.Base)
					return nil
				}
				fmt.Fprintln(cmd.OutOrStdout(), "added: git board sync fills it")
				return nil
			})
		},
	}
	add.Flags().BoolVar(&team, "team", false, "for everyone: write it in .git-board.toml")
	cmd.AddCommand(add,
		&cobra.Command{
			Use:   "rm <address>",
			Short: "Stop using a copy: what it holds stays there",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return withBoard(cmd, func(b *app.Board) error {
					if err := b.RemoveCopy(cmd.Context(), args[0]); err != nil {
						return err
					}
					fmt.Fprintln(cmd.OutOrStdout(), "no copy any more: what it holds stays there")
					return nil
				})
			},
		},
		&cobra.Command{
			Use:   "use <address>",
			Short: "Make a copy the main place, when origin is lost",
			Long: `Make a copy the main place of this clone: origin is its address from now on.
The place that was origin becomes a copy, and is brought up to date when it
answers again. Each person does it in their own clone.`,
			Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return withBoard(cmd, func(b *app.Board) error {
					note, err := b.UseCopy(cmd.Context(), args[0])
					if err != nil {
						return err
					}
					fmt.Fprintln(cmd.OutOrStdout(), note)
					return nil
				})
			},
		})
	return cmd
}

func withBoard(cmd *cobra.Command, do func(*app.Board) error) error {
	b, err := open(cmd, false)
	if err != nil {
		return err
	}
	defer b.Close()
	return do(b.Board)
}

func printCopies(cmd *cobra.Command, b *app.Board) error {
	all, err := b.ListCopies(cmd.Context())
	if err != nil {
		return err
	}
	var out io.Writer = cmd.OutOrStdout()
	if len(all) == 0 {
		fmt.Fprintln(out, "no copy: git board copy add <address> adds one")
	}
	for _, c := range all {
		who, when := "this clone", "never filled: git board sync does it"
		if c.Team {
			who = "the team"
		}
		if c.Waits {
			when = "not used yet: it counts once .git-board.toml is on " + b.Config.Branches.Base
		} else if !c.SentAt.IsZero() {
			when = "up to date on " + c.SentAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(out, "%s  (%s)  %s\n", app.PlainLine(c.Address), who, when)
		if c.Problem != "" {
			fmt.Fprintf(out, "  behind: %s\n", c.Problem)
		}
	}
	return nil
}

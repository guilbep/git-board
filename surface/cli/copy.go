package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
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
  git board copy add gitlab.com
  git board copy add git@gitlab.com:lab-a/maps.git --team
  git board copy add /Volumes/disk/maps.git
  git board copy use git@gitlab.com:lab-a/maps.git`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withBoard(cmd, func(b *app.Board) error { return printCopies(cmd, b) })
		},
	}
	var team, public, yes bool
	var name, kind string
	add := &cobra.Command{
		Use:   "add <forge or address>",
		Short: "Add a copy: name a forge, and its repository is made there and filled",
		Long: `Name a forge, as gitlab.com, and git-board makes a private repository in your
account there, with this project's name, and fills it. It asks first. Your login
there is the one that git has: git board home login adds one.

Or give the address of an empty repository, or of one that is a copy already:
the next sync fills it.

The copy is for this clone. With --team it is for everyone: a pull request adds
its address to .git-board.toml, and it counts once that is merged. With an
address, --team writes the file here, for you to commit. The code does not go to a copy that more people can read than origin.`,
		Example: `  git board copy add gitlab.com
  git board copy add codeberg.org --name maps-copy --team
  git board copy add /Volumes/disk/maps.git`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withBoard(cmd, func(b *app.Board) error {
				if host := args[0]; !strings.ContainsAny(host, `/\@`) {
					return makeCopy(cmd, b, app.NewCopy{Host: host, Kind: kind, Name: name, Public: public, Team: team}, yes)
				}
				if name != "" || public || kind != "" {
					return usageError{errors.New("--name, --public and --kind go with a forge's name, as gitlab.com: an address says where the copy is")}
				}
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
	add.Flags().StringVar(&name, "name", "", "the name of the repository to make (default: the project's)")
	add.Flags().BoolVar(&public, "public", false, "make a public repository, for a project that is public")
	add.Flags().StringVar(&kind, "kind", "", "the kind of forge, when its name does not say it: "+forge.Kinds)
	add.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	cmd.AddCommand(add,
		&cobra.Command{
			Use:   "fill",
			Short: "Bring the copies up to date, and send nothing else",
			Long: `Bring the copies up to date now. git board sync does it too, after the rest:
this sends nothing to origin, and nothing to the issues of a forge.`,
			Args: cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return withBoard(cmd, func(b *app.Board) error { return fillCopies(cmd, b) })
			},
		},
		&cobra.Command{
			Use:   "share <address>",
			Short: "Offer a copy to the team: a pull request that adds it to .git-board.toml",
			Long: `Open a pull request, on origin's forge, that adds the copy's address to
.git-board.toml. Once it is merged, every sync of the team fills the copy. Your
files and your branch stay as they are. Everyone who syncs needs access to the
copy: give it to them on its forge.

When origin is on no forge, the address is written in .git-board.toml here.`,
			Example: "  git board copy share https://gitlab.com/ana/maps.git",
			Args:    cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return withBoard(cmd, func(b *app.Board) error { return shareCopy(cmd, b, args[0]) })
			},
		},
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

// makeCopy makes the copy's repository on a forge after a question, and fills it.
func makeCopy(cmd *cobra.Command, b *app.Board, r app.NewCopy, yes bool) error {
	host, kind, err := app.ParseHost(r.Host, r.Kind)
	if err != nil {
		return err
	}
	r.Host, r.Kind = host, kind
	who := "private"
	if r.Public {
		who = "public"
	}
	if err := confirm(cmd, yes, app.PlainLine("Make a "+who+" repository in your account on "+host+", and send the board, the code and the tags there?")); err != nil {
		return err
	}
	address, err := b.MakeCopy(cmd.Context(), r)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "made "+address)
	if err := fillCopies(cmd, b); err != nil || !r.Team {
		return err
	}
	return shareCopy(cmd, b, address)
}

func shareCopy(cmd *cobra.Command, b *app.Board, address string) error {
	note, err := b.CopyForTeam(cmd.Context(), address, func(do func() error) error { return do() })
	if err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), app.PlainLine(note))
	return nil
}

func fillCopies(cmd *cobra.Command, b *app.Board) error {
	return b.FillCopies(cmd.Context(), func(_, state, note string) {
		if state == "done" {
			fmt.Fprintln(cmd.OutOrStdout(), "filled "+note)
		}
	}, nil)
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
		fmt.Fprintln(out, "no copy: git board copy add gitlab.com makes one there, or name another forge or an address")
	}
	for _, c := range all {
		who, when := "this clone", "never filled: git board sync does it"
		if c.Team {
			who = "the team"
		}
		if c.Soon {
			who += ", and the team once .git-board.toml is on " + b.Config.Branches.Base
		}
		if c.Pull != "" {
			who += ", and the team once this is merged: " + app.PlainLine(c.Pull)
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

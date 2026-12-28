package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
)

// Settings › Keys, in a terminal.

func newKeys() *cobra.Command {
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "keys",
		Short: "List who can sign a change, and what this computer signs",
		Long: `Each change you make is signed with the SSH key that git's
user.signingkey names, as a signed commit. Without such a key nothing is
signed, and all works.

The keys are in the signers file ([cycle] signers, .allowed_signers by
default), a public key and the login of its person on each line. They count
from the base branch: commit the file there. A project that asks for signed
decisions counts no other one.`,
		Example: `  git board keys
  git board keys add
  git board keys add bob --key "$(cat bob.pub)"
  git board keys end bob --on 2026-12-31
  git board keys sign decisions
  git board keys require on`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withKeys(cmd, func(b *app.Board, k app.Keys) error {
				if js.on() {
					return js.write(cmd.OutOrStdout(), k)
				}
				printKeys(cmd.OutOrStdout(), k)
				return nil
			})
		},
	}
	js = addJSON(cmd, "Output JSON: who can sign, your key and the settings", nil, false)

	var key string
	add := &cobra.Command{
		Use:   "add [login]",
		Short: "Let a key sign changes: yours, or the one of --key",
		Long: `Writes the key in the signers file with the login of its person: you
without one. An agent has a key of its own, as coder@alice: its decisions
never count where a person decides. Give it to the agent in
GIT_BOARD_SIGNING_KEY.`,
		Example: `  git board keys add
  git board keys add bob --key "$(cat bob.pub)"
  git board keys add coder@alice --key "$(cat coder.pub)"`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.Join(args, "")
			return changeKeys(cmd, func(b *app.Board, _ app.Keys) error { return b.AddKey(cmd.Context(), name, key) })
		},
	}
	add.Flags().StringVar(&key, "key", "", "the public key, the line of a .pub file (default: this computer's own)")

	remove := &cobra.Command{
		Use:     "remove <login>",
		Short:   "Take out a person's keys: nothing that they signed counts then",
		Example: `  git board keys remove bob`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeKeys(cmd, func(b *app.Board, k app.Keys) error { return eachKey(k, args[0], b.RemoveKey) })
		},
	}

	var on string
	end := &cobra.Command{
		Use:     "end <login>",
		Short:   "Let a person's keys count until a day: what they signed before stays good",
		Example: `  git board keys end bob --on 2026-12-31`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeKeys(cmd, func(b *app.Board, k app.Keys) error {
				return eachKey(k, args[0], func(key string) error { return b.EndKey(key, on) })
			})
		},
	}
	end.Flags().StringVar(&on, "on", "", "the first day that they do not count, 2026-12-31")
	_ = end.MarkFlagRequired("on")

	sign := &cobra.Command{
		Use:       "sign <all|decisions|none>",
		Short:     "Say what this computer signs: every change, or decisions only",
		Example:   `  git board keys sign decisions`,
		Args:      cobra.ExactArgs(1),
		ValidArgs: app.SignModes,
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeKeys(cmd, func(b *app.Board, _ app.Keys) error { return b.SetSigns(cmd.Context(), args[0]) })
		},
	}

	require := &cobra.Command{
		Use:       "require <on|off>",
		Short:     "Say whether the project counts signed decisions only",
		Example:   `  git board keys require on`,
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"on", "off"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != "on" && args[0] != "off" {
				return usageError{fmt.Errorf("on or off, not %q", args[0])}
			}
			return changeKeys(cmd, func(b *app.Board, _ app.Keys) error { return b.SetSignedOnly(args[0] == "on") })
		},
	}
	cmd.AddCommand(add, remove, end, sign, require)
	return cmd
}

// withKeys opens the board as its person, and reads its keys.
func withKeys(cmd *cobra.Command, do func(*app.Board, app.Keys) error) error {
	b, err := open(cmd, true)
	if err != nil {
		return err
	}
	defer b.Close()
	k, err := b.Keys(cmd.Context())
	if err != nil {
		return err
	}
	return do(b.Board, k)
}

// changeKeys does one change, and prints the keys after it.
func changeKeys(cmd *cobra.Command, do func(*app.Board, app.Keys) error) error {
	if err := withKeys(cmd, do); err != nil {
		return err
	}
	return withKeys(cmd, func(_ *app.Board, k app.Keys) error { // .git-board.toml is read when a board opens
		printKeys(cmd.OutOrStdout(), k)
		return nil
	})
}

func eachKey(k app.Keys, name string, do func(key string) error) error {
	found := false
	for _, x := range k.Keys {
		if strings.EqualFold(x.Name, name) {
			found = true
			if err := do(x.Key); err != nil {
				return err
			}
		}
	}
	if !found {
		return usageError{errors.New("no key of " + name + " in " + k.File)}
	}
	return nil
}

func printKeys(out io.Writer, k app.Keys) {
	for _, x := range k.Keys {
		more := ""
		if x.Before != "" {
			more += ", until " + x.Before
		}
		if x.Yours {
			more += ", yours"
		}
		if !x.OnBase {
			more += ", not on " + k.Base + " yet"
		}
		uses := "nothing"
		if len(x.For) > 0 {
			uses = strings.Join(x.For, " and ")
		}
		fmt.Fprintf(out, "%s  %s  signs %s%s\n", x.Name, x.Fingerprint, uses, more)
	}
	if len(k.Keys) == 0 {
		fmt.Fprintf(out, "no key in %s\n", k.File)
	}
	switch {
	case k.Yours == nil:
		fmt.Fprintf(out, "This computer signs nothing: %s.\n", k.KeyError)
	case k.Signs == "none":
		fmt.Fprintln(out, "This computer signs nothing: git config "+app.SignKey+" is none.")
	default:
		what := map[string]string{"all": "each change", "decisions": "decisions only"}[k.Signs]
		fmt.Fprintf(out, "This computer signs %s with %s.\n", what, k.Yours.Fingerprint)
		if !slices.Contains(k.Yours.For, "changes") {
			fmt.Fprintln(out, "The project does not list your key: git board keys add")
		}
	}
	if k.Silent != "" {
		fmt.Fprintf(out, "The last change was not signed: %s\n", k.Silent)
	}
	if k.Required {
		fmt.Fprintln(out, "This project counts signed decisions only.")
	}
	if k.BaseError != "" {
		fmt.Fprintf(out, "%s does not read: %s\n", k.Base, k.BaseError)
	}
	if k.NotOnBase {
		fmt.Fprintf(out, "Not on %s yet: %s and .git-board.toml count from there. Commit and push them.\n", k.Base, k.File)
	}
}

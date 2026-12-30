package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
)

// The cycle's set-up: Settings › Cycle's button and its signers, in a
// terminal.

func newCycleSetup() *cobra.Command {
	var write, noSigner bool
	var checks, tests []string
	var name string
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Propose the project's checks and test suites, and write them with --write",
		Long: `Reads lefthook.yml, the Makefile or package.json, and proposes the checks
that gate Mark ready for review, the test suites, and your signing key as
a signer: a result counts only when a listed key signed it. Without
--write, it prints them and changes nothing.
--write puts them in .git-board.toml and in the signers file. Commit both
on the base branch: the checks and the signers count from there.`,
		Example: `  git board cycle setup
  git board cycle setup --write
  git board cycle setup --write --check vet,lint --name ann`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := open(cmd, false)
			if err != nil {
				return err
			}
			defer b.Close()
			ctx, f := cmd.Context(), cmd.Flags()
			if write {
				pick := app.CycleSetupPick{Name: name, NoSigner: noSigner}
				// one of the two given: the other is none, not all
				if f.Changed("check") || f.Changed("test") {
					pick.Checks, pick.Tests = append([]string{}, checks...), append([]string{}, tests...)
				}
				if err := b.WriteCycleSetup(ctx, pick); err != nil {
					return err
				}
				b.Close()
				if b, err = open(cmd, false); err != nil { // the file as it is now
					return err
				}
				defer b.Close()
			} else if f.Changed("check") || f.Changed("test") || f.Changed("name") || noSigner {
				return usageError{errors.New("--check, --test, --name and --no-signer go with --write")}
			}
			s, err := b.ReadCycleSetup(ctx)
			if err != nil {
				return err
			}
			if js.on() {
				return js.write(cmd.OutOrStdout(), s)
			}
			printSetup(cmd.OutOrStdout(), s)
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&write, "write", false, "write what is proposed")
	f.StringSliceVar(&checks, "check", nil, "write these checks alone")
	f.StringSliceVar(&tests, "test", nil, "write these test suites alone")
	f.StringVar(&name, "name", "", "the name your key signs as (default: your login)")
	f.BoolVar(&noSigner, "no-signer", false, "leave the signers file as it is")
	js = addJSON(cmd, "print the set-up as JSON, as the page reads it", jsonFields(app.CycleSetup{}), true)
	return cmd
}

func printSetup(out io.Writer, s app.CycleSetup) {
	line := func(format string, args ...any) { fmt.Fprintf(out, format+"\n", args...) }
	list := func(l []string) string {
		if len(l) == 0 {
			return "none"
		}
		return strings.Join(l, ", ")
	}
	line("checks    %s", list(s.Checks))
	line("suites    %s", list(s.Tests))
	for _, x := range s.Signers {
		you := ""
		if x.Yours {
			you = " (this clone's key)"
		}
		line("signer    %s %s …%s%s", x.Name, x.Type, x.Key[max(0, len(x.Key)-12):], you)
	}
	if len(s.Signers) == 0 {
		line("signer    none: no result can verify")
	}
	if s.KeyError != "" {
		line("your key  %s", s.KeyError)
	}
	if f := s.Findings; f != nil {
		switch {
		case f.Counts != nil && f.Counts.Problem != "":
			line("findings  %s: %s", f.Counts.Name, f.Counts.Problem)
		case f.Counts != nil:
			line("findings  %s, the private place", f.Counts.Name)
		case f.Findings != "":
			line("findings  %s, once it is on %s: commit and push", f.Findings, s.Base)
		default:
			line("findings  no private place: git board config set security.findings <repository>")
		}
	}
	n := 0
	for _, name := range slices.Sorted(maps.Keys(s.Proposed.Checks)) {
		line("propose   check %s: %s", name, inDir(s.Proposed.Checks[name].Dir, s.Proposed.Checks[name].Run))
		n++
	}
	for _, name := range slices.Sorted(maps.Keys(s.Proposed.Tests)) {
		line("propose   suite %s: %s", name, inDir(s.Proposed.Tests[name].Dir, s.Proposed.Tests[name].Run))
		n++
	}
	if s.You != nil {
		line("propose   signer %s: this clone's key", s.You.Name)
		n++
	}
	for _, x := range s.Proposed.Skipped {
		line("left out  %s: %s", x.Name, x.Why)
	}
	if n > 0 {
		line("Write what is proposed: git board cycle setup --write")
	}
	if len(s.NotOnBase) > 0 {
		line("Not on %s yet: %s. The checks and the signers count from there: commit and push.", s.Base, strings.Join(s.NotOnBase, ", "))
	}
}

func inDir(dir string, run []string) string {
	s := strings.Join(run, " ")
	if dir != "" {
		s += " (in " + dir + ")"
	}
	return s
}

func newCycleSigners() *cobra.Command {
	var add, remove, key string
	cmd := &cobra.Command{
		Use:   "signers",
		Short: "List whose signed results count, add one or remove one",
		Long: `Lists the signers file ([cycle] signers, .allowed_signers by default).
--add writes a name with a key: yours, or --key's, the line of a .pub
file. --remove takes out the lines of a name. Commit the file on the base
branch: the signers count from there.`,
		Example: `  git board cycle signers
  git board cycle signers --add ann
  git board cycle signers --add bob --key "$(cat bob.pub)"
  git board cycle signers --remove bob`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if key != "" && add == "" {
				return usageError{errors.New("--key goes with --add <name>")}
			}
			b, err := open(cmd, false)
			if err != nil {
				return err
			}
			defer b.Close()
			ctx := cmd.Context()
			s, err := b.ReadCycleSetup(ctx)
			if err != nil {
				return err
			}
			if remove != "" {
				found := false
				for _, x := range s.Signers {
					if x.Name == remove {
						found = true
						if err := b.RemoveCycleSigner(x.Key); err != nil {
							return err
						}
					}
				}
				if !found {
					return usageError{fmt.Errorf("no signer %q in %s", remove, s.SignersFile)}
				}
			}
			if add != "" {
				if err := b.AddCycleSigner(ctx, add, key); err != nil {
					return err
				}
			}
			if s, err = b.ReadCycleSetup(ctx); err != nil {
				return err
			}
			for _, x := range s.Signers {
				you := ""
				if x.Yours {
					you = " (this clone's key)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s %s%s\n", x.Name, x.Type, x.Key, you)
			}
			if len(s.Signers) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "no signer in %s: no result can verify\n", s.SignersFile)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&add, "add", "", "add a key under this name")
	f.StringVar(&key, "key", "", "with --add: the public key (default: this clone's own)")
	f.StringVar(&remove, "remove", "", "remove this name's keys")
	return cmd
}

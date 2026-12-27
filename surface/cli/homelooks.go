package cli

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/home"
)

func newHomeTheme() *cobra.Command {
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "theme [name]",
		Short: "Say which theme the pages have, or choose one",
		Long: `Prints the themes that home and the boards of this computer can have, yours
marked, or takes the one that you name. "computer" is light or dark as this
computer, "own" is the colours of your theme.toml, whose path is printed, and
"omarchy" is the theme that Omarchy has now.`,
		Example: `  git board home theme
  git board home theme fir`,
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: home.LookIDs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				if err := home.KeepLook(cmd.Context(), args[0]); err != nil {
					return err
				}
			}
			l, err := home.ReadLooks()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if js.on() {
				return js.write(out, l)
			}
			var rows [][]string
			for _, id := range home.LookIDs {
				says, mark := "", ""
				switch {
				case id == home.LookOwn && l.Own != nil:
					says = l.Own.Name
				case id == home.LookOwn:
					says = "write it in " + l.File
				case id == home.LookOmarchy && l.Omarchy == nil:
					continue
				case id == home.LookOmarchy:
					says = l.Omarchy.Name
				}
				if id == cmp.Or(l.Look, home.LookAuto) {
					mark = "yours"
				}
				rows = append(rows, []string{id, mark, says})
			}
			writeColumns(out, slices.Clip(rows))
			if l.Wrong != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning: "+l.Wrong)
			}
			return nil
		},
	}
	js = addJSON(cmd, "print the themes as JSON", jsonFields(home.Looks{}), false)
	return cmd
}

package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/home"
)

func newHomeCopy() *cobra.Command {
	var to, kind string
	var fill, yes bool
	var open func() (*home.Home, error)
	cmd := &cobra.Command{
		Use:   "copy [repository]...",
		Short: "Say which repositories have a copy on another forge, and make them",
		Long: `Without a flag, says for each repository whose code is here if it has a copy:
another place that holds its issues, its code and its tags.

With --to, makes a private repository on that forge for each one, in your own
account, and fills it. It asks first. Name the repositories, or leave them out
for all that have no copy, less the forks, the archived ones and those that are
on that forge already. With --fill, brings the copies that are there up to date.`,
		Example: `  git board home copy --folder ~/git
  git board home copy --to gitlab.com
  git board home copy --to codeberg.org maps scans
  git board home copy --fill`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if to != "" && fill {
				return usageError{errors.New("--to makes copies, and fills them: --fill goes alone")}
			}
			h, _, err := looked(cmd, open, "")
			if err != nil {
				return err
			}
			rows := h.Now()
			host := ""
			if to != "" {
				if host, kind, err = app.ParseHost(to, kind); err != nil {
					return err
				}
			}
			var all []string
			for _, name := range args {
				p, err := repositoryNamed(rows, name)
				if err != nil {
					return err
				}
				all = append(all, p)
			}
			if len(args) == 0 {
				for _, r := range rows.Repositories {
					if r.Level == home.Code && (fill && r.Copied != nil || !fill && r.Wants(host)) {
						all = append(all, r.Path)
					}
				}
			}
			out := cmd.OutOrStdout()
			if host == "" && !fill {
				writeColumns(out, copyRows(rows.Repositories, args, all))
				return nil
			}
			if len(all) == 0 {
				fmt.Fprintln(out, "nothing to copy")
				return nil
			}
			if !fill {
				fmt.Fprintln(cmd.ErrOrStderr(), app.PlainLine(strings.Join(all, ", ")))
				if err := confirm(cmd, yes, fmt.Sprintf("Make a private copy of %d on %s, with the issues, the code and the tags?", len(all), host)); err != nil {
					return err
				}
			}
			ctx, tell, end := homeWork(cmd)
			err = h.MakeCopies(ctx, host, kind, all, func(done, total int) { tell("repositories copied", done, total) })
			if err = end(err); err != nil {
				return err
			}
			fmt.Fprintf(out, "copied %d\n", len(all))
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "the forge to make them on, as gitlab.com")
	cmd.Flags().StringVar(&kind, "kind", "", "the kind of forge, when its name does not say it: "+forge.Kinds)
	cmd.Flags().BoolVar(&fill, "fill", false, "bring the copies that are there up to date")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask")
	open = homeFolder(cmd)
	return cmd
}

// copyRows says of each clone if it has a copy; of those named alone, when
// some are.
func copyRows(all []home.Repository, named, paths []string) [][]string {
	var rows [][]string
	for _, r := range all {
		if r.Level != home.Code || len(named) > 0 && !slices.Contains(paths, r.Path) {
			continue
		}
		says := "no copy"
		if c := r.Copied; c != nil {
			says = "never filled"
			if !c.SentAt.IsZero() {
				says = "up to date on " + c.SentAt.Local().Format("2006-01-02 15:04")
			}
			if c.Problem != "" {
				says = "behind: " + app.PlainLine(c.Problem)
			}
		}
		rows = append(rows, []string{app.PlainLine(r.Path), says})
	}
	return rows
}

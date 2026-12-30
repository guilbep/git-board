package cli

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

func onOff(text string) (bool, error) {
	switch text {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, usageError{fmt.Errorf("%q: on or off", text)}
}

// newHomeSettings is home settings: the Settings page of home, less its logins.
func newHomeSettings() *cobra.Command {
	var atLogin, notifications string
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Print the settings of home, and change those that have no command of their own",
		Long: `Prints each setting of home with the command that changes it, as Settings on the
page has them. --at-login starts home with the computer, without a window.
--notifications says whether home shows what is new for you. Until you choose, the
app shows it and "git board home" does not.`,
		Example: `  git board home settings
  git board home settings --at-login on --notifications off`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if atLogin != "" {
				on, err := onOff(atLogin)
				if err != nil {
					return err
				}
				i, err := installer("")
				if err == nil {
					err = i.StartAtLogin(on)
				}
				if err != nil {
					return err
				}
			}
			if notifications != "" {
				on, err := onOff(notifications)
				if err == nil {
					err = home.SetNotifies(cmd.Context(), on)
				}
				if err != nil {
					return err
				}
			}
			h, err := homeOf(nil, "")
			if err != nil {
				return err
			}
			folder, err := home.KeptFolder()
			if err != nil {
				return err
			}
			programs, err := h.Programs()
			if err != nil {
				return err
			}
			looks, err := home.ReadLooks()
			if err != nil {
				return err
			}
			says := map[bool]string{true: "on", false: "off"}
			starts, can := home.AtLogin()
			start := says[starts]
			if !can {
				start = "not on this system"
			}
			tells := "in the app"
			if on := home.NotifiesSet(); on != nil {
				tells = says[*on]
			}
			writeColumns(cmd.OutOrStdout(), [][]string{
				{"folder", cmp.Or(folder, "the one that home is started in"), "git board home folder"},
				{"editor", cmp.Or(programs.Editor, "none"), "git board home programs --editor"},
				{"terminal", cmp.Or(programs.Terminal, "none"), "git board home programs --terminal"},
				{"refresh every 15 minutes", says[home.RefreshesAlone()], "git board home refresh --alone"},
				{"start with the computer", start, "git board home settings --at-login"},
				{"notifications", tells, "git board home settings --notifications"},
				{"theme", cmp.Or(looks.Look, home.LookAuto), "git board home theme"},
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&atLogin, "at-login", "", "on or off: start home with the computer")
	cmd.Flags().StringVar(&notifications, "notifications", "", "on or off: show a notification when something is new for you")
	return cmd
}

// newHomeLogin is home login: who you are on each forge, and a login to one.
func newHomeLogin() *cobra.Command {
	var kind string
	var paste bool
	var js *jsonOut
	cmd := &cobra.Command{
		Use:   "login [host]",
		Short: "Say who you are on each forge, or log in to one",
		Long: `Asks each forge of your organizations and clones who you are there, and says where
your login comes from. With a host, it stores a token for it in git's credential
helper, once the forge has said whose it is: git-board keeps no token of its own.

The token is read at a hidden prompt, else from the first line of stdin, never from
the command line. On github.com a terminal logs in in the browser instead: --paste
reads a token there too.`,
		Example: `  git board home login
  git board home login gitlab.example.org < token.txt`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, out := cmd.Context(), cmd.OutOrStdout()
			if len(args) == 0 {
				h, err := homeOf(nil, "")
				if err != nil {
					return err
				}
				if _, err := h.Look(ctx, nil); err != nil { // the clones name their forges
					return err
				}
				all, err := h.Logins(ctx)
				if err != nil {
					return err
				}
				if js.on() {
					return js.write(out, all)
				}
				var rows [][]string
				for _, l := range all {
					says := "no login: git board home login " + l.Host
					switch {
					case l.Problem != "":
						says = l.Problem
					case l.Login != "":
						says = l.Login
					}
					rows = append(rows, []string{l.Host, app.PlainLine(says), l.Source})
				}
				writeColumns(out, rows)
				return nil
			}
			host, kind, err := home.ParseHost(args[0], kind)
			if err != nil {
				return err
			}
			if !paste && isTerminal(cmd.InOrStdin()) && app.CanLogInAt(host, kind) {
				d, err := app.StartDeviceAt(ctx, host, kind)
				if err != nil {
					return err
				}
				return waitDevice(cmd, d)
			}
			token, err := readSecret(cmd, "token for "+host+": ")
			if err == nil && token == "" {
				err = usageError{errors.New("no token read: type it at the prompt, or give it on stdin")}
			}
			if err != nil {
				return err
			}
			login, err := app.KeepToken(ctx, host, kind, token)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "stored a token for %s on %s in git's credential helper\n", login, host)
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "kind", "", "github, gitlab or forgejo, where the host does not say it")
	cmd.Flags().BoolVar(&paste, "paste", false, "read a token at the prompt, even where the browser can log in")
	js = addJSON(cmd, "print the logins as JSON", jsonFields(app.HostLogin{}), true)
	return cmd
}

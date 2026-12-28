package cli

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/hosted"
	httpapi "github.com/guilbep/git-board/surface/http"
)

const membersUsage = "who has only an account at the forge reads a public project here, and writes nothing"

// newLibrary is library: the boards of organizations, on a server.
func newLibrary() *cobra.Command {
	var dir, addr, public, kind string
	var members bool
	var logs logFlags
	cmd := &cobra.Command{
		Use:   "library <host/organization>...",
		Short: "Serve the boards of organizations to people who log in at their forge",
		Long: `Serves the board of each repository of the organizations, or GitLab groups with
their subgroups, on a server. People log in at the forge. Each sees the projects
that the forge shows them, and does there what they can do at the forge.

It keeps clones of its own in the folder, of the repositories that have a board. Who
pushes to a repository without one can start it on the page.
What people write is sent to the forge within seconds. What is new comes within a
minute in a project that someone looks at, and within 10 minutes in the others.

In a public project, everyone with an account at the forge can write issues and
comments, as they can there: 30 at once, then 6 a minute. --members-only leaves
writing to the project's people.

git finds the server's login for the forge as it does elsewhere: a credential
helper. It reads the repositories and pushes refs/board/*. The application that
people log in to is in GIT_BOARD_LOGIN_ID and GIT_BOARD_LOGIN_SECRET
(docs/guide/deploy.md).

On your own computer, "git board home" is the page for all your repositories.`,
		Example: `  git board library gitlab.example.com/lab --dir /data --public-url https://board.example.com`,
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			at, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			if st, err := os.Stat(at); err != nil || !st.IsDir() {
				return usageError{fmt.Errorf("--dir %s: no such folder", dir)}
			}
			disk, err := hosted.New(at, args, kind)
			if err != nil {
				return usageError{err}
			}
			o, err := logs.options(cmd.ErrOrStderr(), at, addr, nil)
			if err != nil {
				return err
			}
			login := httpapi.ForgeLogin{ID: os.Getenv(httpapi.LoginIDEnv), Secret: os.Getenv(httpapi.LoginSecretEnv), Members: members}
			os.Unsetenv(httpapi.LoginSecretEnv) // git and its hooks have no use for it
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return httpapi.ServeLibrary(ctx, httpapi.LibraryOptions{Disk: disk, Addr: addr, Public: public, Login: login, Log: o.Log, Version: o.Version,
				Ready: func(url string) {
					fmt.Fprintf(cmd.OutOrStdout(), "git-board library listening on %s\n", url)
					flush(cmd.OutOrStdout())
				}})
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "the folder for the server's clones")
	cmd.Flags().StringVar(&addr, "addr", "localhost:8080", "listen address")
	cmd.Flags().StringVar(&public, "public-url", "", "the https address that people open, as https://board.example.com (required)")
	cmd.Flags().StringVar(&kind, "kind", "", "github, gitlab or forgejo, where the host's name does not say it")
	cmd.Flags().BoolVar(&members, "members-only", false, membersUsage)
	logs.add(cmd)
	cmd.AddCommand(newLibraryPrepare(), newLibraryBackup(), newLibraryRestore())
	return cmd
}

// newLibraryPrepare is library prepare: what the chart runs before the server,
// at the Forgejo that it started.
func newLibraryPrepare() *cobra.Command {
	var at, public, into string
	cmd := &cobra.Command{
		Use:   "prepare <organization>...",
		Short: "Make what a Library needs at a Forgejo of your own",
		Long: `Sets up a Forgejo or a Gitea for "git board library". The Helm chart runs it at the
Forgejo that it starts (docs/guide/deploy.md). It makes what is not there yet:

- the organizations;
- an account named git-board, that is no administrator, and a team named git-board
  in each organization, through which it reads and writes the repositories;
- the application that people log in to.

Then it writes the token, and the application's id and secret, to the file --into,
as lines for a shell. Each run makes new ones, and the ones before stop working.
The administrator is in FORGEJO_ADMIN and FORGEJO_ADMIN_PASSWORD. The server itself
does not need that account.`,
		Example: `  git board library prepare lab-a lab-b --at http://forge:3000 --public-url https://board.example.com --into /run/forge.env`,
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			admin, password := os.Getenv("FORGEJO_ADMIN"), os.Getenv("FORGEJO_ADMIN_PASSWORD")
			switch {
			case admin == "" || password == "":
				return usageError{errors.New("no administrator: set FORGEJO_ADMIN and FORGEJO_ADMIN_PASSWORD")}
			case !strings.HasPrefix(public, "https://"):
				return usageError{errors.New("--public-url: the https address that people open, as https://board.example.com")}
			case into == "" || at == "":
				return usageError{errors.New("--at and --into are needed")}
			}
			got, err := app.PrepareForgejo(cmd.Context(), at, admin, password, public, args)
			if err != nil {
				return err
			}
			text := fmt.Sprintf("REPOSITORY_TOKEN='%s'\n%s='%s'\n%s='%s'\n", got.Token, httpapi.LoginIDEnv, got.ClientID, httpapi.LoginSecretEnv, got.ClientSecret)
			if err := os.WriteFile(into, []byte(text), 0o600); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is ready for %s\n", at, strings.Join(args, ", "))
			return nil
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "where the Forgejo answers, as http://forge:3000 (required)")
	cmd.Flags().StringVar(&public, "public-url", "", "the https address of the board, that the login goes back to (required)")
	cmd.Flags().StringVar(&into, "into", "", "the file for the token and the login's secret (required)")
	return cmd
}

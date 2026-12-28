package cli

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/hosted"
	httpapi "github.com/guilbep/git-board/surface/http"
)

// newLibrary is library: the boards of organizations, on a server.
func newLibrary() *cobra.Command {
	var dir, addr, public, kind string
	var logs logFlags
	cmd := &cobra.Command{
		Use:   "library <host/organization>...",
		Short: "Serve the boards of organizations to people who log in at their forge",
		Long: `Serves the board of each repository of the organizations, or GitLab groups with
their subgroups, on a server. People log in at the forge. Each sees the projects
that the forge shows them, and does there what they can do at the forge.

It keeps clones of its own in the folder, of the repositories that have a board.
What people write is sent to the forge within seconds. What is new comes within a
minute in a project that someone looks at, and within 10 minutes in the others.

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
			login := httpapi.ForgeLogin{ID: os.Getenv(httpapi.LoginIDEnv), Secret: os.Getenv(httpapi.LoginSecretEnv)}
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
	logs.add(cmd)
	return cmd
}

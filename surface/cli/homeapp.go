package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/home"
	httpapi "github.com/guilbep/git-board/surface/http"
)

func folders(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveFilterDirs
}

// self is this program's path that the next version has too: the one of PATH,
// when that is this one. Homebrew's own has the version in it.
func self() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := exec.LookPath("git-board"); err == nil {
		a, errA := os.Stat(p)
		b, errB := os.Stat(exe)
		if errA == nil && errB == nil && os.SameFile(a, b) {
			return filepath.Abs(p)
		}
	}
	return exe, nil
}

// newHomeApp is home app: what the icon runs.
func newHomeApp() *cobra.Command {
	var me, at string
	var noOpen, address bool
	cmd := &cobra.Command{
		Use:   "app [folder]",
		Short: "Open home in a window of its own, without a terminal",
		Long: `Opens the page of home in a window of its own, and ends: home goes on without a
terminal, and shows a notification when something is new for you. It then asks the
forges of the organizations that you added every 15 minutes. "git board home settings
--notifications off" has it say nothing. "git board home stop"
stops it. After an update of git-board, the next start is of the new one.

The window is one of Chrome, Chromium, Edge, Brave or Vivaldi. Without them the page
opens in your browser. "git board home install" makes an icon for it.`,
		Example:           `  git board home app ~/git`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: folders,
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := homeOf(args, me)
			if err != nil {
				return unseen(cmd, h, err)
			}
			url, err := openApp(cmd.Context(), h, me, at, noOpen || address)
			if address && err == nil {
				fmt.Fprintln(cmd.OutOrStdout(), url)
				return nil
			}
			return unseen(cmd, h, err)
		},
	}
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "start home, and open no window")
	cmd.Flags().BoolVar(&address, "address", false, "start home, and print the address that opens its page, once: for a program with a window of its own")
	cmd.Flags().StringVar(&at, "at", "", "the issue to open, by its full address or as lab/maps#12; \"new\" for what is new")
	cmd.Flags().StringVar(&me, "me", "", homeMe)
	return cmd
}

// unseen says an error in a notification too, where no terminal shows it: the
// icon and the start with the computer have none.
func unseen(cmd *cobra.Command, h *home.Home, err error) error {
	if err != nil && !isTerminal(cmd.ErrOrStderr()) {
		if h == nil {
			h = &home.Home{Before: os.Environ()}
		}
		_ = h.Say(cmd.Context(), "git-board did not open", home.Short(err.Error()), nil)
	}
	return err
}

func openApp(ctx context.Context, h *home.Home, me, at string, noOpen bool) (string, error) {
	program, err := self()
	if err != nil {
		return "", err
	}
	if build, ok := httpapi.HomeApp(h); ok && build != home.Build(program) { // git-board was updated since
		if err := stopApp(ctx, h); err != nil {
			return "", err
		}
	}
	url, ok := httpapi.HomeRunning(ctx, h)
	if !ok {
		if url, err = startHome(ctx, h, program, resolveMe(me)); err != nil {
			return "", err
		}
	}
	if at != "" {
		if at == "new" {
			at = ""
		}
		url = httpapi.AtIssue(url, at)
	}
	if noOpen {
		return url, nil
	}
	if did, err := openWindow(h, url); did && err == nil {
		return url, nil
	}
	return url, openURL(url)
}

// stopApp stops the app that runs, and waits for its end.
func stopApp(ctx context.Context, h *home.Home) error {
	if _, err := httpapi.StopHome(ctx, h); err != nil {
		return err
	}
	for range 150 { // home gives its boards 10 seconds
		if _, ok := httpapi.HomeApp(h); !ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("the git-board from before the update does not stop: git board home stop, then open it again")
}

// openWindow is a var for the tests.
var openWindow = (*home.Home).Window

// startHome starts home beside this program, and answers the address that
// opens its page.
func startHome(ctx context.Context, h *home.Home, program, me string) (string, error) {
	folder, file, err := h.Server()
	if err != nil {
		return "", err
	}
	args := []string{"home", "--no-open", "--notify", "--log-level", "error"}
	if me != "" {
		args = append(args, "--me", me)
	}
	log := file + ".log"
	if err := h.Behind(program, append(args, "--", folder), log); err != nil {
		return "", err
	}
	for range 100 {
		if url, ok := httpapi.HomeRunning(ctx, h); ok {
			return url, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	said, _ := os.ReadFile(log)
	return "", fmt.Errorf("home did not start in 10 seconds: %s", home.Short(string(said)))
}

// installer is this git-board, as an icon and a start with the computer run
// it. Without its page it has no icon.
func installer(me string) (home.Install, error) {
	program, err := self()
	if err != nil {
		return home.Install{}, err
	}
	icon, _ := fs.ReadFile(httpapi.WebApp(), "icons/icon-512x512.png")
	return home.Install{Program: program, Path: os.Getenv("PATH"), Me: resolveMe(me), Icon: icon}, nil
}

func newHomeInstall() *cobra.Command {
	var me string
	var atLogin, remove bool
	cmd := &cobra.Command{
		Use:   "install [folder]",
		Short: "Put git-board among the applications of this computer, with an icon",
		Long: `Makes an icon that opens home in a window of its own, as "git board home app" does,
and keeps the folder as "git board home folder" does (default: the one kept, else this
one). With --at-login, home also starts with the
computer, without a window, and shows a notification when something is new for you.

It writes a few small files in your own folders, and copies no program. Run it again
after a change of your PATH: the icon has PATH as it is now. Another folder needs no new icon.
--remove takes the icon and the start with the computer away. For Linux and macOS.`,
		Example: `  git board home install ~/git --at-login
  git board home install --remove`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: folders,
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			if remove {
				if atLogin || len(args) > 0 {
					return usageError{errors.New("--remove goes alone")}
				}
				if err := home.Uninstall(); err != nil {
					return err
				}
				fmt.Fprintln(out, "git-board is no longer among the applications. A home that runs goes on until git board home stop.")
				return nil
			}
			h, err := homeOf(args, me)
			if err != nil {
				return err
			}
			folder, _, err := h.Server()
			if err != nil {
				return err
			}
			if err := home.KeepFolder(cmd.Context(), home.Folder{Folder: folder}); err != nil {
				return err
			}
			i, err := installer(me)
			if err != nil {
				return err
			}
			if len(i.Icon) == 0 {
				return errors.New("this git-board was built without its page")
			}
			i.AtLogin = atLogin
			at, err := i.Write()
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "git-board is among the applications: %s\nIt opens %s.\n", at, folder)
			if atLogin {
				fmt.Fprintln(out, "It starts with the computer.")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&atLogin, "at-login", false, "start home with the computer too")
	cmd.Flags().BoolVar(&remove, "remove", false, "take the icon and the start with the computer away")
	cmd.Flags().StringVar(&me, "me", "", homeMe)
	return cmd
}

func newHomeStop() *cobra.Command {
	return &cobra.Command{
		Use:               "stop [folder]",
		Short:             "Stop the home that runs for a folder",
		Long:              `Stops the home that runs for a folder (default: the one that git board home folder keeps, else this one), and the boards that it opened.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: folders,
		RunE: func(cmd *cobra.Command, args []string) error {
			h, err := homeOf(args, "")
			if err != nil {
				return err
			}
			ok, err := httpapi.StopHome(cmd.Context(), h)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(cmd.OutOrStdout(), "no home runs for this folder")
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), "home stops, and the boards that it opened")
			return nil
		},
	}
}

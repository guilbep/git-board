package home

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each way to open a folder, by what is installed and what the person chose.
func TestOpenWith(t *testing.T) {
	t.Parallel()
	const dir = "/home/ana/git/it's"
	for name, c := range map[string]struct {
		os, bins, apps, env, editor, terminal, with string
		want                                        string // the words, with | between; or a part of the error
	}{
		"the first editor":     {os: "linux", bins: "code zed kitty", with: "editor", want: "code|" + dir},
		"the one chosen":       {os: "linux", bins: "code zed kitty", editor: "zed", with: "editor", want: "zed|" + dir},
		"the environment's":    {os: "linux", bins: "code zed kitty", env: "VISUAL=/usr/bin/zed --wait", with: "editor", want: "zed|" + dir},
		"one that is gone":     {os: "linux", bins: "code", editor: "zed", with: "editor", want: "code|" + dir},
		"in a terminal":        {os: "linux", bins: "nvim alacritty", with: "editor", want: "alacritty|--working-directory|" + dir + "|-e|nvim|."},
		"in none":              {os: "linux", bins: "nvim", with: "editor", want: "no editor"},
		"a terminal":           {os: "linux", bins: "ghostty", with: "terminal", want: "ghostty|--working-directory=" + dir},
		"the desktop's":        {os: "linux", bins: "kitty xdg-terminal-exec", with: "terminal", want: "xdg-terminal-exec"},
		"the agent":            {os: "linux", bins: "foot", with: "agent", want: "foot|--working-directory=" + dir + "|tmux|attach-session|-t|=git-board/28"},
		"files":                {os: "linux", bins: "xdg-open", with: "files", want: "xdg-open|" + dir},
		"no desktop":           {os: "linux", bins: "code", env: "DISPLAY=", with: "editor", want: "without a desktop"},
		"another system":       {os: "windows", bins: "code", with: "editor", want: "on Linux and macOS only"},
		"a word of its own":    {os: "linux", bins: "code rm", with: "rm", want: "open with one of"},
		"mac, an application":  {os: "darwin", apps: "Zed,Terminal", with: "editor", want: "open|-a|Zed|" + dir},
		"mac, a command":       {os: "darwin", bins: "code", apps: "Terminal", with: "editor", want: "code|" + dir},
		"mac, a terminal":      {os: "darwin", bins: "kitty", apps: "Terminal,iTerm", with: "terminal", want: "open|-a|iTerm|" + dir},
		"mac, files":           {os: "darwin", with: "files", want: "open|" + dir},
		"mac, in its terminal": {os: "darwin", bins: "nvim", apps: "Terminal", with: "editor", want: `|cd '/home/ana/git/it'\''s' && 'nvim' '.'`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := ""
			d := desk{os: c.os,
				env: func(name string) string {
					if v, ok := strings.CutPrefix(c.env, name+"="); ok {
						return v
					}
					return map[string]string{"DISPLAY": ":0"}[name]
				},
				look: func(bin string) (string, error) {
					if slices.Contains(strings.Fields(c.bins), bin) {
						return "/usr/bin/" + bin, nil
					}
					return "", errors.New("not found")
				},
				there: func(app string) bool { return slices.Contains(strings.Split(c.apps, ","), app) },
				panes: func(context.Context) []pane {
					return []pane{{"other", dir + "-2"}, {"$(rm)", dir}, {"git-board/28", dir + "/web"}}
				},
				start: func(_ context.Context, at string, args ...string) error {
					if at != dir {
						t.Errorf("started in %s", at)
					}
					got = strings.Join(args, "|")
					return nil
				}}
			if err := d.open(t.Context(), homeSettings{Editor: c.editor, Terminal: c.terminal}, dir, c.with); err != nil {
				if got = err.Error(); strings.Contains(c.want, "|") {
					t.Fatal(err)
				}
				if !strings.Contains(got, c.want) {
					t.Errorf("%s, want %s", got, c.want)
				}
				return
			}
			if got != c.want && !(strings.HasPrefix(c.want, "|") && strings.HasSuffix(got, c.want)) {
				t.Errorf("%s, want %s", got, c.want)
			}
		})
	}
}

// A program lives on, and one that fails at once says why.
func TestStartAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	err := startAlone(t.Context(), os.Environ(), dir, []string{"sh", "-c", "echo no display >&2; exit 3"})
	if err == nil || !strings.Contains(err.Error(), "sh did not open: no display") {
		t.Errorf("%v", err)
	}
	if err := startAlone(t.Context(), os.Environ(), dir, []string{"git-board-no-such"}); err == nil {
		t.Error("a program that is not there")
	}
	ctx, stop := context.WithCancel(t.Context())
	if err := startAlone(ctx, os.Environ(), dir, []string{"sh", "-c", "sleep 1.1; pwd > there"}); err != nil {
		t.Fatal(err)
	}
	stop()
	for range 100 {
		if _, err := os.Stat(filepath.Join(dir, "there")); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("it ended with who asked for it")
}

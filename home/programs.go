package home

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
)

// The programs of this computer that a person opens a checkout with: their
// editor, their terminal, their file manager, and the tmux session that an
// agent works in. Each is one that is written here and is installed: a page
// names it, and never says what to run. Its folder is a checkout of the
// list. It lives on when home stops.

// Program is an editor or a terminal that is installed here.
type Program struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Programs are what a checkout can be opened with here.
type Programs struct {
	Editors   []Program `json:"editors"`
	Terminals []Program `json:"terminals"`
	Editor    string    `json:"editor"`        // the id of the person's, "" with none
	Terminal  string    `json:"terminal"`      //
	Files     bool      `json:"files"`         // there is a file manager
	Why       string    `json:"why,omitempty"` // why there is none of them
}

// What a checkout is opened with.
const (
	WithEditor   = "editor"
	WithTerminal = "terminal"
	WithFiles    = "files"
	WithAgent    = "agent"
)

// known is a program that home can start.
type known struct {
	Program
	bin string // its command: the ID, when empty
	mac string // its name in macOS's Applications; "" for none
	in  bool   // an editor that runs in a terminal
	// at is its arguments to start in a folder, and to run a command there
	at func(dir string, run []string) []string
}

func (k known) command() string { return cmp.Or(k.bin, k.ID) }

func alone(dir string, _ []string) []string { return []string{dir} }

// flagged is a terminal with a flag for its folder, and words before a command.
func flagged(flag string, before ...string) func(string, []string) []string {
	return func(dir string, run []string) []string {
		out := []string{flag + dir}
		if name, joined := strings.CutSuffix(flag, " "); joined {
			out = []string{name, dir}
		}
		if len(run) > 0 {
			out = append(append(out, before...), run...)
		}
		return out
	}
}

var editors = []known{
	{Program: Program{"code", "VS Code"}, mac: "Visual Studio Code", at: alone},
	{Program: Program{"cursor", "Cursor"}, mac: "Cursor", at: alone},
	{Program: Program{"zed", "Zed"}, mac: "Zed", at: alone},
	{Program: Program{"zeditor", "Zed"}, at: alone}, // its name on some Linuxes
	{Program: Program{"codium", "VSCodium"}, mac: "VSCodium", at: alone},
	{Program: Program{"subl", "Sublime Text"}, mac: "Sublime Text", at: alone},
	{Program: Program{"idea", "IntelliJ IDEA"}, mac: "IntelliJ IDEA", at: alone},
	{Program: Program{"goland", "GoLand"}, mac: "GoLand", at: alone},
	{Program: Program{"pycharm", "PyCharm"}, mac: "PyCharm", at: alone},
	{Program: Program{"webstorm", "WebStorm"}, mac: "WebStorm", at: alone},
	{Program: Program{"nvim", "Neovim"}, in: true},
	{Program: Program{"hx", "Helix"}, in: true},
	{Program: Program{"vim", "Vim"}, in: true},
}

// The first is what the person's desktop says is its terminal, where it says.
var consoles = []known{
	{Program: Program{"xdg-terminal-exec", "The desktop’s terminal"}, at: func(_ string, run []string) []string { return run }},
	{Program: Program{"ghostty", "Ghostty"}, mac: "Ghostty", at: flagged("--working-directory=", "-e")},
	{Program: Program{"kitty", "kitty"}, mac: "kitty", at: flagged("--directory ")},
	{Program: Program{"alacritty", "Alacritty"}, mac: "Alacritty", at: flagged("--working-directory ", "-e")},
	{Program: Program{"wezterm", "WezTerm"}, mac: "WezTerm", at: func(dir string, run []string) []string {
		out := []string{"start", "--cwd", dir}
		if len(run) > 0 {
			out = append(append(out, "--"), run...)
		}
		return out
	}},
	{Program: Program{"foot", "foot"}, at: flagged("--working-directory=")},
	{Program: Program{"iterm", "iTerm"}, mac: "iTerm"},
	{Program: Program{"terminal", "Terminal"}, mac: "Terminal"},
	{Program: Program{"gnome-terminal", "GNOME Terminal"}, at: flagged("--working-directory=", "--")},
	{Program: Program{"konsole", "Konsole"}, at: flagged("--workdir ", "-e")},
	{Program: Program{"xfce4-terminal", "Xfce Terminal"}, at: flagged("--working-directory=", "-x")},
}

// desk is the computer that programs start on.
type desk struct {
	os    string
	env   func(string) string
	look  func(string) (string, error) // exec.LookPath
	there func(string) bool            // a macOS application's folder
	start func(ctx context.Context, dir string, args ...string) error
	panes func(ctx context.Context) []pane
}

// pane is one of tmux.
type pane struct{ session, dir string }

// desk is this computer.
func (h *Home) desk() desk {
	env := func(name string) string {
		for _, kv := range slices.Backward(h.Before) {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v
			}
		}
		return ""
	}
	return desk{os: runtime.GOOS, env: env, look: exec.LookPath, panes: tmuxSessions,
		there: func(app string) bool {
			for _, in := range []string{"/Applications", "/System/Applications/Utilities", filepath.Join(env("HOME"), "Applications")} {
				if st, err := os.Stat(filepath.Join(in, app+".app")); err == nil && st.IsDir() {
					return true
				}
			}
			return false
		},
		start: func(ctx context.Context, dir string, args ...string) error {
			return startAlone(ctx, h.Before, dir, args)
		}}
}

// none says why no program can be opened, "" when one can.
func (d desk) none() string {
	switch {
	case d.os == "darwin":
		return ""
	case d.os != "linux":
		return "programs are opened on Linux and macOS only"
	case d.env("DISPLAY") == "" && d.env("WAYLAND_DISPLAY") == "":
		return "home was started without a desktop, as over SSH: it has no window to open"
	}
	return ""
}

func (d desk) has(k known) bool {
	if d.os == "darwin" && k.mac != "" && d.there(k.mac) {
		return true
	}
	if k.at == nil && !k.in { // an application of macOS alone
		return false
	}
	_, err := d.look(k.command())
	return err == nil
}

func (d desk) found(all []known) (out []known) {
	for _, k := range all {
		if d.has(k) && !slices.ContainsFunc(out, func(o known) bool { return o.Name == k.Name }) {
			out = append(out, k)
		}
	}
	return out
}

// pick is the one a person chose, else the one that the environment names,
// else the first.
func pick(all []known, chosen string, named ...string) (known, bool) {
	for _, name := range append([]string{chosen}, named...) {
		name, _, _ = strings.Cut(name, " ") // code --wait
		if i := slices.IndexFunc(all, func(k known) bool { return name != "" && k.ID == filepath.Base(name) }); i >= 0 {
			return all[i], true
		}
	}
	if len(all) == 0 {
		return known{}, false
	}
	return all[0], true
}

func (d desk) chosen(s homeSettings) (editor, terminal known, all Programs) {
	all = Programs{Editors: []Program{}, Terminals: []Program{}, Why: d.none()}
	if all.Why != "" {
		return editor, terminal, all
	}
	ts, es := d.found(consoles), d.found(editors)
	if d.os == "darwin" { // started by its application's name
		ts = slices.DeleteFunc(ts, func(k known) bool { return k.mac == "" || !d.there(k.mac) })
	}
	if len(ts) == 0 { // where they would run
		es = slices.DeleteFunc(es, func(k known) bool { return k.in })
	}
	for _, k := range es {
		all.Editors = append(all.Editors, k.Program)
	}
	for _, k := range ts {
		all.Terminals = append(all.Terminals, k.Program)
	}
	editor, _ = pick(es, s.Editor, d.env("VISUAL"), d.env("EDITOR"))
	terminal, _ = pick(ts, s.Terminal, d.env("TERMINAL"))
	all.Editor, all.Terminal = editor.ID, terminal.ID
	_, err := d.look("xdg-open")
	all.Files = d.os == "darwin" || err == nil
	return editor, terminal, all
}

// Programs are those of this computer.
func (h *Home) Programs() (Programs, error) {
	s, err := readSettings()
	_, _, all := h.desk().chosen(s)
	return all, err
}

// Choose keeps the person's editor and terminal, by their ids; "" leaves
// one as it is.
func (h *Home) Choose(ctx context.Context, editor, terminal string) error {
	all, err := h.Programs()
	if err != nil {
		return err
	}
	for _, x := range []struct {
		id, what string
		of       []Program
	}{{editor, "editor", all.Editors}, {terminal, "terminal", all.Terminals}} {
		if x.id != "" && !slices.ContainsFunc(x.of, func(p Program) bool { return p.ID == x.id }) {
			var ids []string
			for _, p := range x.of {
				ids = append(ids, p.ID)
			}
			return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: no %s that home knows and finds here; it finds %s", app.PlainLine(x.id), x.what, cmp.Or(strings.Join(ids, ", "), "none"))}
		}
	}
	return changeSettings(ctx, func(s *homeSettings) {
		s.Editor, s.Terminal = cmp.Or(editor, s.Editor), cmp.Or(terminal, s.Terminal)
	})
}

// OpenWith opens a checkout of a repository of the list: dir is one of its
// worktrees, "" for its own.
func (h *Home) OpenWith(ctx context.Context, repository, dir, with string) error {
	r, ok := h.Repo(repository)
	if !ok || !cloned(r) {
		return &app.Error{Class: app.Usage, Err: errors.New("no code of it here: get it first")}
	}
	return h.openWith(ctx, r, dir, with)
}

func (h *Home) openWith(ctx context.Context, r Repo, dir, with string) error {
	dir = cmp.Or(dir, r.Dir)
	if !slices.ContainsFunc(r.Worktrees, func(w Worktree) bool { return w.Dir == dir }) {
		return &app.Error{Class: app.Usage, Err: errors.New("no such worktree: read the list again")}
	}
	s, err := readSettings()
	if err != nil {
		return err
	}
	return h.desk().open(ctx, s, dir, with)
}

var plainSession = regexp.MustCompile(`^[\w][\w./@+-]*$`)

func (d desk) open(ctx context.Context, s homeSettings, dir, with string) error {
	editor, terminal, all := d.chosen(s)
	if all.Why != "" {
		return errors.New(all.Why)
	}
	switch with {
	case WithEditor:
		switch {
		case editor.ID == "":
			return errors.New("no editor that home knows is installed here")
		case editor.in:
			return d.in(ctx, terminal, dir, []string{editor.command(), "."})
		case d.os == "darwin" && editor.mac != "" && d.there(editor.mac):
			return d.start(ctx, dir, "open", "-a", editor.mac, dir)
		}
		return d.start(ctx, dir, append([]string{editor.command()}, editor.at(dir, nil)...)...)
	case WithTerminal:
		return d.in(ctx, terminal, dir, nil)
	case WithFiles:
		if !all.Files {
			return errors.New("no file manager here (xdg-open)")
		}
		if d.os == "darwin" {
			return d.start(ctx, dir, "open", dir)
		}
		return d.start(ctx, dir, "xdg-open", dir)
	case WithAgent:
		for _, p := range d.panes(ctx) {
			if (p.dir == dir || strings.HasPrefix(p.dir, dir+string(filepath.Separator))) && plainSession.MatchString(p.session) {
				return d.in(ctx, terminal, dir, []string{"tmux", "attach-session", "-t", "=" + p.session})
			}
		}
		return errors.New("no tmux session is in this folder now")
	}
	return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: open with one of editor, terminal, files, agent", app.PlainLine(with))}
}

// in starts a terminal in a folder, with a command when there is one.
func (d desk) in(ctx context.Context, t known, dir string, run []string) error {
	switch {
	case t.ID == "":
		return errors.New("no terminal that home knows is installed here")
	case d.os != "darwin":
		return d.start(ctx, dir, append([]string{t.command()}, t.at(dir, run)...)...)
	case len(run) == 0:
		return d.start(ctx, dir, "open", "-a", t.mac, dir)
	}
	// macOS's own terminal runs a command for any program that asks; the
	// text is an argument of the script, and never a part of it
	line := "cd " + quoted(dir) + " &&"
	for _, w := range run {
		line += " " + quoted(w)
	}
	return d.start(ctx, dir, "osascript", "-e", "on run argv", "-e", `tell application "Terminal"`, "-e", "do script (item 1 of argv)", "-e", "activate", "-e", "end tell", "-e", "end run", line)
}

// quoted is one word for a shell.
func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// startAlone starts a program that home does not wait for, but for a moment:
// one that fails at once says why.
func startAlone(ctx context.Context, env []string, dir string, args []string) error {
	cmd := exec.Command(args[0], args[1:]...) // not ctx: it lives on
	cmd.Dir, cmd.Env = dir, env
	apart(cmd)
	// a file, not a pipe: it can still be written to when home has stopped
	said, err := os.CreateTemp("", "git-board-program-")
	if err != nil {
		return err
	}
	defer said.Close()
	defer os.Remove(said.Name())
	cmd.Stderr = said
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s did not start: %w", args[0], err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err == nil {
			return nil
		}
		text := make([]byte, 4<<10)
		n, _ := said.ReadAt(text, 0)
		return fmt.Errorf("%s did not open: %s", args[0], cmp.Or(Short(app.NoCredentials(string(text[:n]))), err.Error()))
	case <-time.After(time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// tmuxSessions are tmux's panes, with the session of each.
func tmuxSessions(ctx context.Context) (out []pane) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	text, err := exec.CommandContext(ctx, "tmux", "list-panes", "-a", "-F", "#{session_name}\t#{pane_current_path}").Output()
	if err != nil {
		return nil
	}
	for line := range strings.Lines(string(text)) {
		if session, dir, ok := strings.Cut(strings.TrimRight(line, "\n"), "\t"); ok {
			out = append(out, pane{session, dir})
		}
	}
	return out
}

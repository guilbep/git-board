package home

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// The desktop app (docs/spec/forge.md) is the same program and the same page:
// a window of a browser that is there already, an icon, a start with the
// computer, and a word when something is new. None of it is a program of its
// own to build, to sign and to update.

// appID names what Install writes, so that it changes and removes its own files
// alone.
const appID = "io.github.guilbep.git-board"

// the browsers that open one page as a window of its own
var (
	linuxBrowsers = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "vivaldi"}
	macBrowsers   = []string{"Google Chrome", "Chromium", "Microsoft Edge", "Brave Browser", "Vivaldi"}
)

// Window opens the address in a window without a browser's bars. false: no
// browser here does that. It runs with the person's own environment.
func (h *Home) Window(url string) (bool, error) {
	args := windowArgs(runtime.GOOS, os.Getenv("HOME"), url, func(name string) bool { _, err := exec.LookPath(name); return err == nil },
		func(path string) bool { _, err := os.Stat(path); return err == nil })
	if args == nil {
		return false, nil
	}
	return true, startAlone(context.Background(), h.Before, "", args)
}

func windowArgs(system, homeDir, url string, runs, there func(string) bool) []string {
	switch system {
	case "darwin":
		for _, b := range macBrowsers {
			if there("/Applications/"+b+".app") || there(filepath.Join(homeDir, "Applications", b+".app")) {
				return []string{"open", "-na", b, "--args", "--app=" + url}
			}
		}
	case "linux":
		if i := slices.IndexFunc(linuxBrowsers, runs); i >= 0 {
			return []string{linuxBrowsers[i], "--app=" + url}
		}
	}
	return nil
}

// Behind starts this program for good, beside whoever asked: no terminal holds
// it, and it goes on when they end. It gets the person's own environment, not
// this process's, whose git asks nobody (app.SealGit). What it has to say goes
// in the file.
func (h *Home) Behind(program string, args []string, log string) error {
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(log, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(program, args...)
	cmd.Env = h.Before
	cmd.Stderr = f // not what it prints: that has the address that opens the page
	apart(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// Build tells one git-board from the next: the program's file, by its size and
// its time. "" when it can't be read.
func Build(program string) string {
	st, err := os.Stat(program)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
}

// Install is the icon among the computer's applications.
type Install struct {
	Program string // git-board's own path
	Path    string // PATH as it is now: an icon gets none that has git and gh
	Me      string
	AtLogin bool
	Icon    []byte // a PNG of 512 by 512
}

type appFile struct {
	path string
	data []byte
	mode fs.FileMode
}

// places are where the files of an install go.
type places struct{ system, home, data, config string }

func here() (places, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return places{}, err
	}
	return places{runtime.GOOS, h, cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(h, ".local", "share")),
		cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(h, ".config"))}, nil
}

// login is the file that starts git-board with the computer.
func (p places) login() string {
	if p.system == "darwin" {
		return filepath.Join(p.home, "Library", "LaunchAgents", appID+".plist")
	}
	return filepath.Join(p.config, "autostart", appID+".desktop")
}

func (i Install) files(p places) ([]appFile, error) {
	script := func(at string) appFile {
		text := "#!/bin/sh\n# " + appID + ": written by git board home install\n" +
			"PATH=" + quoted(i.Path) + "\nexport PATH\n"
		if i.Me != "" {
			text += "GIT_BOARD_ME=" + quoted(i.Me) + "\nexport GIT_BOARD_ME\n"
		}
		return appFile{at, []byte(text + "exec " + quoted(i.Program) + ` home app "$@"` + "\n"), 0o755} // of the folder kept (folder.go), as it is then
	}
	var out []appFile
	var atLogin appFile
	switch p.system {
	case "linux":
		run := script(filepath.Join(p.data, "git-board", "app"))
		icon := filepath.Join(p.data, "icons", "hicolor", "512x512", "apps", appID+".png")
		entry := func(at, args string) appFile {
			return appFile{at, []byte("[Desktop Entry]\nType=Application\nName=git-board\nComment=What waits for you, in all your repositories\n" +
				"Exec=" + desktopWord(run.path) + args + "\nIcon=" + desktopText(icon) + "\nCategories=Development;\nX-Made-By=" + appID + "\n"), 0o644}
		}
		out = []appFile{run, {icon, i.Icon, 0o644}, entry(filepath.Join(p.data, "applications", appID+".desktop"), "")}
		if i.AtLogin {
			atLogin = entry(p.login(), " --no-open")
		}
	case "darwin":
		if i.AtLogin { // no script of the app: git-board.app can be the window of its own (mac/)
			run := []string{"/usr/bin/env", "PATH=" + i.Path}
			if i.Me != "" {
				run = append(run, "GIT_BOARD_ME="+i.Me)
			}
			atLogin = appFile{p.login(), plist("Label", appID, "ProgramArguments", append(run, i.Program, "home", "app", "--no-open"), "RunAtLoad", true,
				"AbandonProcessGroup", true), 0o644} // the server goes on when the program ends
		}
		in := filepath.Join(p.home, "Applications", "git-board.app", "Contents")
		run := script(filepath.Join(in, "MacOS", "git-board"))
		out = []appFile{run, {filepath.Join(in, "Resources", "git-board.icns"), icns(i.Icon), 0o644},
			{filepath.Join(in, "Info.plist"), plist("CFBundleIdentifier", appID, "CFBundleName", "git-board", "CFBundleExecutable", "git-board",
				"CFBundleIconFile", "git-board", "CFBundlePackageType", "APPL", "CFBundleShortVersionString", "1"), 0o644}}
	default:
		return nil, fmt.Errorf("no icon for %s: Linux and macOS have one. git board home opens the page", p.system)
	}
	if i.AtLogin {
		out = append(out, atLogin)
	}
	return out, nil
}

// Write makes the icon, in the place of an earlier one, and answers the file
// that a person sees. An install without AtLogin ends an earlier start with
// the computer.
func (i Install) Write() (string, error) {
	p, err := here()
	if err != nil {
		return "", err
	}
	return i.write(p)
}

func (i Install) write(p places) (string, error) {
	files, err := i.files(p)
	if err != nil {
		return "", err
	}
	for _, f := range files {
		if err := ours(f.path); err != nil {
			return "", err
		}
	}
	if !i.AtLogin {
		if err := drop(p.login()); err != nil {
			return "", err
		}
	}
	if err := writeAll(files); err != nil {
		return "", err
	}
	if p.system == "darwin" {
		return filepath.Join(p.home, "Applications", "git-board.app"), nil
	}
	return files[2].path, nil
}

func writeAll(files []appFile) error {
	for _, f := range files {
		if err := ours(f.path); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f.path, f.data, f.mode); err != nil {
			return err
		}
	}
	return nil
}

// AtLogin says whether home starts with the computer, and whether it can on
// this system.
func AtLogin() (on, can bool) {
	p, err := here()
	if err != nil || p.system != "linux" && p.system != "darwin" {
		return false, false
	}
	return p.starts(), true
}

func (p places) starts() bool {
	_, err := os.Stat(p.login())
	return err == nil
}

// StartAtLogin has home start with the computer, or no longer. The icon among
// the applications stays as it is, there or not.
func (i Install) StartAtLogin(on bool) error {
	p, err := here()
	if err != nil {
		return err
	}
	return i.startAtLogin(p, on)
}

func (i Install) startAtLogin(p places, on bool) error {
	i.AtLogin = true
	files, err := i.files(p)
	if err != nil {
		return err
	}
	if !on {
		return drop(p.login())
	}
	if p.system == "linux" { // less the entry among the applications: the start needs the two others
		return writeAll(append(files[:2:2], files[3]))
	}
	return writeAll(files[len(files)-1:])
}

// Uninstall removes the icon and the start with the computer. What git-board
// keeps stays.
func Uninstall() error {
	p, err := here()
	if err != nil {
		return err
	}
	return uninstall(p)
}

func uninstall(p places) error {
	files, err := Install{AtLogin: true}.files(p)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := drop(f.path); err != nil {
			return err
		}
	}
	if p.system == "darwin" { // each empty now, or somebody else's
		at := filepath.Join(p.home, "Applications", "git-board.app")
		for _, dir := range []string{"Contents/MacOS", "Contents/Resources", "Contents", ""} {
			_ = os.Remove(filepath.Join(at, dir))
		}
	} else {
		_ = os.Remove(filepath.Join(p.data, "git-board"))
	}
	return nil
}

// ours says that a file is not there, or is one that Install wrote.
func ours(path string) error {
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file of git-board: move it away first", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if bytes.Contains(data, []byte(appID+".window")) {
		return fmt.Errorf("%s is of the git-board.app with a window of its own, which has its icon already", path)
	}
	if ext := filepath.Ext(path); (ext == ".png" || ext == ".icns") || bytes.Contains(data, []byte(appID)) {
		return nil
	}
	return fmt.Errorf("%s is not a file of git-board: move it away first", path)
}

func drop(path string) error {
	if err := ours(path); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// desktopText is a value of a desktop entry, and desktopWord one word of its
// Exec (the Desktop Entry Specification, sections 4 and 7).
func desktopText(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(s)
}

func desktopWord(s string) string {
	return desktopText(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`).Replace(s) + `"`)
}

// plist is a property list of keys and values: text, true, or a list of texts.
func plist(pairs ...any) []byte {
	var b bytes.Buffer
	b.WriteString(xml.Header + `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n<plist version=\"1.0\"><dict>\n")
	text := func(tag, s string) {
		b.WriteString("<" + tag + ">")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</" + tag + ">")
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		text("key", pairs[i].(string))
		switch v := pairs[i+1].(type) {
		case string:
			text("string", v)
		case bool:
			b.WriteString("<true/>")
		case []string:
			b.WriteString("<array>")
			for _, s := range v {
				text("string", s)
			}
			b.WriteString("</array>")
		}
		b.WriteString("\n")
	}
	b.WriteString("</dict></plist>\n")
	return b.Bytes()
}

// icns is macOS's icon file around one PNG of 512 by 512.
func icns(png []byte) []byte {
	out := []byte("icns")
	out = binary.BigEndian.AppendUint32(out, uint32(16+len(png)))
	out = append(out, "ic09"...)
	out = binary.BigEndian.AppendUint32(out, uint32(8+len(png)))
	return append(out, png...)
}

// Say shows a notification of the desktop. open is the program that runs, and
// its arguments, when the person clicks on it: nil for nothing. It comes back
// at once: the program that shows a notification stays until it is clicked.
func (h *Home) Say(ctx context.Context, title, text string, open []string) error {
	_, err := exec.LookPath("terminal-notifier")
	clicks := err == nil
	if runtime.GOOS == "linux" {
		help, _ := exec.CommandContext(ctx, "notify-send", "--help").Output()
		clicks = bytes.Contains(help, []byte("--action"))
	}
	if !clicks {
		open = nil
	}
	args := sayArgs(runtime.GOOS, title, text, open)
	if args == nil {
		return fmt.Errorf("no notifications on %s", runtime.GOOS)
	}
	wait := 10 * time.Second
	if runtime.GOOS == "linux" && open != nil {
		wait = clickable
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env, cmd.WaitDelay = h.Before, time.Second
	var out, wrong bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &wrong
	if err := cmd.Start(); err != nil {
		cancel()
		if runtime.GOOS == "linux" && errors.Is(err, exec.ErrNotFound) {
			return errors.New("no notification can be shown: install notify-send (libnotify-bin on Debian and Ubuntu, libnotify elsewhere)")
		}
		return err
	}
	ended := make(chan error, 1)
	go func() {
		defer cancel()
		err := cmd.Wait()
		if err == nil && open != nil && strings.TrimSpace(out.String()) == "default" {
			_ = startAlone(ctx, h.Before, "", open)
		}
		ended <- err
	}()
	select { // one that fails at once says why
	case err := <-ended:
		if err != nil {
			return fmt.Errorf("%s: %w: %s", args[0], err, Short(wrong.String()))
		}
	case <-time.After(2 * time.Second):
	}
	return nil
}

// clickable is how long a notification can be clicked.
const clickable = time.Hour

func sayArgs(system, title, text string, open []string) []string {
	switch system {
	case "darwin":
		if open != nil { // it can be clicked, and macOS's own can't
			line := make([]string, len(open))
			for i, w := range open {
				line[i] = quoted(w)
			}
			return []string{"terminal-notifier", "-title", title, "-message", strings.TrimPrefix(strings.Replace("\n"+text, "\n[", "\n\\[", 1), "\n"), "-group", appID, "-execute", strings.Join(line, " ")}
		}
		// the texts are arguments of the script, and never a part of it
		return []string{"osascript", "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", title, text}
	case "linux": // some desktops read tags in the text
		args := []string{"notify-send", "--app-name=git-board"}
		if open != nil {
			args = append(args, "--action=default=Open")
		}
		return append(args, "--", title, strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text))
	}
	return nil
}

// Told is one thing that is new, and the issue that home shows for it: "" for
// what is on a forge alone.
type Told struct{ Line, Issue string }

// Teller knows what a person was told already.
type Teller struct {
	waits, events map[string]bool // nil before the first rows
}

// New are the lines for what came since the rows before. The first rows are
// what the page shows already, and say nothing.
func (t *Teller) New(r Rows) []Told {
	first := t.events == nil
	if first {
		t.events = map[string]bool{}
	}
	var out []Told
	said, waits := map[string]bool{}, map[string]bool{}
	for _, w := range r.Waits {
		if !w.Yours {
			continue
		}
		issue := w.Repository + "\x00" + w.ID
		key := issue + "\x00" + w.What
		waits[key] = true
		if !t.waits[key] {
			said[issue] = true
			out = append(out, Told{w.Title + ", " + w.Address + ": " + w.What, w.Repository + "#" + w.ID})
		}
	}
	t.waits = waits
	for _, n := range slices.Concat(r.News, r.OnForges) {
		issue, fresh := n.Repository+"\x00"+n.ID, false
		for _, e := range n.Events {
			if key := issue + "\x00" + e; !t.events[key] {
				t.events[key], fresh = true, true
			}
		}
		if fresh && !said[issue] {
			said[issue] = true
			line := n.Title + ", " + n.Address + ": " + n.What
			if len(n.Who) > 0 {
				line += ", by " + strings.Join(n.Who, ", ")
			}
			at := n.Repository + "#" + n.ID
			if n.URL != "" {
				at = ""
			}
			out = append(out, Told{line, at})
		}
	}
	if first {
		return nil
	}
	return out
}

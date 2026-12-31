package home

import (
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestWindowArgs(t *testing.T) {
	t.Parallel()
	has := func(names ...string) func(string) bool {
		return func(s string) bool { return slices.Contains(names, s) }
	}
	for _, c := range []struct {
		system      string
		runs, there func(string) bool
		want        string
	}{
		{"linux", has("firefox", "chromium"), has(), "chromium --app=http://x"},
		{"linux", has("firefox"), has(), ""},
		{"darwin", has("chromium"), has("/Applications/Safari.app"), ""},
		{"darwin", has(), has("/h/Applications/Microsoft Edge.app"), "open -na Microsoft Edge --args --app=http://x"},
		{"windows", has("chromium"), has(), ""},
	} {
		if got := strings.Join(windowArgs(c.system, "/h", "http://x", c.runs, c.there), " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.system, got, c.want)
		}
	}
}

// Every path and name has what a shell, a desktop entry and XML read as their
// own.
func TestInstall(t *testing.T) {
	t.Parallel()
	odd := "a b'c\"d$e`f%g<h&i"
	for _, system := range []string{"linux", "darwin"} {
		base := filepath.Join(t.TempDir(), odd)
		p := places{system, base, filepath.Join(base, "data"), filepath.Join(base, "config")}
		program := filepath.Join(base, "bin", "prog")
		if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s|' \"$@\" \"$PATH\" \"$GIT_BOARD_ME\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		i := Install{Program: program, Path: "/bin:/" + odd, Me: "ann", AtLogin: true, Icon: []byte("PNG")}
		if _, err := i.write(p); err != nil {
			t.Fatal(err)
		}
		files, _ := i.files(p)
		if runtime.GOOS != "windows" {
			var out []byte
			var err error
			for range 100 {
				// another test's process, started as the files were written, can
				// hold them open for an instant: Linux then runs neither
				out, err = exec.Command(files[0].path, "--no-open").CombinedOutput()
				if err == nil || !strings.Contains(strings.ToLower(err.Error()+string(out)), "text file busy") {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if want := "home|app|--no-open|/bin:/" + odd + "|ann|"; err != nil || string(out) != want {
				t.Errorf("%s: the icon runs %q, %v; want %q", system, out, err, want)
			}
		}
		login, err := os.ReadFile(p.login())
		if err != nil {
			t.Fatal(err)
		}
		if system == "darwin" {
			var texts []string
			for d := xml.NewDecoder(strings.NewReader(string(login))); ; {
				tok, err := d.Token()
				if err == io.EOF {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				if c, ok := tok.(xml.CharData); ok {
					texts = append(texts, string(c))
				}
			}
			if !slices.Contains(texts, program) || !slices.Contains(texts, "--no-open") || !slices.Contains(texts, "PATH="+i.Path) || !slices.Contains(texts, "GIT_BOARD_ME=ann") {
				t.Errorf("at login: %q", texts)
			}
		} else if want := "Exec=" + desktopWord(files[0].path) + " --no-open\n"; !strings.Contains(string(login), want) {
			t.Errorf("at login: %s", login)
		}
		// without AtLogin, a second install ends the start with the computer
		i.AtLogin = false
		if _, err := i.write(p); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p.login()); err == nil {
			t.Errorf("%s: it still starts with the computer", system)
		}
		if err := uninstall(p); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if _, err := os.Stat(f.path); err == nil {
				t.Errorf("%s: %s is still there", system, f.path)
			}
		}
		// the start with the computer alone: on, then off, and no icon
		if err := i.startAtLogin(p, true); err != nil || !p.starts() {
			t.Errorf("%s: it does not start with the computer: %v", system, err)
		}
		if _, err := os.Stat(files[2].path); err == nil {
			t.Errorf("%s: the start made an icon", system)
		}
		if err := i.startAtLogin(p, false); err != nil || p.starts() {
			t.Errorf("%s: it still starts with the computer: %v", system, err)
		}
		// a file of somebody else is no icon of ours, nor is the app with a
		// window of its own (mac/), which has our name in it
		if err := os.MkdirAll(filepath.Dir(files[0].path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(files[0].path, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := i.write(p); err == nil {
			t.Errorf("%s: a file of somebody else is written over", system)
		}
		if err := os.WriteFile(files[0].path, []byte(appID+".window"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := i.write(p); err == nil {
			t.Errorf("%s: the window's app is written over", system)
		}
		if err := uninstall(p); err == nil {
			t.Errorf("%s: a file of somebody else is deleted", system)
		}
	}
	if got := desktopWord(`/a b/$c%"\`); got != `"/a b/\\$c%%\\"\\\\"` {
		t.Errorf("a word of Exec: %s", got)
	}
	if _, err := (Install{}).files(places{system: "windows"}); err == nil {
		t.Error("an icon on Windows")
	}
}

func TestTeller(t *testing.T) {
	t.Parallel()
	var tell Teller
	w := Waiting{Repository: "maps", ID: "1", Address: "maps#1", Title: "Fold", What: "to review", Yours: true}
	n := News{Repository: "maps", ID: "2", Address: "maps#2", Title: "Print", What: "comment", Who: []string{"Ben"}, Events: []string{"a"}}
	is := func(what string, r Rows, want ...string) {
		t.Helper()
		got := []string{}
		for _, n := range tell.New(r) {
			got = append(got, n.Line+" @ "+n.Issue)
		}
		if !slices.Equal(got, slices.Clip(append([]string{}, want...))) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	is("the first rows", Rows{Waits: []Waiting{w}, News: []News{n}})
	is("the same", Rows{Waits: []Waiting{w}, News: []News{n}})
	n.Events = []string{"a", "b"}
	is("a second comment", Rows{Waits: []Waiting{w}, News: []News{n}}, "Print, maps#2: comment, by Ben @ maps#2")
	w.What = "to merge"
	is("another step, with its news", Rows{Waits: []Waiting{w}, News: []News{{Repository: "maps", ID: "1", Events: []string{"c"}, Waits: true}}}, "Fold, maps#1: to merge @ maps#1")
	is("done", Rows{})
	is("it waits again", Rows{Waits: []Waiting{w}}, "Fold, maps#1: to merge @ maps#1")
	w.Yours, w.ID = false, "3"
	is("anyone's", Rows{Waits: []Waiting{w}})
}

func TestSayArgs(t *testing.T) {
	t.Parallel()
	text := `-e "x" <b>`
	if got := sayArgs("linux", "git-board", text, []string{"x"}); got[len(got)-1] != `-e "x" &lt;b&gt;` || got[len(got)-3] != "--" {
		t.Errorf("linux: %q", got)
	}
	if got := sayArgs("darwin", "git-board", text, nil); got[len(got)-1] != text || slices.Index(got, text) != len(got)-1 {
		t.Errorf("macOS: %q", got)
	}
	if got := sayArgs("darwin", "git-board", "[x]", []string{"/a b/git-board", "it's"}); got[4] != `\[x]` || got[len(got)-1] != `'/a b/git-board' 'it'\''s'` {
		t.Errorf("macOS, to click: %q", got)
	}
}

// The server that the app starts has the person's environment: this process's
// git is sealed, and one that comes of it would fetch nothing.
func TestBehind(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	h, log := &Home{Before: []string{"MINE=yes"}}, filepath.Join(dir, "servers", "log")
	if err := h.Behind("/bin/sh", []string{"-c", `echo code; echo "$MINE $GIT_ALLOW_PROTOCOL." >&2`}, log); err != nil {
		t.Fatal(err)
	}
	var said []byte
	for range 100 {
		if said, _ = os.ReadFile(log); len(said) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if string(said) != "yes .\n" {
		t.Errorf("it said %q", said)
	}
}

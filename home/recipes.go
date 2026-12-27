package home

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/guilbep/git-board/app"
)

// Recipes are the commands that a checkout's own files give to start,
// install, build and test it. Home finds them and shows them; one runs when
// the person asks, in their terminal. What it runs is the repository's code.

// Recipe is one command.
type Recipe struct {
	ID      string   `json:"id"`   // changes with the command, and what it does
	What    string   `json:"what"` // start, stop, install, build, test
	Command []string `json:"command"`
	In      string   `json:"in"`             // a folder of the checkout, "" for its own
	From    string   `json:"from"`           // the file that has it
	Does    string   `json:"does,omitempty"` // a package script's own text
}

// recipeOf are the names, in a Makefile or a package.json, that say what a
// command is for: the first that is there counts. No other name is taken.
var recipeOf = []struct {
	what  string
	names []string
}{
	{"start", []string{"dev", "start", "serve", "run", "up"}},
	{"stop", []string{"stop", "down"}},
	{"install", []string{"install", "setup", "bootstrap"}},
	{"build", []string{"build"}},
	{"test", []string{"test", "check"}},
}

var makeTarget = regexp.MustCompile(`(?m)^([a-z]+)[ \t]*::?(?:[^=]|$)`)

// Recipes are those of a checkout: of its own folder first, then of the
// folders in it, as frontend and backend.
func (h *Home) Recipes(repository, dir string) ([]Recipe, string, error) {
	r, ok := h.Repo(repository)
	if !ok || !cloned(r) {
		return nil, "", &app.Error{Class: app.Usage, Err: errors.New("no code of it here: get it first")}
	}
	if dir == "" {
		dir = r.Dir
	}
	if !slices.ContainsFunc(r.Worktrees, func(w Worktree) bool { return w.Dir == dir }) {
		return nil, "", &app.Error{Class: app.Usage, Err: errors.New("no such worktree: read the list again")}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	out := recipesIn(root, "")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", err
	}
	for _, e := range entries { // a link is no folder here
		if n := e.Name(); e.IsDir() && unsafe(n) == "" && n != "vendor" && len(out) < 60 {
			out = append(out, recipesIn(root, n)...)
		}
	}
	return out, dir, nil
}

func recipesIn(root *os.Root, in string) (out []Recipe) {
	read := func(name string) []byte {
		data, _ := smallFile(root, path.Join(in, name))
		return data
	}
	has := func(name string) bool {
		st, err := root.Lstat(filepath.FromSlash(path.Join(in, name)))
		return err == nil && st.Mode().IsRegular()
	}
	add := func(what, from, does string, command ...string) {
		sum := sha256.Sum256([]byte(strings.Join(append([]string{what, in, from, does}, command...), "\x00")))
		out = append(out, Recipe{ID: hex.EncodeToString(sum[:8]), What: what, Command: command, In: in, From: from, Does: app.PlainLine(does)})
	}
	for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
		if has(name) {
			add("start", name, "", "docker", "compose", "up")
			add("stop", name, "", "docker", "compose", "down")
			break
		}
	}
	targets := map[string]bool{}
	for _, m := range makeTarget.FindAllStringSubmatch(string(read("Makefile")), -1) {
		targets[m[1]] = true
	}
	var js struct {
		Scripts map[string]string `json:"scripts"`
	}
	manifest := read("package.json")
	isJS := manifest != nil && json.Unmarshal(manifest, &js) == nil
	npm := "npm"
	for _, x := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}} {
		if has(x[0]) {
			npm = x[1]
			break
		}
	}
	for _, kind := range recipeOf {
		for _, n := range kind.names {
			if targets[n] {
				add(kind.what, "Makefile", "", "make", n)
				break
			}
		}
		if !isJS {
			continue
		}
		if kind.what == "install" {
			add("install", "package.json", "", npm, "install")
			continue
		}
		for _, n := range kind.names {
			if s := js.Scripts[n]; s != "" {
				add(kind.what, "package.json", s, npm, "run", n)
				break
			}
		}
	}
	switch {
	case has("uv.lock"):
		add("install", "uv.lock", "", "uv", "sync")
	case has("poetry.lock"):
		add("install", "poetry.lock", "", "poetry", "install")
	}
	if has("go.mod") {
		add("build", "go.mod", "", "go", "build", "./...")
		add("test", "go.mod", "", "go", "test", "./...")
	}
	if has("Cargo.toml") {
		add("build", "Cargo.toml", "", "cargo", "build")
		add("test", "Cargo.toml", "", "cargo", "test")
	}
	return out
}

// recipe is the one that the person read: with another command in its file
// since, it is not there any more.
func (h *Home) recipe(repository, dir, id string) (Recipe, string, error) {
	all, dir, err := h.Recipes(repository, dir)
	if err != nil {
		return Recipe{}, "", err
	}
	for _, r := range all {
		if r.ID == id {
			return r, filepath.Join(dir, filepath.FromSlash(r.In)), nil
		}
	}
	return Recipe{}, "", &app.Error{Class: app.Usage, Err: errors.New("this command changed since you read it: read it again")}
}

// Run starts a recipe in the person's terminal.
func (h *Home) Run(ctx context.Context, repository, dir, id string) (Recipe, error) {
	r, at, err := h.recipe(repository, dir, id)
	if err != nil {
		return r, err
	}
	s, err := readSettings()
	if err != nil {
		return r, err
	}
	d := h.desk()
	_, terminal, all := d.chosen(s)
	if all.Why != "" {
		return r, &app.Error{Class: app.Usage, Err: fmt.Errorf("%s. Run it yourself in %s: %s", all.Why, at, strings.Join(r.Command, " "))}
	}
	return r, d.in(ctx, terminal, at, d.stays(r.Command))
}

// RunHere runs a recipe in the terminal that home itself runs in.
func (h *Home) RunHere(ctx context.Context, repository, dir, id string, in io.Reader, out, says io.Writer) error {
	r, at, err := h.recipe(repository, dir, id)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, r.Command[0], r.Command[1:]...)
	cmd.Dir, cmd.Env = at, h.Before
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, says
	return cmd.Run()
}

// stays is a command whose terminal does not close at its end: a shell of the
// person's follows, also after Ctrl-C. macOS's own runs it in one already.
func (d desk) stays(run []string) []string {
	if d.os == "darwin" {
		return run
	}
	return append([]string{"sh", "-c", `trap : INT; "$@"; exec "${SHELL:-sh}"`, "sh"}, run...)
}

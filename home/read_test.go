package home

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/tools/boardgen"
)

// changed is when git, or anyone, last touched the file, its times too:
// they can be set back, this can't. The field's name is the system's.
func changed(st fs.FileInfo) string {
	sys := reflect.Indirect(reflect.ValueOf(st.Sys()))
	for _, name := range []string{"Ctim", "Ctimespec"} {
		if f := sys.FieldByName(name); f.IsValid() {
			return fmt.Sprint(f.Interface())
		}
	}
	return ""
}

// snapshot is every file under dir: its kind and rights, size, time and
// content.
func snapshot(t testing.TB, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := e.Info()
		if err != nil {
			return err
		}
		s := fmt.Sprintf("%s %d %d %s", st.Mode(), st.Size(), st.ModTime().UnixNano(), changed(st))
		if st.Mode().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			s += fmt.Sprintf(" %x", sha256.Sum256(data))
		}
		out[p] = s
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameFiles(t testing.TB, before map[string]string, dir string) {
	t.Helper()
	after := snapshot(t, dir)
	for _, p := range slices.Sorted(maps.Keys(before)) {
		if after[p] != before[p] {
			t.Errorf("%s changed:\n%s\n%s", p, before[p], after[p])
		}
		delete(after, p)
	}
	for p := range after {
		t.Errorf("%s is new", p)
	}
}

func gitOut(t testing.TB, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// oldClone is a board that a person used: issues, most linked to a forge,
// a worktree, a branch squashed into main and one that is not, a security
// finding that others can read, and a file an old git-board left.
func oldClone(t testing.TB, dir string) *boardgen.Board {
	t.Helper()
	b, err := boardgen.Git(t.Context(), dir, boardgen.Options{Issues: 6, People: 2, Seed: 3, Forge: true, Synced: true})
	if err != nil {
		t.Fatal(err)
	}
	git(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
	toml, err := os.ReadFile(filepath.Join(dir, ".git-board.toml"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".git-board.toml"), string(toml)+`
[cycle]
steps = ["intent", "code", "review", "security", "verify"]
[cycle.checks.ci]
run = ["sh", "-c", "$RAN toml"]
`)
	write(t, filepath.Join(dir, "a.txt"), "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	commit := func(at, msg string) {
		git(t, at, "add", "-A")
		git(t, at, "commit", "-q", "-m", msg)
	}
	commit(dir, "start")
	for i, name := range []string{"squashed", "open"} {
		branch := fmt.Sprintf("fix/%s/%d-%s", b.Issues[i], i, name)
		wt := dir + "-" + name
		git(t, dir, "worktree", "add", "-q", "-b", branch, wt)
		write(t, filepath.Join(wt, "a.txt"), "1\n2\n3\n4\n5\n6\n7\n8\n"+name+"\n")
		write(t, filepath.Join(wt, "docs/src/implementation-plans", name+".md"), "---\nissue: "+string(b.Issues[i])+"\n---\n")
		commit(wt, name)
		if name == "squashed" {
			git(t, dir, "merge", "-q", "--squash", branch)
			commit(dir, "squashed")
		}
	}
	write(t, filepath.Join(dir, "a.txt"), "0\n2\n3\n4\n5\n6\n7\n8\nsquashed\n") // the merges have a tree of their own
	commit(dir, "main goes on")
	finding, err := json.Marshal([]map[string]any{{"id": strings.Repeat("a", 40) + ":0", "author": b.People[0], "time": time.Unix(1_700_000_000, 0), "body": "x",
		"meta": map[string]string{"cycle:step": "security", "security:severity": "high"}}})
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, ".git", "board")
	write(t, filepath.Join(folder, "security", string(b.Issues[1])+".json"), string(finding))
	write(t, filepath.Join(folder, "v2", "records.json"), "{}")
	write(t, filepath.Join(folder, "git-board", "inbox", string(b.People[0])+".json"), "{}")
	return b
}

// hostile gives the clone every program its git directory can name for a
// read, each leaving a file in ran, and takes an object away, that git
// would fetch from origin.
func hostile(t testing.TB, dir string, b *boardgen.Board, ran string) {
	t.Helper()
	mkdir(t, ran)
	script := filepath.Join(filepath.Dir(ran), "leave")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+ran+"/'\"$(echo \"$0 $*\" | tr -c 'a-zA-Z0-9\\n' _ | cut -c1-80 | head -1)\"\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".git/info/attributes"), "* merge=evil diff=evil filter=evil\n")
	// a branch signed, whose object is missing
	open := fmt.Sprintf("refs/heads/fix/%s/1-open", b.Issues[1])
	text := gitOut(t, dir, "", "cat-file", "commit", open)
	head, body, _ := strings.Cut(text, "\n\n")
	signed := gitOut(t, dir, head+"\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n x\n -----END PGP SIGNATURE-----\n\n"+body+"\n", "hash-object", "-t", "commit", "-w", "--stdin")
	git(t, dir, "update-ref", open, signed)
	plan := gitOut(t, dir, "", "rev-parse", open+":docs/src/implementation-plans/open.md")
	if err := os.Remove(filepath.Join(dir, ".git/objects", plan[:2], plan[2:])); err != nil {
		t.Fatal(err)
	}
	// an index in two files: reading it sets the time of the shared one
	git(t, dir, "config", "core.splitIndex", "true")
	git(t, dir, "update-index", "--split-index")
	var config strings.Builder
	for _, kv := range [][2]string{
		{"core.fsmonitor", script}, {"core.sshCommand", script}, {"core.askPass", script}, {"core.pager", script},
		{"core.hooksPath", filepath.Join(dir, ".git/hooks")},
		{"credential.helper", "!" + script}, {"gpg.program", script}, {"log.showSignature", "true"},
		{"diff.external", script}, {"diff.evil.command", script}, {"diff.evil.textconv", script},
		{"filter.evil.clean", script}, {"filter.evil.smudge", script}, {"merge.renormalize", "true"},
		{"trailer.agent.command", script}, {"merge.evil.driver", script + " driver %O %A %B"},
		{"extensions.partialClone", "origin"}, {"core.repositoryFormatVersion", "1"}, {"protocol.ext.allow", "always"},
		{"remote.origin.promisor", "true"}, {"remote.origin.url", "ext::" + script + " fetch"},
	} { // as git writes them: a git for each would be slow
		at := strings.LastIndex(kv[0], ".")
		section, key := kv[0][:at], kv[0][at+1:]
		if name, sub, ok := strings.Cut(section, "."); ok {
			section = fmt.Sprintf("%s %q", name, sub)
		}
		fmt.Fprintf(&config, "[%s]\n\t%s = %q\n", section, key, kv[1])
	}
	was, err := os.ReadFile(filepath.Join(dir, ".git/config"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".git/config"), string(was)+config.String())
	// a branch that git would read as an option, to write a file
	git(t, dir, "update-ref", fmt.Sprintf("refs/heads/--output=%s-x", b.Issues[1]), open)
	for _, h := range []string{"post-index-change", "reference-transaction", "post-checkout", "pre-auto-gc", "fsmonitor-watchman"} {
		if err := os.Symlink(script, filepath.Join(dir, ".git/hooks", h)); err != nil && !errors.Is(err, fs.ErrExist) {
			t.Fatal(err)
		}
	}
}

// Reading a board changes no file of the clone, whatever keeps it, runs
// nothing that the clone names, and answers what git-board itself does.
func TestReadChangesNothing(t *testing.T) {
	t.Parallel()
	app.SealGit()
	for _, c := range []struct {
		name, datastore string
		hostile         bool
		cycleOff        bool
	}{
		{name: "git"},
		{name: "git, the cycle off", cycleOff: true},
		{name: "a forge's copy", datastore: "forge"},
		{name: "Markdown", datastore: "markdown:docs/board"},
		{name: "hostile", hostile: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testing.Short() && c.name != "hostile" { // the short run keeps the case that asks the most
				t.Skip("slow: make ci-full runs it")
			}
			t.Parallel()
			ctx := t.Context()
			top := t.TempDir()
			clones, ran := mkdir(t, top, "clones"), filepath.Join(top, "ran")
			dir := filepath.Join(clones, "app")
			b := oldClone(t, dir)
			if c.datastore != "" {
				if _, err := app.CopyDatastore(ctx, dir, "", c.datastore); err != nil {
					t.Fatal(err)
				}
				git(t, dir, "config", app.DatastoreKey, c.datastore)
				// so that a read of git's board would show
				git(t, dir, "update-ref", "-d", "refs/board/issue/"+string(b.Issues[1]))
			}
			if c.cycleOff {
				git(t, dir, "config", app.LocalExperimental, "none")
			}
			// what git-board says, before the clone is made hostile; then as
			// after a git clone, with nothing of the view
			o, err := app.Open(ctx, dir, app.Options{Who: true})
			if err != nil {
				t.Fatal(err)
			}
			now := time.Unix(1_700_500_000, 0)
			read := func(on bool, work func() (app.WorkGroups, error), status func() (any, error)) string {
				var v any
				if on {
					v, err = work()
				} else {
					v, err = status()
				}
				if err != nil {
					t.Fatal(err)
				}
				data, err := json.MarshalIndent(v, "", " ")
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			want := read(o.CycleOn(), func() (app.WorkGroups, error) { return o.Work(ctx, "", true) },
				func() (any, error) { return o.Issues.Status(ctx, "", false, now) })
			o.Close()
			if err := os.Remove(filepath.Join(dir, ".git/board/v2/view.db")); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, ".git/board/v2/records.json"), "{}")
			if err := os.Chmod(filepath.Join(dir, ".git/board/security"), 0o755); err != nil {
				t.Fatal(err)
			}
			if c.hostile {
				hostile(t, dir, b, ran)
			}
			if c.name == "Markdown" { // as a person may have left it: opening the board to write makes it again
				if err := os.Remove(filepath.Join(dir, "docs/board/.board/.gitignore")); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, clones)

			cache := filepath.Join(top, "cache", "one")
			r, err := app.OpenReader(ctx, dir, cache, "")
			if err != nil {
				t.Fatal(err)
			}
			if r.CycleOn() == c.cycleOff {
				t.Fatalf("the cycle on: %v", r.CycleOn())
			}
			got := read(r.CycleOn(), func() (app.WorkGroups, error) { return r.Work(ctx) },
				func() (any, error) { return r.Status(ctx, now) })
			if err := r.Close(); err != nil {
				t.Fatal(err)
			}
			if got != want && !c.hostile { // its branch is another commit, and its plan is gone
				t.Errorf("read\n%s\nwant\n%s", got, want)
			}
			// and all that home itself asks of it, the text index built and used
			h, err := New(Options{Folder: clones, Cache: filepath.Join(top, "cache")})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.Look(ctx, nil); err != nil {
				t.Fatal(err)
			}
			if found, err := h.Search(ctx, SearchReq{Filter: "a in:title,body,comments", Wait: true}); err != nil || found.Total == 0 || len(found.Missing) > 0 {
				t.Errorf("search: %d issues, %v, %v", found.Total, found.Missing, err)
			}
			if th, err := h.Issue(ctx, "app#"+string(b.Issues[0])); err != nil || th.Title == "" || th.Branch == "" {
				t.Errorf("an issue: %q, branch %q, %v", th.Title, th.Branch, err)
			}
			// none of them: the cases beside this one have the same events
			if err := h.MarkRead(ctx, []ReadItem{{Repository: "app", ID: string(b.Issues[0]), Events: []string{"none"}}}); err != nil {
				t.Errorf("marked as read: %v", err)
			}
			sameFiles(t, before, clones)
			if left, _ := os.ReadDir(ran); len(left) > 0 {
				t.Errorf("programs of the clone ran: %v", left)
			}
			if left, _ := filepath.Glob(filepath.Join(cache, "merge-*")); len(left) > 0 {
				t.Errorf("left in the cache: %v", left)
			}
			if st, err := os.Stat(cache); err != nil || st.Mode().Perm() != 0o700 {
				t.Errorf("the cache: %v, %v, want rights 0700", st.Mode(), err)
			}
		})
	}
}

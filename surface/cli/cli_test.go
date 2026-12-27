package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/store/git"
	"github.com/guilbep/git-board/tools/boardgen"
	"github.com/guilbep/git-board/view"
)

var ctx = context.Background()

func op(kind string, time int64, author kernel.ID, data string) kernel.Op {
	return kernel.Op{Kind: kind, Author: string(author), Time: time, Data: json.RawMessage(data)}
}

// newBoard is a repository with a board written through the kernel, as M2's
// commands will write one: two people, three issues, one deleted.
func newBoard(t *testing.T) (dir string, ids []kernel.ID) {
	t.Helper()
	dir = t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	ds, err := git.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	v, err := view.Open(ctx, filepath.Join(t.TempDir(), "view.db"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := kernel.Open(ctx, ds, v, issues.Kind, people.Kind)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ada, err := people.Kind.Create(ctx, b, "", op("create", 1700000000, "", `{"name":"Ada","email":"ada@example.com"}`),
		op("add-account", 1700000000, "", `{"server":"github.com","id":"42","login":"ada"}`))
	if err != nil {
		t.Fatal(err)
	}
	a := ada.ID
	for i, title := range []string{"Login fails", "Export crashes", "Gone"} {
		e, err := issues.Kind.Create(ctx, b, "", op("create", 1700000100+int64(i), a, fmt.Sprintf(`{"title":%q,"body":"Body %d"}`, title, i)),
			op("change-labels", 1700000100+int64(i), a, `{"add":["prio:p`+fmt.Sprint(i)+`","bug"]}`))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
	}
	if _, err := issues.Kind.Do(ctx, b, ids[0], func(kernel.Entity[issues.State]) ([]kernel.Op, error) {
		return []kernel.Op{op("comment", 1700000200, a, `{"body":"Seen on staging"}`), op("set-status", 1700000300, a, `{"status":"closed"}`)}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := issues.Kind.Do(ctx, b, ids[2], func(e kernel.Entity[issues.State]) ([]kernel.Op, error) {
		return []kernel.Op{op("delete", 1700000400, a, `{"target":"`+string(e.State.BodyOp)+`"}`)}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", dir, "config", "board.me", string(a)).CombinedOutput(); err != nil {
		t.Fatalf("git config: %v: %s", err, out)
	}
	return dir, ids
}

func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errs bytes.Buffer
	code := Main(ctx, args, &out, &errs)
	return out.String(), errs.String(), code
}

// The commands, end to end: they chdir (-C), so they run one at a time.
func TestCommands(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir, ids := newBoard(t)
	t.Chdir(dir) // and back after: -C leaves the process there
	short := func(i int) string { return string(ids[i][:8]) }
	for _, c := range []struct {
		args []string
		code int
		has  []string
		not  []string
	}{
		{[]string{"ls"}, 0, []string{"id  ", "Export crashes", "open", "bug"}, []string{"Login fails", "Gone"}},
		{[]string{"ls", ""}, 0, []string{"Login fails", "closed", "Export crashes"}, []string{"Gone"}},
		{[]string{"ls", "is:closed", "--json", "id,comments"}, 0, []string{`"comments": 1`, string(ids[0])}, []string{"title"}},
		{[]string{"ls", "seen staging"}, 0, nil, []string{"Export"}},
		{[]string{"ls", "seen staging is:closed"}, 0, []string{"Login fails"}, nil},
		{[]string{"ls", "author:ada prio:p1"}, 0, []string{"Export crashes"}, []string{"Login"}},
		{[]string{"ls", "assignee:@me"}, 0, nil, []string{"Export"}},
		{[]string{"ls", "", "--sort", "prio desc", "--jq", ".[].title"}, 0, []string{"Export crashes\nLogin fails\n"}, nil},
		{[]string{"ls", "--sort", "nope"}, 2, nil, nil},
		{[]string{"ls", "--json=nope"}, 2, nil, nil},
		{[]string{"ls", "--nope"}, 2, nil, nil},
		{[]string{"show", short(0)}, 0, []string{"Login fails\n", "closed · opened by Ada on ", "1 comment", "Prio:", "labels:", "Body 0", "--- Ada, "}, nil},
		{[]string{"show", short(0), "--json", "--jq", ".participants[0].avatar_url"}, 0, []string{"https://avatars.githubusercontent.com/u/42?s=88"}, nil},
		{[]string{"show", short(2)}, 3, nil, nil},
		{[]string{"show", "0000000"}, 3, nil, nil},
		{[]string{"show", "#12"}, 3, nil, nil},
		{[]string{"log", short(0)}, 0, []string{`created "Login fails"`, "+prio:p0 +bug", "commented [", "closed"}, nil},
		{[]string{"log", short(0), "--field", "prio", "--json", "added"}, 0, []string{`"prio:p0"`}, []string{"bug"}},
		{[]string{"log", short(0), "--since", "nope"}, 2, nil, nil},
		{[]string{"__complete", "delete", ""}, 0, []string{"Export crashes", "Login fails (closed)"}, nil},
		{[]string{"__complete", "diff", ""}, 0, []string{"Export crashes"}, nil},
		{[]string{"__complete", "diff", short(1), ""}, 0, nil, []string{"Export crashes"}},
		{[]string{"__complete", "follow", ""}, 0, []string{"Export crashes"}, nil},
		{[]string{"__complete", "unfollow", ""}, 0, []string{"Export crashes"}, nil},
		{[]string{"__complete", "undo", ""}, 0, []string{"Export crashes"}, nil},
		{[]string{"__complete", "undo", short(1), ""}, 0, nil, []string{"Export crashes"}},
	} {
		out, errs, code := run(t, append([]string{"-C", dir}, c.args...)...)
		if code != c.code {
			t.Errorf("%v: exit %d, want %d: %s", c.args, code, c.code, errs)
			continue
		}
		for _, h := range c.has {
			if !strings.Contains(out, h) {
				t.Errorf("%v: no %q in\n%s", c.args, h, out)
			}
		}
		for _, n := range c.not {
			if strings.Contains(out, n) {
				t.Errorf("%v: %q in\n%s", c.args, n, out)
			}
		}
	}
}

// writeColumns writes what text/tabwriter writes.
func TestColumnsAsTabwriter(t *testing.T) {
	t.Parallel()
	for _, rows := range [][][]string{
		{{"id", "title", "other"}, {"a", "café crème", ""}, {"bb", "x", "bug, z"}},
		{{"a", "b"}, {"with\ttab", "x"}},
		{{"a", "b", "c"}, {"short"}},
		{{"bad \xff byte", "b"}, {"c", "d"}},
	} {
		var got, want bytes.Buffer
		writeColumns(&got, rows)
		tabs(&want, rows)
		if got.String() != want.String() {
			t.Errorf("writeColumns(%q) =\n%q\ntabwriter:\n%q", rows, got.String(), want.String())
		}
	}
}

// ls gives the issues their forges when it prints what they give: JSON
// with all its fields or one of theirs, the table's title once the
// project numbers its issues; else it reads none.
func TestPrintsForges(t *testing.T) {
	t.Parallel()
	plain, counted := []issues.Issue{{ID: "a"}}, []issues.Issue{{ID: "a"}, {ID: "b", Counted: true}}
	for _, c := range []struct {
		json string
		list []issues.Issue
		want bool
	}{
		{"", plain, false},
		{"", counted, true},
		{"true", plain, true},
		{"id,title,status", counted, false},
		{"id,forges", plain, true},
		{"github_url", plain, true},
		{"shown_title", plain, true},
		{"number", plain, true},
	} {
		js := &jsonOut{fields: c.json, valid: jsonFields(issues.Issue{})}
		if err := js.prepare(); err != nil {
			t.Fatal(err)
		}
		if got := printsForges(c.list, js); got != c.want {
			t.Errorf("--json %q, counted %v: %v, want %v", c.json, len(c.list) > 1, got, c.want)
		}
	}
}

// ls -L prints the forges of the issues it keeps, given after the cut:
// the same as without -L. It chdirs (-C): serial.
func TestLsForgesAfterLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	dir := filepath.Join(t.TempDir(), "board")
	if _, err := boardgen.Git(ctx, dir, boardgen.Options{Issues: 10, Seed: 1, Forge: true, Synced: true}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	ls := func(args ...string) []issues.Issue {
		t.Helper()
		out, errs, code := run(t, append([]string{"-C", dir, "ls", "--json", "id,forges,shown_title"}, args...)...)
		var got []issues.Issue
		if code != 0 || json.Unmarshal([]byte(out), &got) != nil {
			t.Fatalf("ls %v: exit %d: %s%s", args, code, out, errs)
		}
		return got
	}
	all, cut := ls(), ls("-L", "2")
	if len(cut) != 2 || len(cut[0].Forges) == 0 {
		t.Fatalf("ls -L 2: %+v, want 2 issues with their forges", cut)
	}
	for i := range cut {
		if a, b := fmt.Sprint(cut[i]), fmt.Sprint(all[i]); a != b {
			t.Errorf("ls -L 2: %s, want %s", a, b)
		}
	}
}

// A command takes an issue by its address, and leaves one of another
// repository with exit code 3. It chdirs (-C): serial.
func TestNamesAnIssue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "board")
	if _, err := boardgen.Git(ctx, dir, boardgen.Options{Issues: 10, Seed: 1, Forge: true, Synced: true}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	const at = "github.com/acme/board#"
	id, _, _ := run(t, "-C", dir, "show", at+"2", "--json", "--jq", ".id")
	odd := "https://github.com/acme/board/issues/1#git-board-" + strings.TrimSpace(id) // it shows 1, and holds 2's id
	for _, c := range []struct {
		args []string
		code int
		has  string // on stdout, or on stderr with an exit code
	}{
		{[]string{"show", at + "2"}, 0, "\naddress:   " + at + "2\n"},
		{[]string{"show", "https://github.com/acme/board/issues/2", "--json", "--jq", ".address"}, 0, at + "2\n"},
		{[]string{"show", "gitlab.epfl.ch/a/b#1"}, 3, "in another repository, not in this one\nhint: with a clone of it on this computer: git board home show gitlab.epfl.ch/a/b#1 --folder"},
		{[]string{"cycle", at + "2"}, 0, ""},
		{[]string{"set", at + "2", "parent=gitlab.epfl.ch/a/b#1"}, 0, ""}, // a plain value
		{[]string{"show", at + "2"}, 0, "gitlab.epfl.ch/a/b#1"},
		{[]string{"show", odd}, 0, "address:   " + at + "2\n"},
		{[]string{"close", odd}, 2, "the link shows github.com/acme/board#1, its id is "},
		{[]string{"set", odd, "prio=p1"}, 2, "the link shows"},
		{[]string{"comment", odd, "-b", "x"}, 2, "the link shows"},
		{[]string{"edit", odd, "-t", "x"}, 2, "the link shows"},
		{[]string{"undo", odd}, 2, "the link shows"},
		{[]string{"delete", odd, "--yes"}, 2, "the link shows"},
		{[]string{"__complete", "show", at + "1"}, 0, at + "10\t"},
	} {
		out, errs, code := run(t, append([]string{"-C", dir}, c.args...)...)
		if c.code != 0 {
			out = errs
		}
		if code != c.code || !strings.Contains(out, c.has) {
			t.Errorf("%v: exit %d, want %d with %q:\n%s%s", c.args, code, c.code, c.has, out, errs)
		}
	}
}

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/store/pg/pgtest"
)

// placesOf swaps OpenForge: each project's visibility by its path, "" is an
// error, "hangs" never answers, and no entry is no login. asked counts.
func placesOf(t *testing.T, vis map[string]forge.Visibility) *atomic.Int32 {
	t.Helper()
	was, asked := OpenForge, new(atomic.Int32)
	t.Cleanup(func() { OpenForge = was })
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		asked.Add(1)
		v, ok := vis[f.Project]
		if !ok {
			return nil, forge.ErrNoToken
		}
		x := fake.New(f.Host + "/" + f.Project)
		x.SetVisibility(v)
		return sayingForge{x, v}, nil
	}
	return asked
}

type sayingForge struct {
	*fake.Forge
	v forge.Visibility
}

func (f sayingForge) Visibility(ctx context.Context) (forge.Visibility, error) {
	switch f.v {
	case "":
		return "", errors.New("404")
	case "hangs":
		time.Sleep(time.Second) // deaf to ctx, as a credential helper can be
		return forge.Private, nil
	}
	return f.v, nil
}

// placeBoard is a board in ds with these git remotes and forges.
func placeBoard(t *testing.T, ds string, remotes map[string]string, more string) (string, *Board) {
	t.Helper()
	dir, b, _ := cycleBoardWith(t, securitySteps+more)
	gitT(t, dir, "remote", "remove", "origin")
	for name, urls := range remotes {
		for i, u := range strings.Fields(urls) {
			if i == 0 {
				gitT(t, dir, "remote", "add", name, u)
			} else {
				gitT(t, dir, "remote", "set-url", "--add", "--push", name, u)
			}
		}
	}
	if ds != "" {
		gitT(t, dir, "config", "board.datastore", ds)
	}
	o, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { o.Close() })
	if ds == "" {
		o.Issues.Me = b.Issues.Me
		return dir, o
	}
	me, err := o.People.New(t.Context(), "dev", "dev@example.com")
	if err != nil {
		t.Fatal(err)
	}
	o.Issues.Me = me.ID
	return dir, o
}

func ghTable(name, project, more string) string {
	return "\n[forges." + name + "]\nkind = \"github\"\nproject = \"" + project + "\"\n" + more
}

// Only a board whose every place says "private" is one the team alone
// reads. Serial: it swaps OpenForge.
func TestBoardPrivate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	was := privateWait
	privateWait = 300 * time.Millisecond
	t.Cleanup(func() { privateWait = was })
	placesOf(t, map[string]forge.Visibility{"o/private": forge.Private, "o/private2": forge.Private, "o/public": forge.Public, "o/internal": forge.Internal, "o/fails": "", "o/hangs": "hangs", "o/odd": "odd"})
	at := func(p string) string { return "https://github.com/o/" + p + ".git" }
	origin := func(p string) map[string]string { return map[string]string{"origin": at(p)} }
	const on, off = "sync = true\n", "sync = false\n"
	md := "markdown:board"
	for name, c := range map[string]struct {
		ds      string
		remotes map[string]string
		forges  string
		want    bool
	}{
		"private":                                {"", origin("private"), "", true},
		"public":                                 {"", origin("public"), "", false},
		"internal":                               {"", origin("internal"), "", false},
		"an answer nobody knows":                 {"", origin("odd"), "", false},
		"an error":                               {"", origin("fails"), "", false},
		"no answer in time":                      {"", origin("hangs"), "", false},
		"no login":                               {"", origin("nobody"), "", false},
		"no remote, no forge":                    {"", nil, "", false},
		"a host that is no forge":                {"", map[string]string{"origin": "https://git.example.org/o/r.git"}, "", false},
		"a folder":                               {"", map[string]string{"origin": "/srv/r.git"}, "", false},
		"two private remotes":                    {"", map[string]string{"origin": at("private"), "copy": at("private2")}, "", true},
		"a public remote beside":                 {"", map[string]string{"origin": at("private"), "copy": at("public")}, "", false},
		"a folder beside":                        {"", map[string]string{"origin": at("private"), "copy": "/srv/r.git"}, "", false},
		"a push URL that is no forge":            {"", map[string]string{"origin": at("private") + " " + at("private") + " https://git.example.org/o/r.git"}, "", false},
		"a public push URL":                      {"", map[string]string{"origin": at("private") + " " + at("private") + " " + at("public")}, "", false},
		"private remote and forge":               {"", origin("private"), ghTable("gh", "o/private2", on), true},
		"private remote, public forge":           {"", origin("private"), ghTable("gh", "o/public", on), false},
		"private remote, public forge, off":      {"", origin("private"), ghTable("gh", "o/public", off), false},
		"private remote, public forge read":      {"", origin("private"), ghTable("gh", "o/public", on+"way = \"pull\"\n"), true},
		"public remote, private forge":           {"", origin("public"), ghTable("gh", "o/private", on), false},
		"no remote, private forge":               {"", nil, ghTable("gh", "o/private", on), true},
		"Markdown, private":                      {md, origin("private"), "", true},
		"Markdown, public":                       {md, origin("public"), "", false},
		"Markdown, no remote":                    {md, nil, "", false},
		"the forge alone, private":               {"forge", origin("public"), ghTable("gh", "o/private", on), true},
		"the forge alone, public":                {"forge", origin("private"), ghTable("gh", "o/public", on), false},
		"the forge alone, none":                  {"forge", nil, "", false},
		"PostgreSQL, no forge":                   {"pg", nil, "", true},
		"PostgreSQL, public remote":              {"pg", map[string]string{"copy": at("public")}, "", true},
		"PostgreSQL, public forge":               {"pg", nil, ghTable("gh", "o/public", on), false},
		"PostgreSQL, public forge in origin":     {"pg", origin("public"), "", false},
		"PostgreSQL, private forge":              {"pg", nil, ghTable("gh", "o/private", on), true},
		"PostgreSQL, forge that does not answer": {"pg", nil, ghTable("gh", "o/hangs", on), false},
	} {
		t.Run(name, func(t *testing.T) {
			ds := c.ds
			if ds == "pg" {
				ds = "postgres://" + pgURL(pgtest.DSN(t))
			}
			_, b := placeBoard(t, ds, c.remotes, c.forges)
			start := time.Now()
			if got := b.boardPrivate(t.Context()); got != c.want {
				t.Errorf("boardPrivate = %v, want %v", got, c.want)
			}
			if d := time.Since(start); d > privateWait+500*time.Millisecond {
				t.Errorf("it took %v", d)
			}
		})
	}
}

// pgURL is a DSN's words as a URL without its scheme.
func pgURL(dsn string) string {
	v := map[string]string{}
	for _, kv := range strings.Fields(dsn) {
		k, x, _ := strings.Cut(kv, "=")
		v[k] = x
	}
	auth := v["user"]
	if v["password"] != "" {
		auth += ":" + v["password"]
	}
	return auth + "@" + strings.Trim(v["host"], "'") + ":" + v["port"] + "/" + v["dbname"] + "?sslmode=disable"
}

// A finding goes to the board of a private repository, as before, with its
// answers and the looks; to this clone alone where others read the board.
// An answer follows its finding, wherever the repository is by then, and a
// look stays while a finding does. Reading asks no forge. On each datastore.
// Serial: it swaps OpenForge.
func TestWhereAFindingGoes(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	vis := map[string]forge.Visibility{"o/r": forge.Private}
	asked := placesOf(t, vis)
	for name, ds := range map[string]string{"git": "", "Markdown": "markdown:board", "the forge alone": "forge", "PostgreSQL": "pg"} {
		t.Run(name, func(t *testing.T) {
			if ds == "pg" {
				ds = "postgres://" + pgURL(pgtest.DSN(t))
			}
			ctx := t.Context()
			_, b := placeBoard(t, ds, map[string]string{"origin": "https://github.com/o/r.git"}, ghTable("gh", "o/r", "sync = true\n"))
			is, err := b.Issues.New(ctx, issues.NewReq{Title: "Safe", Assign: []string{"status=in-review"}, Force: true})
			if err != nil {
				t.Fatal(err)
			}
			act := func(a CycleAct) CycleView {
				t.Helper()
				a.Name = is.ID
				v, err := b.Act(ctx, a)
				if err != nil {
					t.Fatalf("%s: %v", a.Action, err)
				}
				return v
			}
			comments := func() int {
				t.Helper()
				th, err := b.Issues.Show(ctx, is.ID)
				if err != nil {
					t.Fatal(err)
				}
				n := 0
				for _, e := range th.Events {
					if e.Kind == "comment" {
						n++
					}
				}
				return n
			}
			at := func(what string, v CycleView, board, here int) {
				t.Helper()
				if got := comments(); got != board {
					t.Errorf("%s: %d on the board, want %d", what, got, board)
				}
				if got := len(entriesOf(t, b.hereFindings(), is.ID)); got != here {
					t.Errorf("%s: %d here, want %d", what, got, here)
				}
				if (v.KeptHere != "") != (here > 0 && what[0] == '+') {
					t.Errorf("%s: kept at %q", what, v.KeptHere)
				}
			}
			vis["o/r"] = forge.Private
			v := act(CycleAct{Action: "security-finding", Severity: "low", Body: "One."})
			at("private, a finding", v, 1, 0)
			onBoard := v.Evidence.Security.Findings[0].ID
			at("private, a look", act(CycleAct{Action: "security-look", Body: "Read."}), 2, 0)

			vis["o/r"] = forge.Public
			at("public, a look with no finding here", act(CycleAct{Action: "security-look", Body: "Read."}), 3, 0)
			at("public, the board's finding answered", act(CycleAct{Action: "settle-finding", Comment: onBoard, State: "fixed"}), 4, 0)
			v = act(CycleAct{Action: "security-finding", Severity: "high", Body: "Two."})
			at("+public, a finding", v, 4, 1)
			fs := v.Evidence.Security.Findings
			if len(fs) != 2 || fs[0].Here || !fs[1].Here || fs[1].Text != "Two." || fs[1].By != fs[0].By {
				t.Fatalf("%+v", fs)
			}
			if v.KeptHere != b.hereFindings().Where(is.ID) {
				t.Errorf("kept at %q", v.KeptHere)
			}
			at("+public, a look beside it", act(CycleAct{Action: "security-look", Body: "Read."}), 4, 2)

			vis["o/r"] = forge.Private // its finding is here still
			before := asked.Load()
			v = act(CycleAct{Action: "settle-finding", Comment: fs[1].ID, State: "fixed"})
			at("+private again, the answer", v, 4, 3)
			if fs := v.Evidence.Security.Findings; fs[1].State != "fixed" || fs[1].SettledBy != fs[1].By {
				t.Errorf("answered: %+v", fs[1])
			}
			at("+private again, a look", act(CycleAct{Action: "security-look", Body: "Read."}), 4, 4)
			at("private again, a finding", act(CycleAct{Action: "security-finding", Severity: "low", Body: "Three."}), 5, 4)
			if n := asked.Load() - before; n < 1 || n > 2 {
				t.Errorf("%d forges opened, only the finding asks", n)
			}
			before = asked.Load()
			if _, err := b.Cycle(ctx, is.ID, ""); err != nil {
				t.Fatal(err)
			}
			if _, err := b.Work(ctx, "", true); err != nil {
				t.Fatal(err)
			}
			if _, err := b.State(ctx); err != nil {
				t.Fatal(err)
			}
			if n := asked.Load() - before; n != 0 {
				t.Errorf("reading opened %d forges", n)
			}
		})
	}
}

// A request from another machine may record a finding: it is kept, and the
// answer has neither it nor its path; what it can't write or read is not
// told more. Nobody to write as is refused before anything is kept.
func TestAFindingFromAnotherMachine(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t) // its origin is a folder
	far := Elsewhere(ctx)
	v, err := b.Act(far, CycleAct{Name: id, Action: "security-finding", Severity: "high", Body: "x"})
	if err != nil || v.KeptHere != "" || len(v.Evidence.Security.Findings) != 0 || v.SecurityLeft != "" {
		t.Errorf("%+v, %+v, %v", v.KeptHere, v.Evidence.Security, err)
	}
	if n := len(entriesOf(t, b.hereFindings(), id)); n != 1 {
		t.Fatalf("%d kept", n)
	}
	if _, err := b.Act(far, CycleAct{Name: id, Action: "security-look", Body: "x"}); err != nil || len(entriesOf(t, b.hereFindings(), id)) != 2 {
		t.Errorf("its look: %v", err)
	}
	me := b.Issues.Me
	b.Issues.Me = ""
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "security-finding", Severity: "low", Body: "x"}); err == nil || Classify(err) != NoMe {
		t.Errorf("as nobody: %v", err)
	}
	b.Issues.Me = me
	path := b.hereFindings().Where(id)
	if err := os.WriteFile(path, []byte("sEcReT"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, a := range []CycleAct{{Action: "security-look", Body: "x"}, {Action: "security-finding", Severity: "low", Body: "x"}} {
		a.Name = id
		if _, err := b.Act(far, a); err == nil || strings.Contains(err.Error(), filepath.Dir(path)) || strings.Contains(err.Error(), "sEcReT") {
			t.Errorf("%s over a broken file: %v", a.Action, err)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != "sEcReT" {
		t.Errorf("written over: %s", data)
	}
}

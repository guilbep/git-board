package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
		// deaf to ctx, as a credential helper can be; whoever waits for it
		// is told it is private, and says no reason
		time.Sleep(10 * time.Second)
		return forge.Private, nil
	}
	return f.v, nil
}

// placeBoard is a board in ds with these git remotes and forges. A
// remote's first URL is its url, the others its pushurl.
func placeBoard(t *testing.T, ds string, remotes map[string]string, more string) (string, *Board) {
	t.Helper()
	root := t.TempDir()
	fixtures.To(t, "place", root, func(root string) {
		newCycleBoard(t, root, securitySteps)
		gitT(t, filepath.Join(root, "work"), "remote", "remove", "origin")
	})
	dir := filepath.Join(root, "work")
	grow := func(file, text string) {
		t.Helper()
		f, err := os.OpenFile(filepath.Join(dir, file), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	grow(".git-board.toml", more)
	config := ""
	for name, urls := range remotes {
		config += "[remote \"" + name + "\"]\n\tfetch = +refs/heads/*:refs/remotes/" + name + "/*\n"
		for i, u := range strings.Fields(urls) {
			config += "\t" + []string{"url", "pushurl"}[min(i, 1)] + " = " + u + "\n"
		}
	}
	if ds != "" {
		config += "[board]\n\tdatastore = " + ds + "\n"
	}
	grow(".git/config", config)
	b, err := Open(t.Context(), dir, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	if ds != "" { // the person of the git board is not in this one
		me, err := b.People.New(t.Context(), "dev", "dev@example.com")
		if err != nil {
			t.Fatal(err)
		}
		b.Issues.Me = me.ID
	}
	return dir, b
}

func ghTable(name, project, more string) string {
	return "\n[forges." + name + "]\nkind = \"github\"\nproject = \"" + project + "\"\n" + more
}

// Only a board whose every place says "private" is one the team alone
// reads. Serial: it swaps OpenForge.
func TestWhyNotPrivate(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	placesOf(t, map[string]forge.Visibility{"o/private": forge.Private, "o/private2": forge.Private, "o/public": forge.Public, "o/internal": forge.Internal, "o/fails": "", "o/hangs": "hangs", "o/odd": "odd", "42": forge.Private})
	at := func(p string) string { return "https://github.com/o/" + p + ".git" }
	origin := func(p string) map[string]string { return map[string]string{"origin": at(p)} }
	const on, off = "sync = true\n", "sync = false\n"
	md := "markdown:board"
	const noForge = "origin goes to a host that is no forge, so nobody can say who reads it"
	const folder = "origin goes to a folder, so nobody can say who reads it"
	const elsewhere = "git can push to a place that is no named remote: "
	for name, c := range map[string]struct {
		ds      string
		remotes map[string]string
		forges  string
		why     string   // "" for private
		config  []string // a git config key and its value
	}{
		"a second push URL that is a folder":    {"", map[string]string{"origin": at("private") + " " + at("private") + " /srv/www/public.git"}, "", folder, nil},
		"a second push URL that is file://":     {"", map[string]string{"origin": at("private") + " " + at("private") + " file:///srv/www/public.git"}, "", folder, nil},
		"a second push URL that does not parse": {"", map[string]string{"origin": at("private") + " " + at("private") + " https://git.example.org/a%zz.git"}, "", noForge, nil},
		"insteadOf a folder":                    {"", origin("private"), "", folder, []string{"url./srv/mirror/.insteadOf", "https://github.com/"}},
		"pushInsteadOf a folder":                {"", origin("private"), "", folder, []string{"url./srv/mirror/.pushInsteadOf", "https://github.com/"}},
		"pushDefault, a URL":                    {"", origin("private"), "", elsewhere + "remote.pushdefault", []string{"remote.pushDefault", at("public")}},
		"pushDefault, a remote":                 {"", origin("private"), "", "", []string{"remote.pushDefault", "origin"}},
		"a branch's pushRemote, a URL":          {"", origin("private"), "", elsewhere + "branch.x.pushremote", []string{"branch.x.pushRemote", at("public")}},
		"a branch's remote, a URL":              {"", origin("private"), "", elsewhere + "branch.x.remote", []string{"branch.x.remote", at("public")}},
		"a branch's remote, this one":           {"", origin("private"), "", "", []string{"branch.x.remote", "."}},
		"a group with a URL":                    {"", origin("private"), "", elsewhere + "remotes.all", []string{"remotes.all", "origin " + at("public")}},
		"a group of remotes":                    {"", origin("private"), "", "", []string{"remotes.all", "origin"}},
		"PostgreSQL, pushDefault":               {"pg", nil, "", "", []string{"remote.pushDefault", at("public")}},
		"private":                               {"", origin("private"), "", "", nil},
		"public":                                {"", origin("public"), "", "origin is public", nil},
		"internal":                              {"", origin("internal"), "", "origin is internal, everyone signed in there can read it", nil},
		"an answer nobody knows":                {"", origin("odd"), "", "origin does not say who can read it", nil},
		"an error":                              {"", origin("fails"), "", "origin could not be checked: 404", nil},
		"no answer in time":                     {"forge", nil, ghTable("gh", "o/hangs", on), "the forge gh did not answer in time", nil},
		"no login":                              {"", origin("nobody"), "", "origin could not be checked: no login for github.com", nil},
		"no remote, no forge":                   {"", nil, "", "the board has no forge and no git remote, so nobody can say who will read it", nil},
		"a host that is no forge":               {"", map[string]string{"origin": "https://git.example.org/o/r.git"}, "", "origin goes to a host that is no forge, so nobody can say who reads it", nil},
		"a folder":                              {"", map[string]string{"origin": "/srv/r.git"}, "", folder, nil},
		"two private remotes":                   {"", map[string]string{"origin": at("private"), "copy": at("private2")}, "", "", nil},
		"a public remote beside":                {"", map[string]string{"origin": at("private"), "copy": at("public")}, "", "copy is public", nil},
		"two reasons": {"", map[string]string{"origin": at("public"), "copy": at("nobody"), "disk": "/srv/r.git"}, "",
			"disk goes to a folder, so nobody can say who reads it; copy could not be checked: no login for github.com; origin is public", nil},
		"a folder beside":                        {"", map[string]string{"origin": at("private"), "copy": "/srv/r.git"}, "", "copy goes to a folder, so nobody can say who reads it", nil},
		"a push URL that is no forge":            {"", map[string]string{"origin": at("private") + " " + at("private") + " https://git.example.org/o/r.git"}, "", "origin goes to a host that is no forge, so nobody can say who reads it", nil},
		"a public push URL":                      {"", map[string]string{"origin": at("private") + " " + at("private") + " " + at("public")}, "", "origin is public", nil},
		"a port nobody named":                    {"", map[string]string{"origin": "https://gitlab.corp:8443/o/private.git"}, "", "origin has a port that no forge in the settings names, so nobody can say who reads it", nil},
		"an SSH port nobody named":               {"", map[string]string{"origin": "ssh://git@gitlab.corp:2222/o/private.git"}, "", "origin has a port that no forge in the settings names, so nobody can say who reads it", nil},
		"a port the settings name":               {"", map[string]string{"origin": "https://gitlab.corp:8443/o/private.git"}, "[forges.lab]\nkind = \"gitlab\"\nhost = \"gitlab.corp:8443\"\nproject = \"42\"\nsync = true\n", "", nil},
		"https's own port":                       {"", map[string]string{"origin": "https://github.com:443/o/private.git"}, "", "", nil},
		"private remote and forge":               {"", origin("private"), ghTable("gh", "o/private2", on), "", nil},
		"private remote, public forge":           {"", origin("private"), ghTable("gh", "o/public", on), "the forge gh is public", nil},
		"private remote, public forge, off":      {"", origin("private"), ghTable("gh", "o/public", off), "the forge gh is public", nil},
		"private remote, public forge read":      {"", origin("private"), ghTable("gh", "o/public", on+"way = \"pull\"\n"), "", nil},
		"public remote, private forge":           {"", origin("public"), ghTable("gh", "o/private", on), "origin is public", nil},
		"no remote, private forge":               {"", nil, ghTable("gh", "o/private", on), "", nil},
		"Markdown, private":                      {md, origin("private"), "", "", nil},
		"Markdown, public":                       {md, origin("public"), "", "origin is public", nil},
		"Markdown, no remote":                    {md, nil, "", "the board has no forge and no git remote, so nobody can say who will read it", nil},
		"the forge alone, private":               {"forge", origin("public"), ghTable("gh", "o/private", on), "", nil},
		"the forge alone, public":                {"forge", origin("private"), ghTable("gh", "o/public", on), "the forge gh is public", nil},
		"the forge alone, none":                  {"forge", nil, "", "the board has no forge and no git remote, so nobody can say who will read it", nil},
		"PostgreSQL, no forge":                   {"pg", nil, "", "", nil},
		"PostgreSQL, public remote":              {"pg", map[string]string{"copy": at("public")}, "", "", nil},
		"PostgreSQL, public forge":               {"pg", nil, ghTable("gh", "o/public", on), "the forge gh is public", nil},
		"PostgreSQL, public forge in origin":     {"pg", origin("public"), "", "the forge github is public", nil},
		"PostgreSQL, private forge":              {"pg", nil, ghTable("gh", "o/private", on), "", nil},
		"PostgreSQL, forge that does not answer": {"pg", nil, ghTable("gh", "o/hangs", on), "the forge gh did not answer in time", nil},
	} {
		t.Run(name, func(t *testing.T) {
			ds := c.ds
			if ds == "pg" {
				ds = "postgres://" + pgURL(pgtest.DSN(t))
			}
			_, b := placeBoard(t, ds, c.remotes, c.forges)
			if c.config != nil {
				gitT(t, b.Dir, append([]string{"config", "--add"}, c.config...)...)
			}
			// git's own calls take from the same wait: it is short only where
			// a place never answers, and there git is asked nothing
			was := privateWait
			privateWait = time.Minute
			if strings.Contains(c.why, "in time") {
				privateWait = 50 * time.Millisecond
			}
			defer func() { privateWait = was }()
			if got := strings.Join(b.whyNotPrivate(t.Context()), "; "); got != c.why {
				t.Errorf("why = %q, want %q", got, c.why)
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
				if (v.KeptHere != nil) != (here > 0 && what[0] == '+') {
					t.Errorf("%s: kept %+v", what, v.KeptHere)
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
			if k := v.KeptHere; k.Path != b.hereFindings().Where(is.ID) || len(k.Why) != 1 || !strings.HasSuffix(k.Why[0], " is public") {
				t.Errorf("kept %+v", k)
			}
			v = act(CycleAct{Action: "security-look", Body: "Read."})
			at("+public, a look beside it", v, 4, 2)
			if got := strings.Join(v.KeptHere.Why, ";"); got != "the issue has a finding that is only here" {
				t.Errorf("a look: %s", got)
			}

			vis["o/r"] = forge.Private // its finding is here still
			before := asked.Load()
			v = act(CycleAct{Action: "settle-finding", Comment: fs[1].ID, State: "fixed"})
			at("+private again, the answer", v, 4, 3)
			if got := strings.Join(v.KeptHere.Why, ";"); got != "its finding is only here" {
				t.Errorf("an answer: %s", got)
			}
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

// A request from another machine records nothing of the security step,
// whatever the board and this clone have: one refusal, which says where to
// record it, and not to post it. Nobody to write as is refused before
// anything is kept, and nothing is written over a file that does not read.
func TestAFindingFromAnotherMachine(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	_, b, id, _ := secured(t) // its origin is a folder
	acts := []CycleAct{{Action: "security-finding", Severity: "high", Body: "x"}, {Action: "security-look", Body: "x"}, {Action: "settle-finding", Comment: "x", State: "fixed"}}
	refusals := func() (out []string) {
		t.Helper()
		for _, a := range acts {
			a.Name = id
			_, err := b.Act(Elsewhere(ctx), a)
			if err == nil || Classify(err) != Forbidden {
				t.Fatalf("%s: %v", a.Action, err)
			}
			out = append(out, err.Error())
		}
		return out
	}
	none := refusals()
	if !strings.Contains(none[0], "recorded on the machine that holds the clone. Do not post it as a comment: everyone could read it") {
		t.Errorf("the refusal: %s", none[0])
	}
	path := b.hereFindings().Where(id)
	keepHere(t, b, id, anEntry("low", "x"))
	if some := refusals(); !slices.Equal(some, none) {
		t.Errorf("a finding here changes the refusal: %q", some)
	}
	me := b.Issues.Me
	b.Issues.Me = ""
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "security-finding", Severity: "low", Body: "x"}); err == nil || Classify(err) != NoMe {
		t.Errorf("as nobody: %v", err)
	}
	b.Issues.Me = me
	if err := os.WriteFile(path, []byte("sEcReT"), 0o600); err != nil {
		t.Fatal(err)
	}
	if broken := refusals(); !slices.Equal(broken, none) {
		t.Errorf("a broken file changes the refusal: %q", broken)
	}
	if data, _ := os.ReadFile(path); string(data) != "sEcReT" {
		t.Errorf("written over: %s", data)
	}
}

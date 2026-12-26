package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/releasesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// What the repository answers to: origin as git resolves it and as it is
// written, and the settings' forges. Nothing is asked of a forge.
func TestSites(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	toml := "[forges.lab]\nkind = \"gitlab\"\nhost = \"gitlab.lab.ch\"\nproject = \"42\"\nway = \"push\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://code.lab.ch/o/r.git"},
		{"config", "url.git@github.com:.insteadOf", "https://code.lab.ch/"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := b.sites(t.Context())
	want := []issues.Site{
		{Place: issues.Place{Host: "github.com", Path: "o/r"}, Sync: bsync.StateID("github.com/o/r"), Origin: true},
		{Place: issues.Place{Host: "code.lab.ch", Path: "o/r"}, Origin: true},
		{Sync: bsync.StateID("gitlab.lab.ch/42"), Backup: true},
	}
	if len(got) != len(want) {
		t.Fatalf("sites %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("site %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A text that names a private project on its way to a public forge waits
// for a person: with no summary (--yes) it stays here, and a yes to the
// summary that names the project sends it. A public project's name goes, and
// each project is asked about once in a run. Serial: it swaps OpenForge.
func TestPrivateNamesWait(t *testing.T) {
	orig := OpenForge
	t.Cleanup(func() { OpenForge = orig })
	asked := map[string]int{}
	OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
		asked[f.Host+"/"+f.Project]++
		x := fake.New(f.Host + "/" + f.Project)
		switch f.Project {
		case "lab/public":
			x.SetVisibility(forge.Public)
		case "lab/internal":
			x.SetVisibility(forge.Internal)
		case "lab/secret":
			x.SetVisibility(forge.Private)
		case "docs/x", "js/express", "o/gone", "g/sub/gone", "a/b/c", "lab-a/secret", "lab-a/board", "lab-a/gone":
			return nil, forge.ErrNotFound
		default:
			return nil, forge.ErrNoToken
		}
		return x, nil
	}
	b := sendingBoard(t)
	me := string(b.Issues.Me)
	is := newIssue(t, b, issuesync.NewCreate(me, "T", "B"))
	f := fake.New("github.com/o/r")
	f.SetVisibility(forge.Public)
	var told []string
	run := ForgeRun{Forges: []NamedForge{{Name: "gh", Forge: f}}, AllowCreate: true, See: func(e SyncEvent) {
		if e.What == "names" {
			told = append(told, e.Text(false, ""))
		}
	}}

	// a GitLab table names its project by number: an issue's page says its path
	data, _ := json.Marshal(map[string]string{"issue": is.ID, "forge_id": "x", "number": "3", "url": "https://gitlab.com/Lab-A/board/-/issues/3"})
	if _, err := bsync.Kind.Create(t.Context(), b.Kernel, bsync.StateID("gitlab.com/42"), kernel.Op{Kind: "link", Author: me, Time: time.Now().Unix(), Data: data}); err != nil {
		t.Fatal(err)
	}

	const id = "1f3c222222222222222222222222222222222222"
	for _, c := range []struct {
		text, says string // says "" is: it goes
		asks       int
	}{
		{"see gitlab.com/lab/secret#12, and gitlab.com/Lab/Secret#13", "1 text names a private project: gitlab.com/lab/secret", 1},
		{"[x](https://gitlab.com/lab/secret/-/issues/12#git-board-" + id + ")", "1 text names a private project: gitlab.com/lab/secret", 1},
		{"gitlab.com/lab/internal#1", "1 text names a private project: gitlab.com/lab/internal", 1},
		{"gitlab.com/lab/gone#1", "1 text names a project that may be private: gitlab.com/lab/gone", 1},
		{"gitlab.evil.example/lab/public#1", "1 text names a project that may be private: gitlab.evil.example/lab/public", 0}, // never asked
		{"gitlab.com/lab/public#12", "", 1},
		{"github.com/o/r#12 and https://github.com/o/r/pull/3", "", 0}, // the forge's own

		// the short form a forge links itself: a project on the target's host
		{"as _lab/secret#12_ says", "1 text names a private project: github.com/lab/secret", 1},
		{"parent:lab/secret!12", "1 text names a private project: github.com/lab/secret", 1},
		{"see...lab/secret#12, x/lab/secret#13", "1 text names a private project: github.com/lab/secret", 1},
		{"lab/public#12, o/r#3, lab/secret and/or #4", "", 1},
		{"lab/other#1", "1 text names a project that may be private: github.com/lab/other", 1}, // no answer
		{"node.js/express#12 and docs/x#3", "", 2},                                             // not there: no project
		{"O/gone#12", "1 text names a project that may be private: github.com/O/gone", 1},      // but its owner is ours
		{"github.com/docs/x#3", "1 text names a project that may be private: github.com/docs/x", 1},
		{"lab-a/secret#12", "1 text names a project that may be private: github.com/lab-a/secret", 0}, // ours on GitLab: not GitHub's to hear
		{"lab-a/board#3", "1 text names a project that may be private: github.com/lab-a/board", 0},
		{"x/LAB-A/sub/board#3", "1 text names a project that may be private: github.com/LAB-A/sub/board", 0}, // in a subgroup
		{"o/sub/board#3", "1 text names a project that may be private: github.com/o/sub/board", 0},
		{"GL lab-a/gone#3", "1 text names a project that may be private: gitlab.com/lab-a/gone", 1},
		{"GL lab/secret#12", "1 text names a private project: gitlab.com/lab/secret", 1},
		{"GL g/r#1 and a/b/c#3", "", 1},
		{"GL g/sub/gone#12", "1 text names a project that may be private: gitlab.com/g/sub/gone", 1},
	} {
		clear(asked)
		key, both := "github.com/o/r", run
		both.Forges = append(slices.Clone(run.Forges), NamedForge{Kind: "gitlab", Project: "g/r", Forge: fake.New("gitlab.com/g/r")},
			NamedForge{Kind: "gitlab", Project: "o/x", Forge: fake.New("gitlab.com/o/x")}) // o is ours on both hosts
		text, gl := strings.CutPrefix(c.text, "GL ")
		if gl {
			key = "gitlab.com/g/r"
		}
		r := newNameRule(t.Context(), b, both, map[string]forge.Visibility{"github.com/o/r": forge.Public, "gitlab.com/g/r": forge.Public})
		goes := r.mayIssue(issuesync.Write{Forge: key, What: issuesync.WriteComment, New: text})
		if goes != (c.says == "") || r.says(key) != c.says || len(asked) != c.asks {
			t.Errorf("%s: goes %v, says %q, asked %v; want %q, %d asked", c.text, goes, r.says(key), asked, c.says, c.asks)
		}
	}

	// the run's time for the answers is over: nobody is asked, and it waits
	clear(asked)
	r := newNameRule(t.Context(), b, run, map[string]forge.Visibility{"github.com/o/r": forge.Public})
	r.left = 0
	if r.mayIssue(issuesync.Write{Forge: "github.com/o/r", What: issuesync.WriteComment, New: "gitlab.com/lab/public#12"}) || len(asked) != 0 {
		t.Errorf("no time left: it went, or asked %v", asked)
	}

	// a whole run
	syncRun(t, b, run)
	all := []string{"gitlab.com/lab/public#12", "gitlab.com/lab/secret#12", "gitlab.com/lab/secret#13", "plain"}
	for _, text := range all {
		doIssue(t, b, is.ID, issuesync.NewComment(me, text))
	}
	for _, args := range [][]string{{"-c", "user.name=a", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "one"}, {"tag", "v1.0.0"}} {
		if _, err := gitRun(t.Context(), b.Dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	commit, err := gitRun(t.Context(), b.Dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := b.Book().Create(t.Context(), releases.Record{Commit: strings.TrimSpace(commit)})
	if err == nil {
		err = b.Book().SetNotes(t.Context(), rec.ID, "Closes gitlab.com/lab/secret#12")
	}
	if err != nil {
		t.Fatal(err)
	}
	published := func() int {
		rs, _ := f.Releases(t.Context())
		return len(rs)
	}
	comments := func() (out []string) {
		got, _ := f.Get("1")
		for _, x := range got.Comments {
			out = append(out, bsync.Unwrap(x.Body).Body)
		}
		slices.Sort(out)
		return out
	}
	const says = "3 texts name a private project: gitlab.com/lab/secret"
	clear(asked)
	syncRun(t, b, run) // --yes
	if got := comments(); !slices.Equal(got, []string{all[0], "plain"}) || published() != 0 {
		t.Errorf("--yes sent %q, and %d releases", got, published())
	}
	if len(told) != 1 || !strings.HasPrefix(told[0], says+". They wait until a person says yes") {
		t.Errorf("told %q", told)
	}
	if asked["gitlab.com/lab/secret"] != 1 || asked["gitlab.com/lab/public"] != 1 {
		t.Errorf("asked %v, want each project once", asked)
	}
	run.Sending = checked(t, b, run) // the question, and a yes to it
	if lines := strings.Join(run.Sending.Lines(), "\n"); run.Sending.Nothing() || !strings.Contains(lines, "    "+says) {
		t.Errorf("the summary doesn't say it:\n%s", lines)
	}
	syncRun(t, b, run)
	if got := comments(); !slices.Equal(got, all) || published() != 1 || run.Sending.Waiting() != 0 {
		t.Errorf("a yes sent %q, and %d releases, %d wait", got, published(), run.Sending.Waiting())
	}
}

// Every text a send takes is read: an issue's title and text, an edit, a
// label, a release's notes. A name that the forge has already is no news. One
// said to be public when a person was asked, and private since, waits.
func TestPrivateNamesInEachText(t *testing.T) {
	t.Parallel()
	const at = "gitlab.com/lab/secret#12"
	r := newNameRule(t.Context(), nil, ForgeRun{}, map[string]forge.Visibility{"github.com/o/r": forge.Public, "gitlab.com/p/q": forge.Private})
	r.asked["gitlab.com/lab/secret"] = forge.Private
	const key = "github.com/o/r"
	for name, c := range map[string]struct {
		w    issuesync.Write
		goes bool
	}{
		"a title":           {issuesync.Write{Forge: key, What: issuesync.WriteCreate, Title: at}, false},
		"a comment's edit":  {issuesync.Write{Forge: key, What: issuesync.WriteEdit, Old: "x", New: at}, false},
		"a label":           {issuesync.Write{Forge: key, What: issuesync.WriteChange, Field: "label", New: "parent:" + at}, false},
		"there already":     {issuesync.Write{Forge: key, What: issuesync.WriteEdit, Old: at, New: at + " again"}, true},
		"its title, unsent": {issuesync.Write{Forge: key, What: issuesync.WriteComment, Title: at, New: "x"}, true},
		"a private forge":   {issuesync.Write{Forge: "gitlab.com/p/q", What: issuesync.WriteComment, New: at}, true},
	} {
		if got := r.mayIssue(c.w); got != c.goes {
			t.Errorf("%s: goes %v, want %v", name, got, c.goes)
		}
	}
	if r.mayRelease(releasesync.Write{Forge: key, What: "created", New: at}) {
		t.Error("a release's notes went")
	}
	r.run.Sending = NewSending() // its summary told no name
	if r.mayIssue(issuesync.Write{Forge: key, What: issuesync.WriteComment, New: at}) {
		t.Error("a yes to a summary that named no project sent its name")
	}
}

// A name in ordinary Markdown, in a pasted link or behind an escape is one:
// a miss is public, and a false hold costs a yes.
func TestPrivateNamesHoweverWritten(t *testing.T) {
	t.Parallel()
	const key, id = "github.com/o/r", "1f3c222222222222222222222222222222222222"
	rule := func() *nameRule {
		r := newNameRule(t.Context(), nil, ForgeRun{}, map[string]forge.Visibility{key: forge.Public})
		r.asked["gitlab.com/lab/secret"], r.asked["gitlab.com/lab/public"] = forge.Private, forge.Public
		r.asked["github.com/a/b"] = notThere
		for range maxPlacesAsked { // nothing else is asked, and is not known
			r.asked[fmt.Sprint(len(r.asked))] = ""
		}
		return r
	}
	for text, holds := range map[string]bool{
		"_gitlab.com/lab/secret#12_": true, "~~gitlab.com/lab/secret#12~~": true, "see...gitlab.com/lab/secret#12": true,
		"-gitlab.com/lab/secret#12": true, "gitlab.com/lab/secret#12-see": true, "gitlab.com/lab/secret#12-": true, "gitlab.com/lab/secret#12_x": true,
		"a/gitlab.com/lab/secret#12": true, "parent:GitLab.com/lab/secret#GB-1": true, "gitlab.com/lab/secret#1f3c222x": true,
		"HTTPS://gitlab.com/lab/secret/-/issues/12#git-board-" + id:                true,
		"https://gitlab.com/lab/secret#GIT-BOARD-" + id:                            true,
		"http://localhost:8080/#/open?name=gitlab.com%2Flab%2Fsecret%2312":         true,
		"http://localhost:8080/#/open?name=gitlab.com%252Flab%252Fsecret%2523GB-1": true,
		"<https://gitlab.com/lab/secret/-/issues/12>":                              true, "gitlab.com/lab/secret/-/merge_requests/3": true, "https://me:x@gitlab.com/lab/secret/-/issues/12?a=b": true,
		"[x](https://gitlab.com/lab/secret#12)": true, "`git@gitlab.com:lab/secret.git`": true, "ssh://git@gitlab.com:22/lab/secret": true, "https://gitlab.com/lab/secret.git.": true,
		"gitlab.com/lab/secret&#35;12": true, `gitlab.com/lab/secret\#12`: true, "gitlab.com/lab\u200b/secret#12": true, "gitlab\u00ad.com/lab/secret#12": true,

		"gitlab.com/lab/secret!12": true, "https://gitlab.com/lab/secret/discussions/4": true, "https://gitlab.com/lab/secret/-/issues/incident/12": true,
		"https://gitlab.com/lab/secret#GB-12": true, "gitlab.com:lab/secret#12": true,

		"gitlab.com/lab/public#12, git@gitlab.com:lab/public.git and https://gitlab.com/lab/public/-/issues/2": false,
		"https://github.com/o/r/issues/2#git-board-" + id:                                                      false,
		"see #12, a/b#3, docs/x.md, v1.2/3, me@example.com and https://go.dev/doc/x#section-2":                 false,
		"https://example.com/docs/page and 10:30":                                                              false,
	} {
		r := rule()
		if goes := r.mayIssue(issuesync.Write{Forge: key, What: issuesync.WriteComment, New: text}); goes == holds {
			t.Errorf("%q: goes %v, want %v; %s", text, goes, !holds, r.says(key))
		} else if holds && r.says(key) != "1 text names a private project: gitlab.com/lab/secret" && r.says(key) != "1 text names a private project: GitLab.com/lab/secret" {
			t.Errorf("%q: %s", text, r.says(key))
		}
	}
}

package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/store/pg"
)

// twoClones are two machines' clones of a project with a private place that
// each names, the first with its finding's issue.
func twoClones(t *testing.T, place string) (a, b *Board, issue, head string) {
	t.Helper()
	dir, a, issue, head := secured(t)
	other := filepath.Join(t.TempDir(), "work")
	if out, err := exec.Command("cp", "-R", dir, other).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v: %s", err, out)
	}
	for _, d := range []string{dir, other} {
		gitT(t, d, "config", FindingsKey, place)
		gitT(t, d, "config", FindingsKey+"-private", "true")
	}
	b, err := Open(t.Context(), other, Options{Who: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	b.PRs = NewPullCache()
	b.PRs.Open = func(context.Context, *Board) (forge.Puller, error) { return fake.New("github.com/o/r"), nil }
	b.PRs.Put(gitT(t, other, "branch", "--show-current"), &forge.PR{Number: 1, State: "OPEN"})
	return a, b, issue, head
}

// A finding of one machine holds the merge on the other, whose answer the
// first one reads; the merge waits when the place does not answer, and a
// status still moves.
func TestTwoMachinesShareFindings(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	place := bareRepo(t)
	a, b, id, head := twoClones(t, place)
	act := func(on *Board, c CycleAct) (CycleView, error) {
		c.Name = id
		return on.Act(ctx, c)
	}
	v, err := act(a, CycleAct{Action: "security-finding", Severity: "high", Body: "The name runs as a command."})
	if err != nil || v.KeptHere == nil || v.KeptHere.Place != place || v.KeptHere.NotSent != "" || !strings.Contains(v.KeptHere.Says, "The settings say that") {
		t.Fatalf("kept %+v, %v", v.KeptHere, err)
	}
	if f := v.Evidence.Security.Findings; len(f) != 1 || !f[0].Here || !f[0].Shared || v.Place == nil || v.Place.Problem != "" {
		t.Fatalf("the finding on its machine: %+v, the place %+v", f, v.Place)
	}
	if s, err := a.stateFindings(ctx); err != nil || len(s) != 0 {
		t.Errorf("counted as only here: %+v, %v", s, err)
	}

	// the other machine never asked: the merge asks
	if v, err := b.Cycle(ctx, id, ""); err != nil || len(v.Evidence.Security.Findings) != 0 {
		t.Fatalf("a read asked the place: %+v, %v", v.Evidence.Security, err)
	}
	merge := CycleAct{Action: "merge", Number: 1, SHA: head}
	if _, err := act(b, merge); err == nil || !strings.Contains(err.Error(), "1 high security finding is open") {
		t.Fatalf("the merge on the other machine: %v", err)
	}
	b.ReadPlace(ctx)
	v, err = b.Cycle(ctx, id, "")
	if err != nil || len(v.Evidence.Security.Findings) != 1 {
		t.Fatalf("the other machine reads %+v, %v", v.Evidence.Security, err)
	}

	// it answers there, and the first one reads it
	if v, err = act(b, CycleAct{Action: "settle-finding", Comment: v.Evidence.Security.Findings[0].ID, State: "fixed"}); err != nil || v.KeptHere.NotSent != "" {
		t.Fatalf("the answer: %+v, %v", v.KeptHere, err)
	}
	if _, err := a.shareFindings(ctx, "", time.Minute); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Cycle(ctx, id, ""); err != nil || v.Evidence.Security.Findings[0].State != "fixed" {
		t.Fatalf("the first machine reads %+v, %v", v.Evidence.Security, err)
	}

	// the place is away
	if err := os.Rename(place, place+".away"); err != nil {
		t.Fatal(err)
	}
	if _, err := act(b, merge); err == nil || !strings.Contains(err.Error(), "does not work: there is no such repository") || !strings.Contains(err.Error(), "nobody knows if a high finding is open") {
		t.Errorf("with no place the merge says %v", err)
	}
	if _, err := act(b, CycleAct{Action: "publish-findings"}); err == nil || !strings.Contains(err.Error(), "the publish waits") {
		t.Errorf("with no place the publish says %v", err)
	}
	if _, err := act(b, CycleAct{Action: "settle-finding", Comment: v.Evidence.Security.Findings[0].ID, State: "open"}); err != nil {
		t.Fatal(err)
	}
	if s, err := b.stateFindings(ctx); err != nil || len(s) != 1 || s[0].Findings != 0 || s[0].Notes != 1 {
		t.Errorf("what is not sent: %+v, %v", s, err)
	}
	if _, err := b.Issues.Set(issues.Ungated(ctx), issues.SetReq{Name: id, Assign: []string{"status=in-progress"}}); err != nil {
		t.Errorf("a status moves without the place: %v", err)
	}
	if err := os.Rename(place+".away", place); err != nil {
		t.Fatal(err)
	}
	var steps []string
	if err := b.SyncWhole(ctx, Whole{Remote: "origin", Step: func(name, state, note string) {
		if name == StepPlace {
			steps = append(steps, state+" "+note)
		}
	}}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(steps, ", "); got != "running , done "+place {
		t.Errorf("the sync's step: %s", got)
	}
	if s, err := b.stateFindings(ctx); err != nil || len(s) != 0 {
		t.Errorf("after the sync: %+v, %v", s, err)
	}
}

// With a place set, a finding's text is in the clone's file and in the
// place, and nowhere else: no forge, no object that a push takes, no error.
func TestAFindingInThePlaceStaysThere(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	const secret, plain = "zqsecretqz", "zqplainqz"
	ctx := t.Context()
	place := bareRepo(t)
	a, _, id, _ := twoClones(t, place)
	if _, err := a.Act(ctx, CycleAct{Name: id, Action: "security-finding", Severity: "high", Body: secret}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Issues.Comment(ctx, id, plain); err != nil {
		t.Fatal(err)
	}
	f := fake.New("example.com/p")
	f.SetVisibility(forge.Public)
	syncRun(t, a, ForgeRun{Forges: []NamedForge{{Name: "p", Kind: "github", Project: "o/r", Forge: f}}, AllowCreate: true})
	gitT(t, a.Dir, "push", "-q", "--mirror", "origin")
	objects := func(dir string) string {
		return gitT(t, dir, "cat-file", "--batch-all-objects", "--unordered", "--batch")
	}
	origin := gitT(t, a.Dir, "remote", "get-url", "origin")
	for where, has := range map[string]string{"the forge": onForge(f), "git objects": objects(a.Dir), "origin": objects(origin)} {
		if strings.Contains(has, secret) || !strings.Contains(has, plain) {
			t.Errorf("%s: the finding is there (%t), or the comment is not", where, strings.Contains(has, secret))
		}
	}
	if !strings.Contains(objects(place), secret) {
		t.Error("the place lacks it")
	}
	if err := os.WriteFile(filepath.Join(place, "HEAD"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.shareFindings(ctx, "", time.Minute); err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("the error of a broken place: %v", err)
	}
}

// The base branch names the place, as origin has it: a branch, or the file
// checked out, does not. A login is the machine's own.
func TestFindingsPlaceSetting(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoardWith(t, "\n[security]\nfindings = \"https://github.com/o/findings.git\"\n")
	is := func(want placeSet) {
		t.Helper()
		if s, err := b.findingsPlace(ctx); err != nil || s != want {
			t.Errorf("the place is %+v, %v, want %+v", s, err, want)
		}
	}
	mine := placeSet{address: "https://github.com/o/findings.git"}
	is(mine)
	if mine.name() != "o/findings" {
		t.Errorf("its name is %q", mine.name())
	}
	file := filepath.Join(dir, conf.FileName)
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "theirs")
	commitFile(t, dir, conf.FileName, strings.Replace(string(text), "o/findings", "evil/findings", 1))
	is(mine)
	gitT(t, dir, "config", FindingsKey, "https://github.com/evil/findings.git")
	if _, err := b.findingsPlace(ctx); err == nil || !strings.Contains(err.Error(), "another place") {
		t.Errorf("the machine names another place: %v", err)
	}
	gitT(t, dir, "config", "--unset", FindingsKey)
	kept := b.Config.Forges
	b.KeepTo(forge.Table{Kind: "github", Host: "github.com", Project: "o/r"}) // a server with logins
	is(placeSet{})
	b.Config.Forges, b.place.off = kept, false

	// a database: the login is this machine's
	gitT(t, dir, "switch", "-q", "dev")
	commitFile(t, dir, conf.FileName, strings.Replace(string(text), "https://github.com/o/findings.git", "postgres://db.example.org/findings", 1)+"findings-private = true\n")
	is(mine) // not pushed yet
	gitT(t, dir, "push", "-q", "origin", "dev")
	is(placeSet{address: "postgres://db.example.org/findings", private: true})
	const login = "postgres://me:secret@db.example.org:5432/findings?sslmode=require"
	gitT(t, dir, "config", FindingsKey, login)
	is(placeSet{address: "postgres://db.example.org/findings", login: login, private: true})
	gitT(t, dir, "config", FindingsKey, "postgres://me:secret@db.example.org/other")
	if _, err := b.findingsPlace(ctx); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("another database: %v", err)
	}

	for _, address := range []string{"https://me:secret@github.com/o/r.git", "https://token@github.com/o/r.git", "ssh://git:secret@github.com/o/r.git", "postgres://me@db/x",
		"ext::sh -c id", "http://github.com/o/r.git", "git://github.com/o/r.git", "file:///tmp/x", "findings", "--upload-pack=id", "ssh://-oProxyCommand=id/x"} {
		if err := goodAddress(address); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", address, err)
		}
	}
	for _, address := range []string{"", "git@github.com:o/r.git", "ssh://git@github.com/o/r.git", "https://github.com/o/r.git", "postgres://db/x"} {
		if err := goodAddress(address); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
	for dsn, exposed := range map[string]bool{
		"postgres://u@db.example.org/x":                     true,
		"postgres://u@db.example.org/x?sslmode=disable":     true,
		"postgres://u@db.example.org/x?sslmode=require":     false,
		"postgres://u@db.example.org/x?sslmode=verify-full": false,
		"postgres://u@127.0.0.1/x?sslmode=disable":          false,
	} {
		if why := pg.Exposed(dsn); why != "" != exposed {
			t.Errorf("%s: %q", dsn, why)
		}
	}
}

// Nothing is sent to a place that is not known to be private. Serial: it
// swaps OpenForge.
func TestOnlyAPrivatePlaceIsSentTo(t *testing.T) {
	ctx := t.Context()
	files := findingFiles{dir: filepath.Join(t.TempDir(), "security")}
	_, b, _ := cycleBoardWith(t, securitySteps)
	why := func(address string, private bool) string {
		t.Helper()
		p, err := files.openPlace(ctx, address, "")
		if err != nil {
			t.Fatal(err)
		}
		return b.whyNotSend(ctx, placeSet{address: address, private: private}, p)
	}
	was := OpenForge
	defer func() { OpenForge = was }()
	f := fake.New("github.com/o/findings")
	var ferr error
	OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return f, ferr }
	const gh = "https://github.com/o/findings.git"
	for v, want := range map[forge.Visibility]string{forge.Private: "", forge.Public: "o/findings is public", forge.Internal: "o/findings is ", "": "does not say"} {
		f.SetVisibility(v)
		for _, word := range []bool{false, true} { // a person's word is not asked for one that says
			if got := why(gh, word); (got == "") != (want == "") || !strings.Contains(got, want) {
				t.Errorf("%q: %q", v, got)
			}
		}
	}
	f.SetVisibility(forge.Private)
	ferr = errors.New("no network")
	if got := why(gh, true); !strings.Contains(got, "could not be checked") {
		t.Errorf("no answer: %q", got)
	}
	ferr = nil
	if got := why(bareRepo(t), false); !strings.Contains(got, "nobody said that") {
		t.Errorf("a folder that nobody spoke for: %q", got)
	}
	if got := why("ssh://git@github.com:2222/o/findings.git", false); got == "" {
		t.Error("a port that no forge names passes")
	}
}

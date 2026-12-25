package cli

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/tools/ghproject/projectfake"
)

// answering is prompted with stdin read from in, which a test can have do
// something as the person is asked.
func answering(t *testing.T, in io.Reader, args ...string) (out, asked string, code int) {
	t.Helper()
	was := isTerminal
	isTerminal = func(any) bool { return true }
	defer func() { isTerminal = was }()
	root := newRoot()
	var o, e strings.Builder
	root.SetIn(in)
	root.SetOut(&o)
	root.SetErr(&e)
	root.SetContext(ctx)
	if err := runRoot(root, args); err != nil {
		code = exitCode(err)
	}
	return o.String(), e.String(), code
}

// during answers the question after it does something.
type during struct {
	do     func()
	answer io.Reader
}

func (d *during) Read(p []byte) (int, error) {
	if d.do != nil {
		d.do()
		d.do = nil
	}
	return d.answer.Read(p)
}

// hidden is a forge whose visibility can't be read.
type hidden struct{ *fake.Forge }

func (hidden) Visibility(context.Context) (forge.Visibility, error) {
	return "", errors.New("403 forbidden")
}

// sender is a board with an origin and forges, synced once.
type sender struct {
	t           *testing.T
	dir, origin string
	forges      map[string]forge.Forge // by project
	gh          *fake.Forge            // o/r
	ids         map[string]string      // @login and @export, in change's arguments
}

func (s *sender) git(args ...string) string {
	s.t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// change makes a change on the board, as another program would.
func (s *sender) change(args ...string) {
	s.t.Helper()
	exe := []string{"-C", s.dir}
	for _, a := range args {
		if id, ok := s.ids[a]; ok {
			a = id
		}
		exe = append(exe, a)
	}
	if out, errs, code := run(s.t, exe...); code != 0 {
		s.t.Fatalf("%v: %d %s %s", args, code, out, errs)
	}
}

// refs are the board's here and on origin, and the forge's writes: what
// moves when a run writes anything.
func (s *sender) state() string {
	s.t.Helper()
	n := len(s.gh.Writes())
	return s.git("-C", s.dir, "for-each-ref", "refs/board/") + "--\n" + s.git("-C", s.origin, "for-each-ref") + strings.Repeat("w", n)
}

// newSender swaps app.OpenForge and chdirs: serial.
func newSender(t *testing.T, project, toml string) *sender {
	t.Helper()
	dir, ids := newBoard(t)
	t.Chdir(dir)
	s := &sender{t: t, dir: dir, origin: filepath.Join(t.TempDir(), "origin.git"), gh: fake.New("github.com/" + project),
		ids: map[string]string{"@login": string(ids[0]), "@export": string(ids[1])}}
	s.gh.SetVisibility(forge.Public)
	s.forges = map[string]forge.Forge{project: s.gh}
	s.git("init", "-q", "--bare", s.origin)
	s.git("-C", dir, "remote", "add", "origin", s.origin)
	f, err := os.OpenFile(filepath.Join(dir, ".git-board.toml"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("\n[forges.gh]\nkind = \"github\"\nproject = \"" + project + "\"\nsync = true\n" + toml); err != nil {
		t.Fatal(err)
	}
	was := app.OpenForge
	app.OpenForge = func(ctx context.Context, f forge.Table) (forge.Forge, error) {
		if x, ok := s.forges[f.Project]; ok {
			return x, nil
		}
		return was(ctx, f)
	}
	t.Cleanup(func() { app.OpenForge = was })
	out, errs, code := run(t, "sync", "--yes", "--allow-create")
	if code != 0 || errs != "" || len(s.gh.All()) == 0 {
		t.Fatalf("sync --yes: %d %q %q, %d on the forge", code, out, errs, len(s.gh.All()))
	}
	return s
}

// syncOn switches on the forge the first sync left off.
func (s *sender) syncOn() {
	s.t.Helper()
	file := filepath.Join(s.dir, ".git-board.toml")
	text, err := os.ReadFile(file)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(string(text), "sync = false", "sync = true", 1)), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

const wantAsk = `.: this sends:
.:   gh · GitHub · o/r · public, everyone can read it
.:     1 issue changed
.:   Then git push to origin · who can read it isn't known
.:     1 issue, with its comments and any change made since
`

// A sync with something to send says what, and asks. No terminal, or no
// clear yes: nothing is written, here, on origin or on the forge, not even
// by the git pull. r only receives, y sends. With nothing to send, no
// question.
func TestSyncAsks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	s.gh.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	s.change("edit", "@login", "--title", "Login works")
	was := s.state()

	out, errs, code := run(t, "sync")
	if code != 2 || errs != wantAsk+"error: sync failed for 1 of 1 repo(s): [.]; --yes sends without a question\n" ||
		!strings.HasSuffix(out, ".: nothing written: no one is at a terminal to say yes to this. --yes sends it\n") {
		t.Errorf("no terminal: %d\n%s\n%s", code, out, errs)
	}
	if now := s.state(); now != was {
		t.Fatalf("refused, and it wrote:\n%s\nwas\n%s", now, was)
	}
	const question = ".: Send? [y]es, [d]etails, [r]eceive only, [N]o: "
	for _, answer := range []string{"", "\n", "n\n", "send\n", "yess\n"} {
		_, asked, code := prompted(t, answer, "sync")
		if code != 1 || asked != ".: looking at what this sends...\n"+wantAsk+question || s.state() != was {
			t.Errorf("%q: %d\n%s", answer, code, asked)
		}
	}
	_, asked, code := prompted(t, "d\nn\n", "sync")
	if code != 1 || strings.Count(asked, question) != 2 || !strings.Contains(asked, `.:     "Login works": title "Login fails" → "Login works"`+"\n") || s.state() != was {
		t.Errorf("d: %d\n%s", code, asked)
	}

	// r: the forge's issue comes in, nothing goes out
	sent, origin := len(s.gh.Writes()), s.git("-C", s.origin, "for-each-ref")
	out, _, code = prompted(t, "r\n", "sync")
	if code != 0 || !strings.HasSuffix(out, ".: received: nothing sent\n") || len(s.gh.Writes()) != sent || s.git("-C", s.origin, "for-each-ref") != origin {
		t.Errorf("r: %d\n%s", code, out)
	}
	if ls, _, _ := run(t, "ls", "Theirs"); !strings.Contains(ls, "Theirs") {
		t.Errorf("r received nothing: %q", ls)
	}

	out, _, code = prompted(t, "y\n", "sync")
	if fi, _ := s.gh.Get("1"); code != 0 || !strings.HasSuffix(out, ".: synced\n") || fi.Title != "Login works" || s.git("-C", s.origin, "for-each-ref") == origin {
		t.Errorf("y: %d, the forge has %q\n%s", code, fi.Title, out)
	}
	// nothing more to send: no question, terminal or not
	if out, errs, code := run(t, "sync"); code != 0 || errs != "" || !strings.HasSuffix(out, ".: synced\n") {
		t.Errorf("nothing to send: %d %q %q", code, out, errs)
	}
}

// What never asks, with something to send and no terminal; and --yes, which
// sends it with no summary.
func TestSyncAsksNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	s.change("edit", "@login", "--title", "Login works")
	sent := len(s.gh.Writes())
	for _, args := range [][]string{{"sync", "--check"}, {"sync", "--receive"}, {"sync", "--git"}, {"sync", "--only", "pull-changes,pull-new"},
		{"forge", "pull"}, {"forge", "push", "--check"}, {"forge", "sync", "--check"}} {
		if out, errs, code := run(t, args...); code != 0 || errs != "" || len(s.gh.Writes()) != sent {
			t.Errorf("%v: %d %q %q, %d writes", args, code, out, errs, len(s.gh.Writes())-sent)
		}
	}
	if out, errs, code := run(t, "sync", "-y"); code != 0 || errs != "" || len(s.gh.Writes()) != sent+1 {
		t.Errorf("--yes: %d %q %q, %d writes", code, out, errs, len(s.gh.Writes())-sent)
	}
}

// Several paths: each has its question, and a no to one leaves the others.
func TestSyncAsksForEachPath(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	a, b := newSender(t, "o/a", ""), newSender(t, "o/b", "")
	a.change("edit", "@login", "--title", "Login works")
	b.change("edit", "@login", "--title", "Login works")
	atA, atB := a.state(), b.state()
	_, asked, code := prompted(t, "n\ny\n", "sync", a.dir, b.dir)
	if code != 1 || !strings.Contains(asked, a.dir+": Send?") || !strings.Contains(asked, b.dir+": Send?") {
		t.Errorf("%d\n%s", code, asked)
	}
	if a.state() != atA || b.state() == atB {
		t.Error("the no and the yes went to the wrong paths")
	}
}

// A change made while the person reads waits for the next question, and
// the run says so. Every command that asks keeps to it.
func TestAChangeDuringTheQuestionWaits(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	for i, args := range [][]string{{"sync"}, {"forge", "push"}, {"forge", "sync"}} {
		title, newer := "shown by "+strings.Join(args, " "), "newer than "+strings.Join(args, " ")
		s.change("edit", "@login", "--title", "Login "+title)
		in := &during{do: func() { s.change("edit", "@export", "--title", "Export "+newer) }, answer: strings.NewReader("y\n")}
		out, _, code := answering(t, in, args...)
		one, _ := s.gh.Get("1")
		two, _ := s.gh.Get("2")
		if code != 0 || one.Title != "Login "+title || strings.Contains(two.Title, newer) || !strings.HasSuffix(out, "1 newer change waits: the next sync asks about it\n") {
			t.Errorf("%d %v: %d, the forge has %q and %q\n%s", i, args, code, one.Title, two.Title, out)
		}
		if _, errs, code := run(t, "sync"); code != 2 || !strings.Contains(errs, "1 issue changed") {
			t.Errorf("after %v, the next sync doesn't ask about it: %d\n%s", args, code, errs)
		}
		if _, _, code := run(t, "sync", "--yes"); code != 0 {
			t.Fatal("sync --yes")
		}
	}
}

// The forge commands ask as the sync does; a push has nothing to receive.
func TestForgeAsks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	s.change("edit", "@login", "--title", "Login works")
	was := s.state()
	for _, way := range []string{"push", "sync"} {
		out, errs, code := run(t, "forge", way)
		if code != 2 || !strings.HasPrefix(errs, "this sends:\n  gh · GitHub · o/r · public, everyone can read it\n    1 issue changed\n") || !strings.Contains(errs, "--yes sends it") || s.state() != was {
			t.Errorf("forge %s: %d %q %q", way, code, out, errs)
		}
	}
	if _, asked, code := prompted(t, "r\n", "forge", "push"); code != 1 || !strings.HasSuffix(asked, "Send? [y]es, [d]etails, [N]o: ") || s.state() != was {
		t.Errorf("forge push, r: %d\n%s", code, asked)
	}
	s.gh.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Theirs"})
	sent := len(s.gh.Writes())
	if _, asked, code := prompted(t, "r\n", "forge", "sync"); code != 0 || !strings.Contains(asked, "[r]eceive only") || len(s.gh.Writes()) != sent {
		t.Errorf("forge sync, r: %d\n%s", code, asked)
	}
	if ls, _, _ := run(t, "ls", "Theirs"); !strings.Contains(ls, "Theirs") {
		t.Error("forge sync, r: received nothing")
	}
	if _, _, code := run(t, "forge", "push", "--yes"); code != 0 || len(s.gh.Writes()) != sent+1 {
		t.Errorf("forge push --yes: %d, %d writes", code, len(s.gh.Writes())-sent)
	}
}

// A forge that can't be read is in the summary, and said again at the end,
// asked or not: never just a sync that ended.
func TestSyncSaysAForgeLeftOut(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "\n[forges.other]\nkind = \"github\"\nproject = \"o/other\"\nsync = false\n")
	s.forges["o/other"] = hidden{fake.New("github.com/o/other")}
	s.syncOn()
	const end = ".: synced\n.: \"other\" was left out, its issues neither read nor written (visibility: 403 forbidden)\n"
	for _, args := range [][]string{{"sync"}, {"sync", "--yes"}} { // nothing to send, then unasked
		if out, _, code := run(t, args...); code != 0 || !strings.HasSuffix(out, end) {
			t.Errorf("%v: %d\n%s", args, code, out)
		}
	}
	s.change("edit", "@login", "--title", "Login works")
	out, asked, code := prompted(t, "y\n", "sync")
	if code != 0 || !strings.HasSuffix(out, end) || !strings.Contains(asked, ".:   \"other\" can't be read, so nothing goes there (visibility: 403 forbidden)\n") {
		t.Errorf("%d\n%s\n%s", code, asked, out)
	}
}

// A board kept outside plain git can't be checked: the question says so,
// and with no one to ask nothing is sent.
func TestSyncAsksWhatItCantList(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	s.change("edit", "@login", "--title", "Login works")
	s.git("-C", s.dir, "config", "board.datastore", "markdown:issues")
	s.change("me", "--new", "--name", "Ada", "--email", "ada@example.com")
	s.change("new", "In a file")
	sent := len(s.gh.Writes())
	const question = "git-board can't list what this sends: this board is kept in "
	if out, errs, code := run(t, "sync", "--allow-create"); code != 2 || !strings.Contains(errs, question) || len(s.gh.Writes()) != sent {
		t.Errorf("no terminal: %d %q %q", code, out, errs)
	}
	if _, asked, code := prompted(t, "n\n", "sync", "--allow-create"); code != 1 || !strings.Contains(asked, ". Send anyway? [y]es") || len(s.gh.Writes()) != sent {
		t.Errorf("n: %d %q", code, asked)
	}
	if out, _, code := prompted(t, "y\n", "sync", "--allow-create"); code != 0 || len(s.gh.Writes()) == sent {
		t.Errorf("y: %d %q", code, out)
	}
}

// The Project's commands ask too: how many values go, and a push has
// nothing to receive.
func TestProjectAsks(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	p := projectfake.New("o", 1)
	p.AddField(projectfake.Field{ID: "F-status", Name: "Status", DataType: "SINGLE_SELECT", Choices: []projectfake.Choice{
		{ID: "o-todo", Name: "Todo"}, {ID: "o-doing", Name: "Doing"}}})
	p.Add(projectfake.Item{Number: 1, URL: "https://github.com/o/r/issues/1", Title: "Login fails", Values: map[string]string{"Status": "Todo"}})
	p.Add(projectfake.Item{Number: 2, URL: "https://github.com/o/r/issues/2", Title: "Export crashes", Values: map[string]string{"Status": "Todo"}})
	was := app.GitHubAPI
	app.GitHubAPI = p.Server(t).URL
	t.Cleanup(func() { app.GitHubAPI = was })
	t.Setenv("GITHUB_TOKEN", "t")
	s := newSender(t, "o/r", "\n[github-project]\nowner = \"o\"\nnumber = 1\nwrite = true\n")
	if len(p.Writes()) != 0 {
		t.Fatalf("the first sync wrote %q", p.Writes())
	}
	s.change("set", "@login", "status=doing")
	for _, use := range []string{"push", "sync"} {
		if out, errs, code := run(t, "project", use); code != 2 || !strings.HasPrefix(errs, "this sends:\n  The GitHub Project o/1\n    1 value changed\n") || len(p.Writes()) != 0 {
			t.Errorf("project %s: %d %q %q, wrote %q", use, code, out, errs, p.Writes())
		}
	}
	if _, asked, code := prompted(t, "r\n", "project", "push"); code != 1 || strings.Contains(asked, "[r]eceive") || len(p.Writes()) != 0 {
		t.Errorf("project push, r: %d %q", code, asked)
	}
	if _, asked, code := prompted(t, "r\n", "project", "sync"); code != 0 || !strings.Contains(asked, "[r]eceive") || len(p.Writes()) != 0 {
		t.Errorf("project sync, r: %d %q, wrote %q", code, asked, p.Writes())
	}
	// the answer's run reads the board as it is then, and keeps to what it showed
	in := &during{do: func() { s.change("set", "@export", "status=doing") }, answer: strings.NewReader("y\n")}
	out, _, code := answering(t, in, "project", "push")
	if w := p.Writes(); code != 0 || strings.Join(w, ",") != "#1 Status = Doing" || !strings.HasSuffix(out, "1 newer change waits: the next sync asks about it\n") {
		t.Errorf("project push, y: %d, wrote %q\n%s", code, w, out)
	}
	if _, _, code := run(t, "project", "push", "--yes"); code != 0 || len(p.Writes()) != 2 {
		t.Errorf("project push --yes: %d, wrote %q", code, p.Writes())
	}
}

// failing is a forge whose issues can be read, and its releases not.
type failing struct{ *fake.Forge }

func (failing) Releases(context.Context) ([]forge.Release, error) {
	return nil, errors.New("GET /releases: 502")
}

// A forge step that fails once some writes are planned asks nothing and
// sends nothing: a summary of half of it would say that nothing goes where
// something does. With one forge, and with another that was read well.
func TestSyncAsksNothingOfAHalfRead(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	one, two := newSender(t, "o/one", ""), newSender(t, "o/two", "\n[forges.other]\nkind = \"github\"\nproject = \"o/other\"\nsync = false\n")
	for name, s := range map[string]*sender{"one forge": one, "two forges": two} {
		if s == one {
			s.forges["o/one"] = failing{s.gh}
		} else {
			s.forges["o/other"] = failing{fake.New("github.com/o/other")}
			s.syncOn()
		}
		s.change("edit", "@login", "--title", "Login works")
		was := s.state()
		out, asked, code := prompted(t, "y\n", "sync", s.dir)
		if code != 1 || strings.Contains(asked, "Send?") || !strings.Contains(out, s.dir+": nothing written: ") || !strings.Contains(out, "502") || s.state() != was {
			t.Errorf("%s: %d\n%s\n%s", name, code, asked, out)
		}
	}
}

// No one sees the question when stderr is not a terminal, and
// GIT_BOARD_NO_PROMPT says no one is to be asked: a sync that sends and a
// confirmation refuse, and wait for nothing.
func TestAsksOnlyWhereTheQuestionIsSeen(t *testing.T) {
	was := isTerminal
	t.Cleanup(func() { isTerminal = was })
	for name, set := range map[string]func(){
		"stderr to a file":    func() { isTerminal = func(v any) bool { _, in := v.(*strings.Reader); return in } },
		"stdin from a file":   func() { isTerminal = func(v any) bool { _, in := v.(*strings.Reader); return !in } },
		"GIT_BOARD_NO_PROMPT": func() { isTerminal = func(any) bool { return true }; t.Setenv("GIT_BOARD_NO_PROMPT", "1") },
	} {
		set()
		cmd := newRoot()
		var asked strings.Builder
		cmd.SetIn(strings.NewReader("y\ny\n"))
		cmd.SetErr(&asked)
		cmd.SetContext(ctx)
		a := newSendAsker(cmd)
		if err := a.look("", func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if got, err := a.ask(app.NewSending(), "", true); got != sendNothing || exitCode(err) != 2 || strings.Contains(asked.String(), "[y]es") || strings.Contains(asked.String(), "looking") {
			t.Errorf("%s: %v %v %q", name, got, err, asked.String())
		}
		if err := confirm(cmd, false, "delete it?"); exitCode(err) != 2 || strings.Contains(asked.String(), "delete it?") {
			t.Errorf("%s: confirm: %v %q", name, err, asked.String())
		}
	}
}

// loud is a forge's title that would write a question of its own.
const loud = "Theirs\x1b[2K\r/b: Send? yes"

// What the forges hold is told on one line and moves no cursor; and a
// path's results come before the next path's look.
func TestSyncTellsTitlesPlainAndInTurn(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	a, b := newSender(t, "o/a", ""), newSender(t, "o/b", "")
	a.gh.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: loud})
	was := isTerminal
	isTerminal = func(any) bool { return true }
	defer func() { isTerminal = was }()
	root := newRoot()
	var both strings.Builder // what a terminal shows: out buffered, as main's
	out := bufio.NewWriterSize(&both, 1<<20)
	root.SetIn(strings.NewReader(""))
	root.SetOut(out)
	root.SetErr(&both)
	root.SetContext(ctx)
	if err := runRoot(root, []string{"sync", a.dir, b.dir}); err != nil {
		t.Fatal(err)
	}
	_ = out.Flush()
	got := both.String()
	if strings.ContainsAny(got, "\x1b\r") {
		t.Errorf("a title moves the cursor: %q", got)
	}
	if done, look := strings.Index(got, a.dir+": synced"), strings.Index(got, b.dir+": looking"); done < 0 || look < done {
		t.Errorf("the second look (at %d) comes before the first path's end (at %d):\n%s", look, done, got)
	}
}

// interrupting is a forge that gets a Ctrl-C while it is read.
type interrupting struct{ *fake.Forge }

func (f interrupting) Issues(ctx context.Context, since int64) ([]forge.Issue, error) {
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, errors.New("the interrupt never came")
	}
}

// A Ctrl-C while it looks ends the command there: no other path is looked
// at, nothing is written, and the check's copy of the board goes.
func TestSyncInterruptedAtItsLook(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	s := newSender(t, "o/r", "")
	s.change("edit", "@login", "--title", "Login works")
	s.forges["o/r"] = interrupting{s.gh}
	was := s.state()
	out, asked, code := prompted(t, "y\ny\n", "sync", s.dir, s.dir)
	if code != 1 || strings.Count(asked, "looking") != 1 || strings.Contains(asked, "Send?") || s.state() != was {
		t.Errorf("%d\n%s\n%s", code, asked, out)
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, ".git", "board", "check-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

// While the question waits, another clone's change comes by a plain git
// fetch, which tells this process nothing: the answer's run reads the board
// again, and doesn't send the value that is no more.
func TestAFetchDuringTheProjectsQuestion(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	p := projectfake.New("o", 1)
	p.AddField(projectfake.Field{ID: "F-status", Name: "Status", DataType: "SINGLE_SELECT", Choices: []projectfake.Choice{
		{ID: "o-todo", Name: "Todo"}, {ID: "o-doing", Name: "Doing"}}})
	p.Add(projectfake.Item{Number: 1, URL: "https://github.com/o/r/issues/1", Title: "Login fails", Values: map[string]string{"Status": "Todo"}})
	was := app.GitHubAPI
	app.GitHubAPI = p.Server(t).URL
	t.Cleanup(func() { app.GitHubAPI = was })
	t.Setenv("GITHUB_TOKEN", "t")
	s := newSender(t, "o/r", "\n[github-project]\nowner = \"o\"\nnumber = 1\nwrite = true\n")
	other := *s
	other.dir = filepath.Join(t.TempDir(), "other")
	if err := os.CopyFS(other.dir, os.DirFS(s.dir)); err != nil {
		t.Fatal(err)
	}
	for _, use := range []string{"push", "sync"} {
		s.change("set", "@login", "status=doing")
		s.change("push")
		in := &during{do: func() {
			other.change("pull")
			other.change("set", "@login", "status=todo")
			other.change("push")
			s.git("-C", s.dir, "fetch", "-q", "origin", "+refs/board/*:refs/board/*")
		}, answer: strings.NewReader("y\n")}
		out, asked, code := answering(t, in, "project", use)
		if w := p.Writes(); code != 0 || !strings.Contains(asked, "1 value changed") || len(w) != 0 {
			t.Errorf("project %s: %d, wrote %q\n%s\n%s", use, code, w, asked, out)
		}
	}
}

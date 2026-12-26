package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/tools/ghproject/projectfake"
)

// A finding, its answer and a look that are only in this clone hold a word
// found nowhere else, then the board goes out by every way it has: a whole
// sync with --yes to a forge, its Project and a git remote, git push
// --mirror, a clone, the exports, the other datastores, a start over with
// its backup. The word is in no git object, no forge, no file and no output
// but this clone's own folder and git board cycle. A plain comment's word,
// written beside them, is found in each place looked at, so that a place
// the test can't read fails it.
func TestNoFindingLeavesTheClone(t *testing.T) {
	// app.TestAFindingHereStaysHere is the quick one, in make ci
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	const secret, plain = "zqsecretqz", "zqplainqz"
	p := projectfake.New("o", 1)
	p.AddField(projectfake.Field{ID: "F-status", Name: "Status", DataType: "SINGLE_SELECT", Choices: []projectfake.Choice{
		{ID: "o-todo", Name: "Todo"}, {ID: "o-review", Name: "In-review"},
		{ID: "o-leak", Name: strings.ToUpper(secret[:1]) + secret[1:]}}}) // the Project could take the word
	p.Add(projectfake.Item{Number: 1, URL: "https://github.com/o/r/issues/1", Title: "Login fails", Values: map[string]string{"Status": "Todo"}})
	p.Add(projectfake.Item{Number: 2, URL: "https://github.com/o/r/issues/2", Title: "Export crashes", Values: map[string]string{"Status": "Todo"}})
	was := app.GitHubAPI
	app.GitHubAPI = p.Server(t).URL
	t.Cleanup(func() { app.GitHubAPI = was })
	t.Setenv("GITHUB_TOKEN", "t")
	t.Setenv("GIT_BOARD_AGENT", "")
	t.Setenv("GIT_BOARD_MODEL", "")
	s := newSender(t, "o/r", "\n[github-project]\nowner = \"o\"\nnumber = 1\nwrite = true\n\n[experimental]\nfeatures = [\"cycle\"]\n\n[cycle]\nsteps = [\"code\", \"review\", \"security\"]\n")
	id := s.ids["@login"]
	var said strings.Builder // all that the commands print, but cycle's
	ok := func(args ...string) string {
		t.Helper()
		out, errs, code := run(t, args...)
		if code != 0 {
			t.Fatalf("%v: %d\n%s%s", args, code, out, errs)
		}
		if args[0] != "cycle" {
			fmt.Fprintf(&said, "$ %v\n%s%s", args, out, errs)
		}
		return out
	}

	got := ok("cycle", id, "security-finding", "--severity", "high", "--path", secret+".go", "-b", secret+": the name goes to the shell.\n\n"+secret)
	kept := filepath.Join(s.dir, ".git", "board", "security")
	if !strings.Contains(got, "Kept only in this clone, because origin goes to a folder, so nobody can say who reads it, and the forge gh is public. If the clone is deleted, the finding is lost.\n  "+filepath.Join(kept, id+".json")+"\n") {
		t.Fatalf("not said to be kept:\n%s", got)
	}
	at := regexp.MustCompile(`finding   (\S+)`).FindStringSubmatch(got)[1]
	ok("cycle", id, "settle-finding", "--comment", at, "--state", "accepted", "-b", secret+" is a tool of ours")
	ok("cycle", id, "security-look", "-b", "Read "+secret)
	// a scan's, and what the next scan says of it
	s.git("switch", "-q", "-C", "main")
	commitIn(t, s.dir, map[string]string{"base.go": "package a\n"})
	s.git("switch", "-q", "-c", "feat/"+id[:7]+"-x")
	commitIn(t, s.dir, map[string]string{"a.go": "package a\n"})
	scan := filepath.Join(t.TempDir(), "scan.sarif")
	if err := os.WriteFile(scan, []byte(strings.ReplaceAll(`{"version": "2.1.0", "runs": [{"tool": {"driver": {"name": "WORD tool", "rules": [{"id": "WORD", "shortDescription": {"text": "About WORD"}}]}}, "results": [
		{"ruleId": "WORD", "level": "error", "message": {"text": "WORD is imported"}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": "a.go"}, "region": {"startLine": 1}}}]},
		{"ruleId": "WORD", "message": {"text": "WORD"}, "locations": [{"physicalLocation": {"artifactLocation": {"uri": "/WORD/WORD.go"}}}]}]}]}`, "WORD", secret)), 0o600); err != nil {
		t.Fatal(err)
	}
	got = ok("cycle", id, "import-findings", scan, "--all")
	if !strings.Contains(got, "2 new findings (1 high, 1 medium).") {
		t.Fatalf("the import:\n%s", got)
	}
	ok("cycle", id, "settle-finding", "--comment", regexp.MustCompile(`finding   (\S+) high, open a\.go`).FindStringSubmatch(got)[1], "--state", "fixed", "--agent", "coder")
	ok("cycle", id, "import-findings", scan, "--all")
	if out, errs, code := run(t, "cycle", id, "import-findings", scan, "--commit", "main"); code == 0 || strings.Contains(out+errs, secret) {
		t.Errorf("a refused import: %d\n%s%s", code, out, errs)
	}
	finding := func(when string) {
		t.Helper()
		out := ok("cycle", id)
		for _, has := range []string{secret + ": the name goes", "accepted by", secret + " is a tool", "Read " + secret, secret + " is imported", "An agent marked this fixed, and " + secret + " tool still reports it."} {
			if !strings.Contains(out, has) {
				t.Errorf("%s, the cycle has no %q:\n%s", when, has, out)
			}
		}
	}
	finding("recorded")
	ok("comment", id, "-b", plain+" is no secret")
	ok("set", id, "status=in-review", "--force")

	// look reads a place: the plain word shows that it can
	look := func(place, text string) {
		t.Helper()
		if !strings.Contains(text, plain) {
			t.Errorf("%s: the test can't see what is there", place)
		}
		if i := strings.Index(text, secret); i >= 0 {
			t.Errorf("%s has the finding: %q", place, text[max(0, i-200):min(len(text), i+200)])
		}
	}
	objects := func(dir string) string {
		t.Helper()
		return s.git("-C", dir, "for-each-ref") + s.git("-C", dir, "cat-file", "--batch-all-objects", "--unordered", "--batch")
	}
	files := func(root string) string {
		t.Helper()
		var b strings.Builder
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == kept {
				return cmpErr(err, fs.SkipDir)
			}
			b.WriteString(path + "\n")
			if d.Type().IsRegular() {
				data, err := os.ReadFile(path)
				b.Write(data)
				return err
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	tmp := t.TempDir()
	temp := filepath.Join(t.TempDir(), "temp") // the system's folder for them, from here on
	if err := os.Mkdir(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temp)
	in := func(name string) string { return filepath.Join(tmp, name) }

	ok("sync", "--yes", "--allow-create")
	ok("sync", "--check")
	look("the forge", fmt.Sprintf("%+v %+v", s.gh.Writes(), s.gh.All()))
	if w := fmt.Sprint(p.Writes()); strings.Contains(w, secret) || !strings.Contains(w, "#1 Status = In-review") {
		t.Errorf("the Project has the finding, or not the issue's status: %s", w)
	}
	look("origin", objects(s.origin))

	s.git("init", "-q", "--bare", in("mirror"))
	said.WriteString(s.git("-C", s.dir, "push", "--mirror", in("mirror")))
	look("a mirror", objects(in("mirror")))
	s.git("clone", "-q", "--mirror", s.dir, in("clone"))
	look("a mirror clone", objects(in("clone")))

	ok("export", "--md", in("md"))
	ok("export", "--html", in("html"))
	look("the Markdown export", files(in("md")))
	look("the site", files(in("html")))
	ok("datastore", "copy", "--to", "markdown:"+in("store"))
	look("the copied datastore", files(in("store")))

	look("show", ok("show", id)+ok("show", id, "--md"))
	look("show --json", ok("show", id, "--json"))
	look("log", ok("log", id, "--json")+ok("log", id)+ok("diff", id, "--since", "7d"))
	ok("ls")
	if out := ok("ls", secret, "--json", "id"); strings.Contains(out, id) {
		t.Errorf("a search finds the finding: %s", out)
	}
	if out := ok("ls", plain, "--json", "id"); !strings.Contains(out, id) {
		t.Errorf("a search finds no comment: %s", out)
	}
	if out := ok("state") + ok("state", "--json"); !strings.Contains(out, "3 security findings are only in this clone") {
		t.Errorf("the state does not count it:\n%s", out)
	}
	finding("sent")
	look("this clone's objects", objects(s.dir))
	look("this clone's other files", files(s.dir)) // the search index among them

	// started over from what was sent: the finding is here still
	ok("reset", "--hard", "origin")
	look("the backup", objects(s.dir))
	bundles, _ := filepath.Glob(filepath.Join(s.dir, ".git", "board-backup*"))
	if len(bundles) != 1 {
		t.Fatalf("starting over left %v", bundles)
	}
	s.git("init", "-q", "--bare", in("backup"))
	s.git("-C", in("backup"), "fetch", "-q", bundles[0], "refs/*:refs/*")
	look("the backup's bundle", objects(in("backup")))
	finding("started over")
	ok("reset", "--hard") // to an empty board, then origin made the same
	ok("push", "--prune")
	look("origin, started over", objects(s.origin))
	// what the commands left there, and a file of our own that shows it reads
	if err := os.WriteFile(filepath.Join(temp, "own"), []byte(plain), 0o600); err != nil {
		t.Fatal(err)
	}
	look("the temporary folder", files(temp))
	if text := said.String(); strings.Contains(strings.ReplaceAll(text, "$ [ls "+secret, ""), secret) {
		t.Errorf("a command printed the finding:\n%s", text)
	}
}

func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

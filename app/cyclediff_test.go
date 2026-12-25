package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// The Review's changes: a branch that adds, changes, deletes and renames
// files, a binary one and one past the diff's cap, against where it left
// its base. A commit on the base after it does not show.
func TestCycleChanges(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		gitT(t, dir, "add", path)
	}
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Diff", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	write("a.txt", "one\ntwo\nthree\n")
	write("b.txt", "gone\n")
	write("old.txt", strings.Repeat("kept line\n", 20))
	gitT(t, dir, "commit", "-q", "-m", "base files")
	gitT(t, dir, "push", "-q", "origin", "dev")
	branch := "feat/" + is.ID[:7] + "-diff"
	gitT(t, dir, "switch", "-q", "-c", branch)
	write("a.txt", "one\n2\nthree\n")
	gitT(t, dir, "rm", "-q", "b.txt")
	gitT(t, dir, "mv", "old.txt", "new.txt")
	write("c.txt", "new\n")
	write("bin.dat", "\x00\x01\x02")
	write("big.txt", strings.Repeat("x\n", 6000))
	gitT(t, dir, "commit", "-q", "-m", "the change")
	first := gitT(t, dir, "rev-parse", "HEAD")
	write("c.txt", "new\nmore\n")
	gitT(t, dir, "commit", "-q", "-m", "more")
	gitT(t, dir, "switch", "-q", "dev")
	write("late.txt", "on the base after\n")
	gitT(t, dir, "commit", "-q", "-m", "late")
	gitT(t, dir, "push", "-q", "origin", "dev")

	c, err := b.CycleChanges(ctx, is.ID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range c.Files {
		got[f.Path] = f.Status + " " + f.From
		if f.Path == "big.txt" && (!f.Large || f.Added != 6000) {
			t.Errorf("big.txt: %+v", f)
		}
		if f.Path == "bin.dat" && !f.Binary {
			t.Errorf("bin.dat: %+v", f)
		}
	}
	want := map[string]string{"a.txt": "changed ", "b.txt": "deleted ", "new.txt": "renamed old.txt", "c.txt": "added ", "bin.dat": "added ", "big.txt": "added "}
	if len(got) != len(want) {
		t.Errorf("files %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	d, err := b.CycleFileDiff(ctx, is.ID, "", "", "a.txt")
	if err != nil || len(d.Hunks) != 1 {
		t.Fatalf("a.txt: %+v %v", d, err)
	}
	var lines []string
	for _, l := range d.Hunks[0].Lines {
		lines = append(lines, strings.Join([]string{l.Op, strconv.Itoa(l.Old), strconv.Itoa(l.New), l.Text}, "|"))
	}
	if strings.Join(lines, ",") != " |1|1|one,-|2|0|two,+|0|2|2, |3|3|three" {
		t.Errorf("a.txt lines %q", lines)
	}
	if d, err := b.CycleFileDiff(ctx, is.ID, "", "", "big.txt"); err != nil || !d.Truncated || !strings.HasPrefix(d.Command, "git diff ") || !strings.HasSuffix(d.Command, " -- big.txt") {
		t.Errorf("big.txt: truncated %v, %q, %v", d.Truncated, d.Command, err)
	}
	if d, err := b.CycleFileDiff(ctx, is.ID, "", "", "bin.dat"); err != nil || len(d.Hunks) != 0 {
		t.Errorf("bin.dat: %+v %v", d, err)
	}
	for _, p := range []string{"late.txt", "../etc/passwd", ".git-board.toml", "*.txt"} {
		if _, err := b.CycleFileDiff(ctx, is.ID, "", "", p); err == nil || Classify(err) != NotFound {
			t.Errorf("%s: %v", p, err)
		}
	}
	// one commit's changes, with the same routes; the base's commit is refused
	one, err := b.CycleChanges(ctx, is.ID, first, "")
	if err != nil || one.Commit != first || len(one.Files) != 6 {
		t.Errorf("the first commit: %d files, %v", len(one.Files), err)
	}
	last, err := b.CycleChanges(ctx, is.ID, gitT(t, dir, "rev-parse", branch), "")
	if err != nil || len(last.Files) != 1 || last.Files[0].Path != "c.txt" {
		t.Errorf("the last commit: %+v %v", last.Files, err)
	}
	if _, err := b.CycleChanges(ctx, is.ID, gitT(t, dir, "rev-parse", "dev"), ""); err == nil {
		t.Error("a commit of the base shows as the branch's")
	}
}

// A branch with no change: an empty list, no error.
func TestCycleChangesNone(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "None", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-none")
	gitT(t, dir, "commit", "-q", "--allow-empty", "-m", "nothing")
	gitT(t, dir, "switch", "-q", "dev")
	c, err := b.CycleChanges(ctx, is.ID, "", "")
	if err != nil || c.Files == nil || len(c.Files) != 0 {
		t.Errorf("no change: %+v %v", c, err)
	}
}

// After the merge the base holds the branch: its commits and its changes
// still show, read from the base as it was before the merge.
func TestCycleChangesAfterMerge(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir, b, f := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Merged", Body: "## Done when\n- one\n", Assign: []string{"status=in-progress"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	branch := "feat/" + is.ID[:7] + "-merged"
	gitT(t, dir, "switch", "-q", "-c", branch)
	head := commitFile(t, dir, "work.txt", "the work\n")
	gitT(t, dir, "push", "-q", "origin", branch)
	gitT(t, dir, "switch", "-q", "dev")
	commitFile(t, dir, "late.txt", "on the base meanwhile\n")
	gitT(t, dir, "merge", "-q", "--no-ff", "-m", "merge", branch)
	merged := gitT(t, dir, "rev-parse", "HEAD")
	gitT(t, dir, "push", "-q", "origin", "dev")
	gitT(t, dir, "fetch", "-q", "origin")
	f.AddPR(branch, forge.PR{Number: 1, State: "MERGED", Head: head, MergeCommit: merged, Title: "Merged"})

	v, err := b.cycleRead(ctx, is.ID, "", true)
	if err != nil || len(v.Evidence.Commits) != 1 || v.Evidence.Commits[0].SHA != head {
		t.Fatalf("the commits after the merge: %+v, %v", v.Evidence.Commits, err)
	}
	c, err := b.CycleChanges(ctx, is.ID, "", "")
	if err != nil || len(c.Files) != 1 || c.Files[0].Path != "work.txt" {
		t.Fatalf("the changes after the merge: %+v, %v", c.Files, err)
	}
	if one, err := b.CycleChanges(ctx, is.ID, head, ""); err != nil || len(one.Files) != 1 {
		t.Fatalf("the commit's changes after the merge: %+v, %v", one.Files, err)
	}
}

// What changed since a review: the branch's files alone, not those a
// merge of the base brought; each reviewer's last review is a range, and
// any other commit is refused.
func TestCycleChangesSinceReview(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b, _ := cycleBoard(t)
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Since", Assign: []string{"status=in-review"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "switch", "-q", "-c", "feat/"+is.ID[:7]+"-since")
	commitFile(t, dir, "a.txt", "one\n")
	first := commitFile(t, dir, "b.txt", "one\n")
	review := func(agent, body string) CycleView {
		t.Helper()
		v, err := b.Act(ctx, CycleAct{Name: is.ID, Action: "review", State: "COMMENT", Body: body, Agent: agent})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	review("reviewer", "first look")
	review("", "mine")
	gitT(t, dir, "switch", "-q", "dev")
	commitFile(t, dir, "base.txt", "the base's\n")
	gitT(t, dir, "push", "-q", "origin", "dev")
	gitT(t, dir, "switch", "-q", "feat/"+is.ID[:7]+"-since")
	gitT(t, dir, "merge", "-q", "--no-edit", "dev")
	second := commitFile(t, dir, "b.txt", "one\ntwo\n")
	c, err := b.CycleChanges(ctx, is.ID, "", first)
	if err != nil || c.Since != first || c.To != second || len(c.Files) != 1 || c.Files[0].Path != "b.txt" || c.Files[0].Added != 1 {
		t.Fatalf("since the first review: %+v, %v", c, err)
	}
	if d, err := b.CycleFileDiff(ctx, is.ID, "", first, "b.txt"); err != nil || len(d.Hunks) != 1 || !strings.Contains(d.Command, first[:12]) {
		t.Errorf("b.txt since: %+v, %v", d, err)
	}
	if _, err := b.CycleChanges(ctx, is.ID, "", second); Code(err) != "invalid" {
		t.Errorf("since a commit nobody reviewed: %v", err)
	}
	rs := review("reviewer", "second look").Reviews
	if len(rs) != 2 || rs[0].Agent != nil || rs[0].After != 2 || rs[1].Agent == nil || rs[1].Body != "second look" || rs[1].After != 0 {
		t.Errorf("each reviewer's last review: %+v", rs)
	}
}

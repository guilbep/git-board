package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/kernel"
)

// The forge-mapping migration: the preview counts the issues linked on
// each declared forge; the run sets the assignees, the field's home
// there, and takes the old labels off the forge's issue.
func TestMigrateField(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	toml := "[fields.assignee]\n\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nhost = \"example.com\"\nsync = true\n\n[forges.lab]\nkind = \"gitlab\"\nproject = \"9\"\nhost = \"lab.example.com\"\n\n[forges.lab.fields.assignee]\nto = \"label\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := issuesync.CreatePerson(t.Context(), b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = kernel.ID(me.ID)
	is, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate(me.ID, "Here", "made here"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Issues.ChangeLabels(t.Context(), is.ID, []string{"assignee:ann"}, nil); err != nil {
		t.Fatal(err)
	}
	f := fake.New("example.com/o/r")
	if _, err := b.SyncForges(t.Context(), WaySync, ForgeRun{Forges: []NamedForge{{Name: "gh", Forge: f}}, AllowCreate: true}); err != nil {
		t.Fatal(err)
	}
	if len(f.All()) != 1 {
		t.Fatalf("%d forge issues, want the one posted", len(f.All()))
	}
	ref := forge.Ref{Number: f.All()[0].Number}
	// the label as the old home had it, on the forge
	if err := f.ChangeLabels(t.Context(), ref, []string{"assignee:ann"}, nil); err != nil {
		t.Fatal(err)
	}

	plans, err := b.MigrateField(t.Context(), MigrateReq{Field: "assignee", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].Forge != "gh" || plans[0].Target != forge.TargetAssignees || plans[0].Issues != 1 ||
		plans[1].Forge != "lab" || plans[1].Target != forge.TargetLabel || plans[1].Issues != 0 {
		t.Fatalf("preview %+v", plans)
	}
	if got, _ := f.Get(ref.Number); !slices.Contains(got.Labels, "assignee:ann") {
		t.Fatalf("the preview wrote: %+v", got)
	}

	var said []string
	open := func(_ context.Context, tb forge.Table) (forge.Forge, error) {
		if tb.Name != "gh" {
			t.Errorf("opened %s, a forge where the field is still a label", tb.Name)
		}
		return f, nil
	}
	plans, err = b.MigrateField(t.Context(), MigrateReq{Field: "assignee", Open: open, Say: func(l string) { said = append(said, l) }})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := f.Get(ref.Number)
	if slices.Contains(got.Labels, "assignee:ann") || len(got.Assignees) != 1 || got.Assignees[0].Login != "ann" {
		t.Errorf("forge issue after the run: labels %q, assignees %+v", got.Labels, got.Assignees)
	}
	if plans[0].Labels != 1 || len(said) != 1 || said[0] != "gh (o/r): 1 issues moved to assignees, 1 labels off the issues" {
		t.Errorf("plans %+v, said %q", plans, said)
	}
	if _, err := b.MigrateField(t.Context(), MigrateReq{Field: "nosuch", DryRun: true}); err == nil || Classify(err) != Usage {
		t.Errorf("a field nothing configures: %v", err)
	}
}

// Two GitLab tables on one host: an issue linked on one is migrated
// there alone, never on the other project's issue of the same number.
func TestMigrateTwoGitLabProjectsOneHost(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	toml := "[fields.assignee]\n\n[forges.a]\nkind = \"gitlab\"\nproject = \"11\"\nhost = \"lab.example.com\"\nsync = true\n\n[forges.b]\nkind = \"gitlab\"\nproject = \"22\"\nhost = \"lab.example.com\"\nsync = true\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := issuesync.CreatePerson(t.Context(), b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = kernel.ID(me.ID)
	is, err := issuesync.CreateIssue(t.Context(), b.Kernel, issuesync.NewCreate(me.ID, "Here", "made here"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Issues.ChangeLabels(t.Context(), is.ID, []string{"assignee:ann"}, nil); err != nil {
		t.Fatal(err)
	}
	fa, fb := fake.New("lab.example.com/11"), fake.New("lab.example.com/22")
	if _, err := b.SyncForges(t.Context(), WaySync, ForgeRun{Forges: []NamedForge{{Name: "a", Forge: fa}}, AllowCreate: true}); err != nil {
		t.Fatal(err)
	}
	if len(fa.All()) != 1 {
		t.Fatalf("%d issues on a, want the one posted", len(fa.All()))
	}
	n := fa.All()[0].Number
	// project 22's own issue of the same number, not linked here
	other := fb.Add(forge.Issue{Number: n, Title: "theirs", Labels: []string{"assignee:ann"}, Assignees: []forge.Account{{Login: "zoe"}}})

	plans, err := b.MigrateField(t.Context(), MigrateReq{Field: "assignee", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0].Forge != "a" || plans[0].Issues != 1 || plans[1].Forge != "b" || plans[1].Issues != 0 {
		t.Fatalf("preview %+v", plans)
	}
	open := func(_ context.Context, tb forge.Table) (forge.Forge, error) {
		if tb.Name == "a" {
			return fa, nil
		}
		return fb, nil
	}
	if _, err := b.MigrateField(t.Context(), MigrateReq{Field: "assignee", Open: open}); err != nil {
		t.Fatal(err)
	}
	if got, _ := fb.Get(other.Number); !slices.Contains(got.Labels, "assignee:ann") || len(got.Assignees) != 1 || got.Assignees[0].Login != "zoe" {
		t.Fatalf("project 22's #%s was written: labels %q, assignees %+v", n, got.Labels, got.Assignees)
	}
	if got, _ := fa.Get(n); slices.Contains(got.Labels, "assignee:ann") {
		t.Fatalf("project 11's #%s kept its label: %q", n, got.Labels)
	}
}

// A written sub-issues home: migrate opens no forge and takes no label off,
// as a label's removal there is the link's.
func TestMigrateLinks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	toml := "[fields.parent]\ntype = \"issue\"\n\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nhost = \"example.com\"\nsync = true\n\n[forges.gh.fields.parent]\nto = \"sub-issues\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	open := func(context.Context, forge.Table) (forge.Forge, error) {
		t.Error("migrate opened the forge")
		return nil, os.ErrInvalid
	}
	for _, dry := range []bool{true, false} {
		plans, err := b.MigrateField(t.Context(), MigrateReq{Field: "parent", DryRun: dry, Open: open})
		if err != nil {
			t.Fatal(err)
		}
		if len(plans) != 1 || plans[0].Note != "a sync run writes the links as the values change; nothing to migrate" {
			t.Fatalf("dry %v: %+v", dry, plans)
		}
	}
}

// The board's link resolver: a value names an issue by #N, its project
// number or its id. It goes to the forge only when that issue has a copy
// on the exact repository, and a number there reads back as the value the
// child stores. A parent posted in the same run is found (the order).
func TestLinkRefs(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	toml := "[fields.parent]\ntype = \"issue\"\n\n[forges.gh]\nkind = \"github\"\nproject = \"o/r\"\nhost = \"example.com\"\nsync = true\n\n[forges.gh.fields.parent]\nto = \"sub-issues\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := issuesync.CreatePerson(ctx, b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = kernel.ID(me.ID)
	mk := func(title string) string {
		is, err := issuesync.CreateIssue(ctx, b.Kernel, issuesync.NewCreate(me.ID, title, "body"))
		if err != nil {
			t.Fatal(err)
		}
		return is.ID
	}
	parent, child := mk("Parent"), mk("Child")
	short := parent[:8]
	if _, err := b.Issues.ChangeLabels(ctx, child, []string{"parent:" + short}, nil); err != nil {
		t.Fatal(err)
	}
	const key = "example.com/o/r"
	if n := b.LinkOut(ctx, key, short); n != "" {
		t.Fatalf("before any copy: %q", n)
	}
	f := fake.New(key)
	if _, err := b.SyncForges(ctx, WaySync, ForgeRun{Forges: []NamedForge{{Name: "gh", Forge: f}}, AllowCreate: true}); err != nil {
		t.Fatal(err)
	}
	number := func(id string) string {
		is, err := b.Issues.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return copyOn(is, key)
	}
	pn, cn := number(parent), number(child)
	if pn == "" || cn == "" {
		t.Fatalf("copies %q %q", pn, cn)
	}
	// the parent, posted in the same run, was found: the value went
	if got, _ := f.Get(cn); !slices.Contains(got.Labels, "parent:"+short) {
		t.Fatalf("child's forge labels %v, the parent's value held", got.Labels)
	}
	lone := mk("No copy")
	b.linkStale()
	for v, want := range map[string]string{short: pn, "#" + pn: pn, lone[:8]: "", "#999": "", key + "#" + pn: pn, "example.com/o/other#" + pn: ""} {
		if got := b.LinkOut(ctx, key, v); got != want {
			t.Errorf("LinkOut(%s) = %q, want %q", v, got, want)
		}
	}
	if got := b.LinkOut(ctx, "example.com/o/other", short); got != "" {
		t.Errorf("another repository: %q", got)
	}
	// a write then a read gives the child's own value
	if got := b.LinkIn(ctx, key, "parent", cn, pn); got != short {
		t.Errorf("LinkIn = %q, want the stored %q", got, short)
	}
	// set on GitHub, with no value here: the parent's short id
	if got := b.LinkIn(ctx, key, "parent", pn, cn); got != child[:8] {
		t.Errorf("LinkIn = %q, want %q", got, child[:8])
	}
	if held, ok := b.heldLink(ctx, key, "parent:"+lone[:8]); !ok || !held {
		t.Error("a value with no copy goes to GitHub")
	}
	if held, ok := b.heldLink(ctx, key, "parent:"+short); !ok || held {
		t.Error("a value with a copy is held")
	}
}

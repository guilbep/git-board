package forgejo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guilbep/git-board/forge"
)

// The adapter against a real Forgejo or Gitea, that is there to be thrown away:
//
//	FORGEJO_TEST_URL=http://127.0.0.1:3000 FORGEJO_TEST_TOKEN=... \
//	FORGEJO_TEST_OTHER=... go test ./forge/forgejo -run Live
//
// It makes a repository in the token's account, and deletes it. OTHER is the
// token of a second account, without rights. Read here, before the tests' own
// environment.
var liveURL, liveToken, liveOther = os.Getenv("FORGEJO_TEST_URL"), os.Getenv("FORGEJO_TEST_TOKEN"), os.Getenv("FORGEJO_TEST_OTHER")

func live(t *testing.T, path, token string) *Forge {
	p, err := newProject(liveURL, path)
	if err != nil {
		t.Fatal(err)
	}
	p.pace = 0
	p.cred = func(context.Context, forge.Account) (string, error) { return liveOther, nil }
	return &Forge{p: p, token: token}
}

func TestLive(t *testing.T) {
	t.Parallel()
	if liveURL == "" {
		t.Skip("no FORGEJO_TEST_URL")
	}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is := func(what string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	f := live(t, "x/x", liveToken)
	me, err := f.Me(ctx)
	must(err)
	name := fmt.Sprintf("live-%d", time.Now().UnixNano())
	must(f.call(ctx, http.MethodPost, f.p.root+"/user/repos", nil, map[string]any{"name": name, "private": true, "auto_init": true, "default_branch": "main"}, nil))
	f = live(t, me.Login+"/"+name, liveToken)
	defer func() { must(f.call(context.WithoutCancel(ctx), http.MethodDelete, f.p.api, nil, nil, nil)) }()

	v, err := f.Visibility(ctx)
	must(err)
	is("visibility", v, forge.Private)
	full, err := f.FullName(ctx)
	must(err)
	is("name", full, me.Login+"/"+name)

	// an issue, and what its listing and its timeline say
	made, err := f.CreateIssue(ctx, "One", "a\nb")
	must(err)
	is("a new issue is whole", made.Partial, false)
	ref := made.Ref()
	c, err := f.CreateComment(ctx, ref, "hello")
	must(err)
	time.Sleep(1100 * time.Millisecond) // the forge's times are in seconds
	must(f.SetTitle(ctx, ref, "Two"))
	time.Sleep(1100 * time.Millisecond)
	must(f.SetBody(ctx, ref, "c"))
	must(f.SetStatus(ctx, ref, "closed"))
	must(f.EditComment(ctx, ref, c.ID, "hello again"))
	got, err := f.Issue(ctx, ref)
	must(err)
	is("title, text, status", got.Title+got.Body+got.Status, "Twocclosed")
	is("comments", len(got.Comments), 1)
	is("the comment", got.Comments[0].Body, "hello again")
	if got.Comments[0].Edited <= got.Comments[0].Time {
		t.Error("the comment's edit is not told")
	}
	if ch := got.Changed; ch["title"] <= got.Created || ch["status"] <= ch["title"] {
		t.Errorf("changed: %v", ch)
	}
	if _, err := f.Issue(ctx, forge.Ref{ID: "999999", Number: ref.Number}); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("an issue of another id: %v", err)
	}
	if err := f.EditComment(ctx, ref, "99999999", "x"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("a comment that is not there: %v", err)
	}

	// more than a page, and what changed since
	for i := range perPage + 1 {
		_, err := f.CreateIssue(ctx, fmt.Sprint("more ", i), "")
		must(err)
	}
	all, err := f.Issues(ctx, 0)
	must(err)
	is("all issues", len(all), perPage+2)
	// only a comment's edit: the issue says nothing of it
	must(f.EditComment(ctx, ref, c.ID, "hello a third time"))
	since, err := f.Issues(ctx, time.Now().Unix()+margin-1)
	must(err)
	if !slices.ContainsFunc(since, func(x forge.Issue) bool { return x.ID == ref.ID }) {
		t.Errorf("an issue whose comment was edited is not listed: %d are", len(since))
	}

	// labels
	must(f.SetLabel(ctx, forge.Label{Name: "Known", Color: "00aabb", Description: "d"}, false))
	if err := f.SetLabel(ctx, forge.Label{Name: "known", Color: "00aabb"}, false); !errors.Is(err, forge.ErrRefused) {
		t.Errorf("a label twice: %v", err)
	}
	must(f.SetLabel(ctx, forge.Label{Name: "Known", Color: "112233", Description: "e"}, true))
	must(f.ChangeLabels(ctx, ref, []string{"known", "status:todo"}, nil))
	must(f.ChangeLabels(ctx, ref, []string{"prio:p1"}, []string{"status:todo", "never there"}))
	got, err = f.Issue(ctx, ref)
	must(err)
	slices.Sort(got.Labels)
	is("labels", got.Labels, []string{"Known", "prio:p1"})
	ls, err := f.Labels(ctx)
	must(err)
	i := slices.IndexFunc(ls, func(l forge.Label) bool { return l.Name == "Known" })
	is("the label", ls[i], forge.Label{Name: "Known", Color: "112233", Description: "e"})

	// assignees: one who can't be is left out
	other := live(t, me.Login+"/"+name, liveOther)
	stranger, err := other.Me(ctx)
	must(err)
	kept, err := f.SetAssignees(ctx, ref, []forge.Account{me, stranger, {ID: "99999", Login: "nobody"}})
	must(err)
	is("assignees", len(kept), 1)
	kept, err = f.SetAssignees(ctx, ref, nil)
	must(err)
	is("no assignee", len(kept), 0)
	who, err := f.User(ctx, stranger.Login)
	must(err)
	is("who a login is", who.ID, stranger.ID)
	if _, err := f.User(ctx, "nobody-at-all"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("a login that is nobody's: %v", err)
	}

	// a stranger sees nothing; one who reads writes an issue and sets nothing
	if _, err := other.Visibility(ctx); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("a stranger sees the repository: %v", err)
	}
	must(f.call(ctx, http.MethodPut, f.p.api+"/collaborators/"+stranger.Login, nil, map[string]string{"permission": "read"}, nil))
	theirs, err := other.CreateIssue(ctx, "Theirs", "")
	must(err)
	if err := other.ChangeLabels(ctx, theirs.Ref(), []string{"status:new"}, nil); !errors.Is(err, forge.ErrRefused) {
		t.Errorf("a reader sets a label: %v", err)
	}
	if err := other.SetTitle(ctx, ref, "x"); !errors.Is(err, forge.ErrRefused) {
		t.Errorf("a reader writes a title: %v", err)
	}
	as, err := f.As(ctx, stranger)
	must(err)
	is("as another", as.(*Forge).token == liveOther, true)
	if _, err := f.As(ctx, forge.Account{ID: "12345", Login: "someone"}); !errors.Is(err, forge.ErrNoToken) {
		t.Errorf("another account's token is taken: %v", err)
	}
	bad := live(t, f.p.path, "bad")
	if _, err := bad.Me(ctx); !errors.Is(err, errUnauthorized) {
		t.Errorf("a bad token: %v", err)
	}

	// a pull request
	file := func(branch, path string) {
		must(f.call(ctx, http.MethodPost, f.p.api+"/contents/"+path, nil, map[string]any{"new_branch": branch, "branch": "main", "content": "eA==", "message": "x"}, nil))
	}
	file("topic", "x.txt")
	if pr, err := f.FindPR(ctx, "topic"); pr != nil || err != nil {
		t.Errorf("no pull request yet: %v, %v", pr, err)
	}
	pr, err := f.OpenPR(ctx, "topic", "main", "WIP: T", "B")
	must(err)
	is("draft", pr.Draft, true)
	is("its waits", pr.Waits, "[ready for review (a draft)]")
	must(f.EditPR(ctx, pr.Number, "T", "C"))
	must(f.call(ctx, http.MethodPost, f.p.api+"/statuses/"+pr.Head, nil, map[string]string{"state": "success", "context": "ci / test", "target_url": "/x/actions/runs/1"}, nil))
	for range 20 { // the forge tries the merge first
		if pr, err = f.FindPR(ctx, "topic"); err != nil || pr.CanMerge {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	must(err)
	is("can merge", pr.CanMerge, true)
	is("checks", pr.Checks, []forge.Check{{Name: "ci / test", State: "success", URL: liveURL + "/x/actions/runs/1"}})
	must(f.call(ctx, http.MethodPost, f.p.api+"/branch_protections", nil, map[string]any{"rule_name": "main", "enable_status_check": true, "status_check_contexts": []string{"ci / *", "lint"}, "required_approvals": 1}, nil))
	pr, err = f.FindPR(ctx, "topic")
	must(err)
	is("what it waits for", pr.Waits, "[lint an approval]")
	is("can't merge", pr.CanMerge, false)
	must(f.call(ctx, http.MethodDelete, f.p.api+"/branch_protections/main", nil, nil, nil))
	if _, err := f.Issue(ctx, forge.Ref{ID: "1", Number: fmt.Sprint(pr.Number)}); err == nil {
		t.Error("a pull request reads as an issue")
	}
	if err := f.MergePR(ctx, pr.Number, "0000000000000000000000000000000000000000"); !errors.Is(err, forge.ErrRefused) {
		t.Errorf("a merge of another head: %v", err)
	}
	must(f.MergePR(ctx, pr.Number, pr.Head))
	must(f.call(ctx, http.MethodDelete, f.p.api+"/branches/topic", nil, nil, nil))
	pr, err = f.FindPR(ctx, "topic")
	must(err)
	is("merged", pr.State, "MERGED")
	is("its commit", len(pr.MergeCommit), 40)

	// a release, its file
	must(f.call(ctx, http.MethodPost, f.p.api+"/tags", nil, map[string]string{"tag_name": "v1.0.0"}, nil))
	rel, err := f.CreateRelease(ctx, forge.Release{Tag: "v1.0.0", Name: "One", Body: "n", Prerelease: true})
	must(err)
	must(f.EditRelease(ctx, rel.ID, forge.Release{Name: "Uno", Body: "m"}))
	must(f.Attach(ctx, rel.ID, "a b.txt", []byte("data")))
	rels, err := f.Releases(ctx)
	must(err)
	is("releases", len(rels), 1)
	is("the release", rels[0].Name+rels[0].Body+fmt.Sprint(rels[0].Prerelease, rels[0].Assets), "Unomfalse [a b.txt]")
	data, err := f.Download(ctx, rels[0].Files[0])
	must(err)
	is("the file", string(data), "data")
	if _, err := f.Download(ctx, forge.ReleaseFile{Name: "x", API: "https://example.com/x"}); err == nil {
		t.Error("the token goes to another host")
	}

	// the account's repositories, their issues
	o := &Owner{f: live(t, me.Login, liveToken), name: me.Login}
	repos, err := o.Repositories(ctx)
	must(err)
	i = slices.IndexFunc(repos, func(r forge.Repository) bool { return r.Path == full })
	if i < 0 {
		t.Fatalf("%s is not among %v", full, repos)
	}
	is("its branch", repos[i].Branch, "main")
	readme, err := o.File(ctx, repos[i], "README.md")
	must(err)
	is("a file", len(readme) > 0, true)
	if _, err := o.File(ctx, repos[i], "none"); !errors.Is(err, forge.ErrNotFound) {
		t.Errorf("no such file: %v", err)
	}
	seen := map[string]bool{}
	for cur, more, n := (forge.Cursor{}), true, 0; more && n < 20; n++ {
		var page []forge.Listed
		page, cur, more, err = o.Issues(ctx, repos[i], cur)
		must(err)
		for _, x := range page {
			seen[x.Number] = true
		}
	}
	is("the issues, page by page", len(seen), perPage+3)
	ids, _, _, err := o.Changed(ctx, forge.Cursor{Since: made.Created})
	must(err)
	is("what changed", slices.Contains(ids, repos[i].ID), true)
	cs, err := o.Comments(ctx, repos[i], ref.Number)
	must(err)
	is("comments", len(cs), 1)

	// news
	_, err = other.CreateComment(ctx, ref, "@"+me.Login+" look")
	must(err)
	var news forge.Notices
	for range 20 {
		if news, err = o.Notices(ctx, ""); err != nil || slices.ContainsFunc(news.Items, func(n forge.Notice) bool { return n.Path == full && fmt.Sprint(n.Number) == ref.Number }) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	must(err)
	is("news", slices.ContainsFunc(news.Items, func(n forge.Notice) bool { return n.Path == full && !n.Pull && n.Title == "Two" }), true)

	// a name that changed is told, and not followed
	must(f.call(ctx, http.MethodPatch, f.p.api, nil, map[string]string{"name": name + "-b"}, nil))
	if _, err := f.Visibility(ctx); !errors.Is(err, forge.ErrMoved) {
		t.Errorf("a repository that has another name: %v", err)
	}
	f = live(t, me.Login+"/"+name+"-b", liveToken)
}

package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
	"github.com/guilbep/git-board/forge/github"
)

// unreadable is a forge whose visibility can't be read.
type unreadable struct{ *fake.Forge }

func (unreadable) Visibility(context.Context) (forge.Visibility, error) {
	return "", errors.New("403 forbidden")
}

// pushBoard is a board in a throwaway repository with a remote "pub",
// written as url and pushed to a bare repository through insteadOf (no url:
// the bare repository's path itself). A src pulls one issue from the
// forge of that key first, so the board holds a sync entity and an
// operation whose origin is src; none leaves the board with no sync entity.
func pushBoard(t *testing.T, url, src string) *Board {
	t.Helper()
	dir, bare := t.TempDir(), filepath.Join(t.TempDir(), "pub.git")
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", "--bare", bare)
	git("-C", dir, "init", "-q")
	if url == "" {
		git("-C", dir, "remote", "add", "pub", bare)
	} else {
		git("-C", dir, "remote", "add", "pub", url)
		git("-C", dir, "config", "url."+bare+".insteadOf", url)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	if src != "" {
		src := fake.New(src)
		src.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Private", Body: "from a private project"})
		run := ForgeRun{Forges: []NamedForge{{Name: "secret", Forge: src}}}
		// the forge step alone takes nothing in: the board wasn't pulled
		if _, err := b.SyncForges(t.Context(), WayPull, run); err != nil {
			t.Fatal(err)
		}
		if rs, err := b.Book().Records(t.Context()); err != nil || len(rs) != 0 {
			t.Fatalf("records = %+v, %v; want none from the forge step alone", rs, err)
		}
		if _, err := b.SyncForges(context.WithValue(t.Context(), boardPulled{}, true), WayPull, run); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// A push of the board to a git remote, guarded as a forge is (sync.md,
// Nothing private published). Serial: it swaps OpenForge.
func TestPushGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	const ghURL, secret = "https://github.com/acme/pub.git", "gitlab.example.com/team/secret"
	calls := 0
	open := func(vis forge.Visibility, fail bool) {
		OpenForge = func(_ context.Context, f forge.Table) (forge.Forge, error) {
			calls++
			x := fake.New(f.Host + "/" + f.Project)
			x.SetVisibility(vis)
			if fail {
				return unreadable{x}, nil
			}
			return x, nil
		}
	}
	orig := OpenForge
	t.Cleanup(func() { OpenForge = orig })
	refused := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "publish-private") {
			t.Fatalf("err = %v, want a refusal naming publish-private", err)
		}
	}

	t.Run("public remote, private origin: refused", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, secret)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
		if !strings.Contains(err.Error(), "gitlab.example.com/team/secret") {
			t.Fatalf("err = %v, want the private forge named", err)
		}
	})
	t.Run("public remote, its own issues: pushed", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, "github.com/acme/pub")
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	// the remote's own issues go back to the project they came from, with
	// the same audience
	t.Run("internal remote, its own issues: pushed", func(t *testing.T) {
		open(forge.Internal, false)
		b := pushBoard(t, ghURL, "github.com/acme/pub")
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("internal remote, its own issues and a private project's: refused", func(t *testing.T) {
		open(forge.Internal, false)
		b := pushBoard(t, ghURL, "github.com/acme/pub")
		other := fake.New(secret)
		other.Add(forge.Issue{Author: forge.Account{ID: "8", Login: "bob"}, Title: "Other", Body: "from another private project"})
		if _, err := b.SyncForges(t.Context(), WayPull, ForgeRun{Forges: []NamedForge{{Name: "other", Forge: other}}}); err != nil {
			t.Fatal(err)
		}
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
		if !strings.Contains(err.Error(), secret) {
			t.Fatalf("err = %v, want the other project named", err)
		}
	})
	t.Run("internal remote, another internal project's issues: refused", func(t *testing.T) {
		open(forge.Internal, false)
		b := pushBoard(t, ghURL, "github.com/acme/other")
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
	})
	// a release taken in from a private project carries its text: a
	// board that holds only that is still guarded
	t.Run("public remote, a private project's release text: refused", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, "")
		me, err := b.People.New(t.Context(), "me", "")
		if err != nil {
			t.Fatal(err)
		}
		b.Issues.Me = me.ID
		for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "first"}, {"tag", "v1.0.0"}} {
			if out, err := exec.Command("git", append([]string{"-C", b.Dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		src := fake.New(secret)
		if _, err := src.CreateRelease(t.Context(), forge.Release{Tag: "v1.0.0", Name: "v1.0.0", Body: "from a private project"}); err != nil {
			t.Fatal(err)
		}
		run := ForgeRun{Forges: []NamedForge{{Name: "secret", Forge: src}}}
		// the forge step alone takes nothing in: the board wasn't pulled
		if _, err := b.SyncForges(t.Context(), WayPull, run); err != nil {
			t.Fatal(err)
		}
		if rs, err := b.Book().Records(t.Context()); err != nil || len(rs) != 0 {
			t.Fatalf("records = %+v, %v; want none from the forge step alone", rs, err)
		}
		if _, err := b.SyncForges(context.WithValue(t.Context(), boardPulled{}, true), WayPull, run); err != nil {
			t.Fatal(err)
		}
		if rs, err := b.Book().Records(t.Context()); err != nil || len(rs) != 1 || rs[0].Notes != "from a private project" {
			t.Fatalf("records = %+v, %v; want the release taken in", rs, err)
		}
		_, err = b.Push(t.Context(), "pub")
		refused(t, err)
		refused(t, b.Book().Push(t.Context(), "pub")) // GB-62: the releases' own push too
	})
	t.Run("local push URL, forge fetch URL: pushed, no forge call", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, "", secret)
		if out, err := exec.Command("git", "-C", b.Dir, "remote", "set-url", "pub", ghURL).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if out, err := exec.Command("git", "-C", b.Dir, "remote", "set-url", "--push", "pub", b.Dir+"/../pub.git").CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		_, _ = b.Push(t.Context(), "pub")
		if calls != 0 {
			t.Fatalf("%d forge calls", calls)
		}
	})
	t.Run("internal remote, private origin: refused", func(t *testing.T) {
		open(forge.Internal, false)
		b := pushBoard(t, ghURL, secret)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
	})
	t.Run("publish-private: pushed", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, secret)
		b.Config.Forges.PublishPrivate = true
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("private remote: pushed", func(t *testing.T) {
		open(forge.Private, false)
		b := pushBoard(t, ghURL, secret)
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("local path: pushed, no forge call", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, "", secret)
		if _, err := b.Push(t.Context(), "pub"); err != nil || calls != 0 {
			t.Fatalf("err %v, %d forge calls", err, calls)
		}
	})
	t.Run("unknown host: pushed, with a warning", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, "https://git.example.com/acme/pub.git", secret)
		note, err := b.Push(t.Context(), "pub")
		if err != nil || calls != 0 || !strings.Contains(note, "git.example.com") {
			t.Fatalf("note %q, err %v, %d forge calls", note, err, calls)
		}
	})
	t.Run("a URL that does not parse beside a private one: a warning", func(t *testing.T) {
		open(forge.Private, false)
		b := pushBoard(t, ghURL, secret)
		if out, err := exec.Command("git", "-C", b.Dir, "config", "--add", "remote.pub.url", "https://git.example.com/a%zz.git").CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if warn, err := b.publishGuard(t.Context(), "pub", true); err != nil || !strings.Contains(warn, "names no forge") {
			t.Fatalf("warn %q, err %v", warn, err)
		}
	})
	t.Run("unreadable visibility: refused", func(t *testing.T) {
		open(forge.Public, true)
		b := pushBoard(t, ghURL, secret)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
		if !strings.Contains(err.Error(), "403") {
			t.Fatalf("err = %v, want the reason", err)
		}
	})
	// a refused or missing token: the Tokens table helps, the box doesn't
	tokenRefused := func(t *testing.T, err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), "publish-private") || !strings.Contains(err.Error(), "Settings › Sync › Tokens") {
			t.Fatalf("err = %v, want the token named, not publish-private", err)
		}
	}
	t.Run("no token: refused, the Tokens table named", func(t *testing.T) {
		OpenForge = func(context.Context, forge.Table) (forge.Forge, error) { return nil, forge.ErrNoToken }
		b := pushBoard(t, ghURL, secret)
		_, err := b.Push(t.Context(), "pub")
		tokenRefused(t, err)
	})
	t.Run("401 on the visibility: refused, the Tokens table named", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)
		OpenForge = func(ctx context.Context, f forge.Table) (forge.Forge, error) {
			return github.New(ctx, github.Options{Project: f.Project, API: srv.URL,
				Token: func(context.Context, forge.Account) (string, error) { return "stale", nil }})
		}
		b := pushBoard(t, ghURL, secret)
		_, err := b.Push(t.Context(), "pub")
		tokenRefused(t, err)
	})
	t.Run("no sync entity: pushed, no forge call", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, ghURL, "")
		if _, err := b.Push(t.Context(), "pub"); err != nil || calls != 0 {
			t.Fatalf("err %v, %d forge calls", err, calls)
		}
	})
	// GB-62: the releases' push sends records only, and checks them only
	t.Run("releases' push, a private project's issues only: pushed", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, secret)
		if err := b.Book().Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("push --prune: refused", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, secret)
		_, err := b.PushPrune(t.Context(), "pub")
		refused(t, err)
		if errors.Is(err, ErrNoStartOver) {
			t.Fatalf("err = %v, want the guard's refusal", err)
		}
	})
}

// A whole sync's forge step runs past the pull: there, and only there, a
// pull takes in the forges' releases (boardPulled).
func TestWholeSyncForgeStepIsPulled(t *testing.T) {
	t.Parallel()
	b := pushBoard(t, "https://example.com/o/r.git", "")
	pulled := false
	if err := b.SyncWhole(t.Context(), Whole{Remote: "none", NoProject: true, Step: func(string, string, string) {},
		Forges: func(ctx context.Context) error { pulled = ctx.Value(boardPulled{}) != nil; return nil }}); err != nil {
		t.Fatal(err)
	}
	if !pulled {
		t.Error("the forge step's context isn't marked pulled")
	}
}

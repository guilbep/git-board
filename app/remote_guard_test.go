package app

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/forge/fake"
)

// unreadable is a forge whose visibility can't be read.
type unreadable struct{ *fake.Forge }

func (unreadable) Visibility(context.Context) (forge.Visibility, error) {
	return "", errors.New("403 forbidden")
}

// pushBoard is a board in a throwaway repository with a remote "pub",
// written as url and pushed to a bare repository through insteadOf (no url:
// the bare repository's path itself). synced pulls one issue from a
// private forge first, so the board holds a sync entity and an operation
// whose origin is that forge's.
func pushBoard(t *testing.T, url string, synced bool) *Board {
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
	if synced {
		src := fake.New("gitlab.example.com/team/secret")
		src.Add(forge.Issue{Author: forge.Account{ID: "7", Login: "ann"}, Title: "Private", Body: "from a private project"})
		if _, err := b.SyncForges(t.Context(), WayPull, ForgeRun{Forges: []NamedForge{{Name: "secret", Forge: src}}}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// A push of the board to a git remote, guarded as a forge is (sync.md,
// Nothing private published). Serial: it swaps OpenForge.
func TestPushGuard(t *testing.T) {
	const ghURL = "https://github.com/acme/pub.git"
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
		b := pushBoard(t, ghURL, true)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
		if !strings.Contains(err.Error(), "gitlab.example.com/team/secret") {
			t.Fatalf("err = %v, want the private forge named", err)
		}
	})
	t.Run("internal remote, private origin: refused", func(t *testing.T) {
		open(forge.Internal, false)
		b := pushBoard(t, ghURL, true)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
	})
	t.Run("publish-private: pushed", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, true)
		b.Config.Forges.PublishPrivate = true
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("private remote: pushed", func(t *testing.T) {
		open(forge.Private, false)
		b := pushBoard(t, ghURL, true)
		if _, err := b.Push(t.Context(), "pub"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("local path: pushed, no forge call", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, "", true)
		if _, err := b.Push(t.Context(), "pub"); err != nil || calls != 0 {
			t.Fatalf("err %v, %d forge calls", err, calls)
		}
	})
	t.Run("unknown host: pushed, with a warning", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, "https://git.example.com/acme/pub.git", true)
		note, err := b.Push(t.Context(), "pub")
		if err != nil || calls != 0 || !strings.Contains(note, "git.example.com") {
			t.Fatalf("note %q, err %v, %d forge calls", note, err, calls)
		}
	})
	t.Run("unreadable visibility: refused", func(t *testing.T) {
		open(forge.Public, true)
		b := pushBoard(t, ghURL, true)
		_, err := b.Push(t.Context(), "pub")
		refused(t, err)
		if !strings.Contains(err.Error(), "403") {
			t.Fatalf("err = %v, want the reason", err)
		}
	})
	t.Run("no sync entity: pushed, no forge call", func(t *testing.T) {
		open(forge.Public, false)
		calls = 0
		b := pushBoard(t, ghURL, false)
		if _, err := b.Push(t.Context(), "pub"); err != nil || calls != 0 {
			t.Fatalf("err %v, %d forge calls", err, calls)
		}
	})
	t.Run("push --prune: refused", func(t *testing.T) {
		open(forge.Public, false)
		b := pushBoard(t, ghURL, true)
		_, err := b.PushPrune(t.Context(), "pub")
		refused(t, err)
		if errors.Is(err, ErrNoStartOver) {
			t.Fatalf("err = %v, want the guard's refusal", err)
		}
	})
}

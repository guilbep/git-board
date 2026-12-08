package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/proof"
)

// A release's lines, as its page reads them: a signature names its signer
// when the base's signers file lets that key sign releases, and never
// otherwise: a key that signs check results alone, a line changed since,
// a signer unknown. Its tag names its signer the same way, in git's
// namespace, and the base's checks say what they proved at its commit.
func TestVouched(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	ctx := t.Context()
	dir := t.TempDir()
	key := func(name string) (string, string) {
		f := filepath.Join(t.TempDir(), "key")
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", f).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		pub, _ := os.ReadFile(f + ".pub")
		return f, string(pub)
	}
	alice, alicePub := key("alice")
	ci, ciPub := key("ci")
	mallory, _ := key("mallory")
	gitT(t, dir, "init", "-q", "-b", "main")
	signers := `alice namespaces="git,git-board-ci,git-board-release" ` + alicePub + `ci namespaces="git-board-ci" ` + ciPub
	if err := os.WriteFile(filepath.Join(dir, ".allowed_signers"), []byte(signers), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git-board.toml"), []byte("[cycle.checks.ok]\nrun = [\"true\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "signers")
	b, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })

	commit := gitT(t, dir, "rev-parse", "HEAD")
	line := releases.Published{Type: "archive", Name: "app.tar.gz", Digest: "sha256:ab", Place: "forge", Built: true}
	sign := func(keyFile string, p releases.Published) releases.Signature {
		t.Helper()
		payload, err := p.Payload(commit, true)
		if err != nil {
			t.Fatal(err)
		}
		sig, err := proof.SignAs(ctx, proof.ReleaseNamespace, keyFile, payload)
		if err != nil {
			t.Fatal(err)
		}
		return releases.Signature{Sig: sig, Built: true}
	}
	other := line
	other.Digest = "sha256:cd"
	line.Sigs = []releases.Signature{sign(alice, line), sign(ci, line), sign(mallory, line), sign(alice, other)}
	rec := releases.Record{Commit: commit, Published: []releases.Published{line, {Type: "archive", Name: "old.tar.gz", Place: "forge"}}}
	got := b.ReleaseProof(ctx, "v0.0.0", commit, &rec).Published
	var who []string
	for _, s := range got[0].Sigs {
		who = append(who, s.Signer)
	}
	if want := []string{"alice", "", "", ""}; len(got) != 2 || len(who) != 4 || who[0] != want[0] || who[1] != "" || who[2] != "" || who[3] != "" {
		t.Errorf("signers %q, want %q", who, want)
	}
	if rec.Published[0].Sigs[0].Signer != "" {
		t.Error("ReleaseProof wrote on the record it was given")
	}

	// the base's checks at the commit: not run, then passed, signed by ci
	ok := proof.Suite{Run: []string{"true"}}
	if p := b.ReleaseProof(ctx, "v0.0.0", commit, nil); len(p.Checks) != 1 || p.Checks[0].Name != "ok" || p.Checks[0].Verdict != "" {
		t.Errorf("a check not run: %+v", p.Checks)
	}
	if _, err := proof.Run(ctx, dir, commit, "ok", ok, ci, "ci-a-0001"); err != nil {
		t.Fatal(err)
	}
	if p := b.ReleaseProof(ctx, "v0.0.0", commit, nil); len(p.Checks) != 1 || !p.Checks[0].Proven || p.Checks[0].Signer != "ci" {
		t.Errorf("a check passed: %+v", p.Checks)
	}

	// the tag: signed by a person the file lets sign for git, or no one
	for tag, keyFile := range map[string]string{"v1.0.0": alice, "v1.0.1": ci, "v1.0.2": mallory} {
		gitT(t, dir, "-c", "gpg.format=ssh", "-c", "user.signingkey="+keyFile, "tag", "-s", tag, "-m", tag)
	}
	gitT(t, dir, "tag", "-a", "v1.0.3", "-m", "not signed")
	gitT(t, dir, "tag", "v1.0.4")
	for tag, want := range map[string]string{"v1.0.0": "alice", "v1.0.1": "", "v1.0.2": "", "v1.0.3": "", "v1.0.4": "", "v9.9.9": ""} {
		if got := b.ReleaseProof(ctx, tag, commit, nil).TagSigner; got != want {
			t.Errorf("TagSigner(%s) = %q, want %q", tag, got, want)
		}
	}
}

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
// a signer unknown.
func TestVouched(t *testing.T) {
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
	signers := `alice namespaces="git-board-ci,git-board-release" ` + alicePub + `ci namespaces="git-board-ci" ` + ciPub
	if err := os.WriteFile(filepath.Join(dir, ".allowed_signers"), []byte(signers), 0o644); err != nil {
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
	got := b.Vouched(ctx, rec)
	var who []string
	for _, s := range got[0].Sigs {
		who = append(who, s.Signer)
	}
	if want := []string{"alice", "", "", ""}; len(got) != 2 || len(who) != 4 || who[0] != want[0] || who[1] != "" || who[2] != "" || who[3] != "" {
		t.Errorf("signers %q, want %q", who, want)
	}
	if rec.Published[0].Sigs[0].Signer != "" {
		t.Error("Vouched wrote on the record it was given")
	}
}

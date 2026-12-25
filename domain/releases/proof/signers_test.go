package proof

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A key added is the one a result verifies with, whatever else the file
// holds, and a key removed takes its line alone.
func TestSignersFile(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	for _, args := range [][]string{{"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "a comment", "-f", key}, {"git", "init", "-q", dir}, {"git", "-C", dir, "config", "user.signingkey", key}} {
		if out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	pub, err := PublicKey(ctx, dir)
	if err != nil || !strings.HasPrefix(pub, "ssh-ed25519 ") {
		t.Fatalf("the public key: %q %v", pub, err)
	}
	const before = "# who signs\nbob ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB\n"
	file, err := AddSigner([]byte(before), "ann", pub)
	if err != nil || !strings.HasPrefix(string(file), before) {
		t.Fatalf("added: %s %v", file, err)
	}
	sig, err := Sign(ctx, key, []byte("result"))
	if err != nil {
		t.Fatal(err)
	}
	if who, err := Verify(ctx, file, []byte("result"), sig); err != nil || who != "ann" {
		t.Errorf("verified by %q: %v", who, err)
	}
	all := Signers(file)
	if len(all) != 2 || all[0].Name != "bob" || all[1].Name != "ann" || all[1].Namespaces != Namespace {
		t.Errorf("signers: %+v", all)
	}
	if _, err := AddSigner(file, "eve", pub); err == nil || !strings.Contains(err.Error(), "ann's already") {
		t.Errorf("a key twice: %v", err)
	}
	for _, bad := range [][2]string{{"two words", pub}, {"a\nb", pub}, {"*", pub}, {"", pub}, {"eve", "ssh-ed25519 AAAA"}, {"eve", "not a key"}, {"eve", ""}} {
		if _, err := AddSigner(nil, bad[0], bad[1]); err == nil {
			t.Errorf("taken: %q", bad)
		}
	}
	if left, err := RemoveSigner(file, all[1].Key); err != nil || string(left) != before {
		t.Errorf("removed: %q %v", left, err)
	}
	if _, err := RemoveSigner(file, "nope"); err == nil {
		t.Error("an unknown key removed")
	}
}

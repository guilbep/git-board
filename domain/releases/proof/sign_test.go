package proof

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSignVerify(t *testing.T) {
	t.Parallel()
	alice, signers := key(t, "alice")
	mallory, _ := key(t, "mallory")
	r := Result{Check: "vet", Verdict: Passed, Key: "abc", Platform: "darwin/arm64", Tools: "sha256:00", Commit: "def",
		At: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC), Dur: 3 * time.Second, Log: "sha256:11"}
	var err error
	if r.Sig, err = Sign(ctx(t), alice, Payload(r.Line())); err != nil {
		t.Fatal(err)
	}
	line := r.Line()
	if got, ok := Parse(line); !ok || got != r {
		t.Fatalf("parse %q: %+v %v", line, got, ok)
	}
	if who, err := Verify(ctx(t), []byte(signers), Payload(line), r.Sig); err != nil || who != "alice" {
		t.Errorf("good line: %q %v", who, err)
	}

	changed := strings.Replace(line, "PASSED", "FAILED", 1)
	if _, err := Verify(ctx(t), []byte(signers), Payload(changed), r.Sig); err == nil {
		t.Error("a changed payload verified")
	}

	// the same payload, signed in git's namespace: a commit signature
	// replayed as a result
	other := exec.Command("ssh-keygen", "-Y", "sign", "-n", "git", "-f", alice)
	other.Stdin = strings.NewReader(string(Payload(line)))
	out, err := other.Output()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(ctx(t), []byte(signers), Payload(line), unarmor(string(out))); err == nil {
		t.Error("a signature in namespace git verified")
	}

	// a release's line has its own namespace, and the signers file says
	// who signs in it: neither signature verifies as the other
	rel, err := SignAs(ctx(t), ReleaseNamespace, alice, Payload(line))
	if err != nil {
		t.Fatal(err)
	}
	both := []byte(strings.Replace(signers, `"git-board-ci"`, `"git-board-ci,git-board-release"`, 1))
	if who, err := VerifyAs(ctx(t), ReleaseNamespace, both, Payload(line), rel); err != nil || who != "alice" {
		t.Errorf("a release signature: %q %v", who, err)
	}
	if _, err := VerifyAs(ctx(t), ReleaseNamespace, []byte(signers), Payload(line), rel); err == nil {
		t.Error("a signer of check results alone signed a release")
	}
	if _, err := Verify(ctx(t), both, Payload(line), rel); err == nil {
		t.Error("a release signature verified as a check result")
	}
	if _, err := VerifyAs(ctx(t), ReleaseNamespace, both, Payload(line), r.Sig); err == nil {
		t.Error("a check result's signature verified as a release's")
	}

	sig, _ := Sign(ctx(t), mallory, Payload(line))
	if _, err := Verify(ctx(t), []byte(signers), Payload(line), sig); !errors.Is(err, ErrUnknownSigner) {
		t.Errorf("a key not in the signers file: %v", err)
	}
	if _, err := Verify(ctx(t), nil, Payload(line), r.Sig); !errors.Is(err, ErrUnknownSigner) {
		t.Errorf("no signers file: %v", err)
	}

	// the public key's path signs too: what user.signingkey holds
	if _, err := Sign(ctx(t), alice+".pub", Payload(line)); err != nil {
		t.Errorf("signing with the .pub path: %v", err)
	}
}

func unarmor(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		if l != "" && !strings.HasPrefix(l, "-----") {
			b.WriteString(l)
		}
	}
	return b.String()
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()
	good := "v1 vet PASSED key=k platform=p tools=t commit=c at=2026-10-22T09:00:00Z dur=3s log=l sig=s"
	if _, ok := Parse(good); !ok {
		t.Fatal("good line refused")
	}
	for _, l := range []string{
		"", "v2" + good[2:], strings.Replace(good, "PASSED", "SKIPPED", 1),
		strings.Replace(good, "dur=3s", "dur=3", 1), strings.Replace(good, " sig=s", "", 1),
		strings.Replace(good, "key=k platform=p", "platform=p key=k", 1), good + " extra=1",
	} {
		if _, ok := Parse(l); ok {
			t.Errorf("parsed %q", l)
		}
	}
	if p := string(Payload(good)); p != "git-board-ci/v1\n"+strings.TrimSuffix(good, " sig=s") {
		t.Errorf("payload %q", p)
	}
}

// A user.signingkey written as `key::ssh-ed25519 AAAA…` signs with the
// agent's private key, as git does. The key file is gone: only the agent
// holds the private key.
func TestSignLiteralKey(t *testing.T) {
	alice, signers := key(t, "alice")
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("no ssh-agent")
	}
	// a short path: macOS caps a socket's path near 104 bytes
	sockDir, err := os.MkdirTemp("", "gb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "a")
	agent := exec.Command("ssh-agent", "-D", "-a", sock)
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	t.Setenv("SSH_AUTH_SOCK", sock)
	for i := 0; ; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		} else if i == 50 {
			t.Fatal("ssh-agent did not start")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if out, err := exec.Command("ssh-add", "-q", alice).CombinedOutput(); err != nil {
		t.Fatalf("ssh-add: %v\n%s", err, out)
	}
	pub, err := os.ReadFile(alice + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Remove(alice), os.Remove(alice+".pub")); err != nil {
		t.Fatal(err)
	}

	dir := repo(t)
	run(t, dir, "config", "user.signingkey", "key::"+strings.TrimSpace(string(pub)))
	k, err := SigningKey(ctx(t), dir)
	if err != nil {
		t.Fatal(err)
	}
	payload := Payload("v1 vet PASSED key=k platform=p tools=t commit=c at=2026-10-22T09:00:00Z dur=3s log=l sig=s")
	sig, err := Sign(ctx(t), k, payload)
	if err != nil {
		t.Fatal(err)
	}
	if who, err := Verify(ctx(t), []byte(signers), payload, sig); err != nil || who != "alice" {
		t.Errorf("a literal key's signature: %q %v", who, err)
	}
}

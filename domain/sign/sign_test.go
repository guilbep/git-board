package sign

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func signed(t *testing.T, kind, text, namespace string) (pub, sig string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	key := filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", kind, "-N", "", "-C", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	cmd := exec.Command("ssh-keygen", "-Y", "sign", "-n", namespace, "-f", key)
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	p, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(p)), unarmor(string(out))
}

func unarmor(s string) string {
	var b strings.Builder
	for l := range strings.Lines(s) {
		if !strings.HasPrefix(l, "-----") {
			b.WriteString(strings.TrimSpace(l))
		}
	}
	return b.String()
}

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// What ssh-keygen signs is read here as ssh-keygen reads it, for each kind of
// key a person has.
func TestVerify(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"ed25519", "ecdsa", "rsa"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			pub, sig := signed(t, kind, "the change", Namespace)
			_, other := signed(t, "ed25519", "the change", "git")
			for _, c := range []struct {
				name, file, text, sig string
				who                   string
				unknown               bool // else the signature is not one of this text
			}{
				{"good", "alice " + pub, "the change", sig, "alice", false},
				{"for changes among others", `alice namespaces="git-board-ci,git-board-change" ` + pub, "the change", sig, "alice", false},
				{"until a day to come", `alice valid-before="20270101" ` + pub, "the change", sig, "alice", false},
				{"for checks alone", `alice namespaces="git-board-ci" ` + pub, "the change", sig, "", true},
				{"ended", `alice valid-before="20261201" ` + pub, "the change", sig, "", true},
				{"not yet", `alice valid-after="20270101" ` + pub, "the change", sig, "", true},
				{"nobody listed", "", "the change", sig, "", true},
				{"a pattern names nobody", "* " + pub, "the change", sig, "", true},
				{"an authority is no person", "alice cert-authority " + pub, "the change", sig, "", true},
				{"changed", "alice " + pub, "the change!", sig, "", false},
				{"made for git's commits", "alice " + pub, "the change", other, "", false},
				{"not a signature", "alice " + pub, "the change", "bm8=", "", false},
				{"cut", "alice " + pub, "the change", sig[:len(sig)/2/4*4], "", false},
			} {
				names, err := Verify(Read([]byte("# who\n"+c.file+"\n")), Namespace, []byte(c.text), c.sig, now)
				if who := strings.Join(names, ","); who != c.who || (c.who != "") != (err == nil) || err != nil && errors.Is(err, ErrUnknown) != c.unknown {
					t.Errorf("%s: %q, %v", c.name, who, err)
				}
			}
		})
	}
}

// A signature that Chrome's passkey made, which ssh-keygen accepts too.
func TestVerifyPasskey(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("testdata/passkey_signers")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/passkey.sig")
	if err != nil {
		t.Fatal(err)
	}
	lines, sig := Read(file), unarmor(string(raw))
	if names, err := Verify(lines, Namespace, []byte("approve plan, issue 3f7a, by claire\n"), sig, now); err != nil || strings.Join(names, ",") != "claire" {
		t.Errorf("good: %v, %v", names, err)
	}
	if _, err := Verify(lines, Namespace, []byte("approve another"), sig, now); err == nil || errors.Is(err, ErrUnknown) {
		t.Errorf("another text: %v", err)
	}
	if _, err := Verify(nil, Namespace, []byte("approve plan, issue 3f7a, by claire\n"), sig, now); !errors.Is(err, ErrUnknown) {
		t.Errorf("not listed: %v", err)
	}
}

// A person who leaves: the key counts until a day, and what it signed before
// stays good.
func TestEnd(t *testing.T) {
	t.Parallel()
	pub, sig := signed(t, "ed25519", "x", Namespace)
	key := strings.Fields(pub)[1]
	for _, line := range []string{"alice " + pub, `alice namespaces="git-board-change" ` + pub, `alice valid-before="20300101",namespaces="git-board-change" ` + pub} {
		file, err := End([]byte("# keys\n"+line+"\n"), key, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Verify(Read(file), Namespace, []byte("x"), sig, now); !errors.Is(err, ErrUnknown) {
			t.Errorf("%s, after: %v", file, err)
		}
		if _, err := Verify(Read(file), Namespace, []byte("x"), sig, now.AddDate(0, 0, -20)); err != nil {
			t.Errorf("%s, before: %v", file, err)
		}
	}
	if _, err := End(nil, key, now); err == nil {
		t.Error("a key nobody has")
	}
}

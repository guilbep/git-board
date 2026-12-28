package sign

import (
	"encoding/asn1"
	"math/big"
	"os"
	"slices"
	"testing"

	"encoding/base64"

	"golang.org/x/crypto/ssh"
)

// A browser's answer becomes, byte for byte, the signature that ssh-keygen -Y
// verify accepted (testdata, from Chrome): any clone checks it without
// git-board.
func TestAssertionSignature(t *testing.T) {
	t.Parallel()
	file, err := os.ReadFile("testdata/passkey_signers")
	if err != nil {
		t.Fatal(err)
	}
	armored, err := os.ReadFile("testdata/passkey.sig")
	if err != nil {
		t.Fatal(err)
	}
	want := unarmor(string(armored))
	raw, _ := base64.StdEncoding.DecodeString(want)
	var s signature
	var sig ssh.Signature
	var rs struct{ R, S *big.Int }
	var w struct {
		Origin             string
		Client, Extensions []byte
	}
	if err := ssh.Unmarshal(raw[len(magic):], &s); err != nil {
		t.Fatal(err)
	}
	if err := ssh.Unmarshal(s.Sig, &sig); err != nil {
		t.Fatal(err)
	}
	if err := ssh.Unmarshal(sig.Blob, &rs); err != nil {
		t.Fatal(err)
	}
	if err := ssh.Unmarshal(sig.Rest[5:], &w); err != nil {
		t.Fatal(err)
	}
	der, err := asn1.Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	a := Assertion{Auth: slices.Concat(make([]byte, 32), sig.Rest[:5], w.Extensions), Client: w.Client, Sig: der}
	key := Read(file)[0].Key
	if got, err := a.Signature(key, Namespace); err != nil || got != want {
		t.Errorf("%v\n%s\nwant\n%s", err, got, want)
	}
	if h := PasskeyHost(key); h != "localhost" {
		t.Errorf("its host: %q", h)
	}
	if _, err := (Assertion{Auth: a.Auth, Client: a.Client, Sig: []byte("x")}).Signature(key, Namespace); err == nil {
		t.Error("an answer that is no signature")
	}
}

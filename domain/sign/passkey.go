package sign

import (
	"bytes"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Assertion is what a browser gives for a passkey that signed
// (navigator.credentials.get): each in base64.
type Assertion struct {
	Auth   []byte `json:"auth"`   // authenticatorData
	Client []byte `json:"client"` // clientDataJSON
	Sig    []byte `json:"sig"`    // the signature, in DER
}

// PasskeyHost is the web address that a passkey belongs to; "" for another
// key. A security key that ssh-keygen made belongs to "ssh:", or ssh:<name>.
func PasskeyHost(key ssh.PublicKey) string {
	if key.Type() != ssh.KeyAlgoSKECDSA256 {
		return ""
	}
	var k struct {
		Type, Curve string
		Point       []byte
		Application string
	}
	if ssh.Unmarshal(key.Marshal(), &k) != nil || strings.HasPrefix(k.Application, "ssh:") {
		return ""
	}
	return k.Application
}

// Signature is a passkey's assertion as an SSH signature, in base64: the one
// ssh-keygen -Y verify reads (OpenSSH's PROTOCOL.u2f). It checks nothing:
// Verify does.
func (a Assertion) Signature(key ssh.PublicKey, namespace string) (string, error) {
	var rs struct{ R, S *big.Int }
	if rest, err := asn1.Unmarshal(a.Sig, &rs); err != nil || len(rest) > 0 || len(a.Auth) < 37 {
		return "", errors.New("the browser's answer is not a passkey's")
	}
	var client struct{ Origin string }
	if err := json.Unmarshal(a.Client, &client); err != nil {
		return "", errors.New("the browser's answer is not a passkey's")
	}
	var b bytes.Buffer
	b.Write(ssh.Marshal(struct {
		Format string
		Blob   []byte
	}{webAuthn, ssh.Marshal(rs)}))
	b.Write(a.Auth[32:37]) // the flags, the counter
	b.Write(ssh.Marshal(struct {
		Origin     string
		Client     []byte
		Extensions []byte
	}{client.Origin, a.Client, a.Auth[37:]}))
	out := append([]byte(magic), ssh.Marshal(signature{Version: 1, Key: key.Marshal(), Namespace: namespace, Hash: "sha512", Sig: b.Bytes()})...)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Package sign reads who signed a change: a signers file (OpenSSH's
// allowed_signers) and the SSH signatures of `ssh-keygen -Y sign`, checked
// here and not by ssh-keygen, as a page shows hundreds. It makes none.
package sign

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Namespace is the SSH signature namespace of a change on the board
// (docs/spec/forge.md, Signed changes).
const Namespace = "git-board-change"

// ErrUnknown is a good signature by a key that the signers file does not
// have, or not for this namespace and time: the error says which.
var ErrUnknown = errors.New("the project does not list the key")

// Line is one line of a signers file.
type Line struct {
	Names         []string
	Key           ssh.PublicKey
	Namespaces    []string // none: every one
	After, Before time.Time
}

// Read reads a signers file. A line that is no key, one of a certificate
// authority, and a name that is a pattern, are left out: a change needs the
// name of a person.
func Read(file []byte) []Line {
	var out []Line
	for _, l := range strings.Split(string(file), "\n") {
		names, rest, ok := strings.Cut(strings.TrimSpace(l), " ")
		if !ok || strings.HasPrefix(names, "#") {
			continue
		}
		key, _, options, _, err := ssh.ParseAuthorizedKey([]byte(rest))
		if err != nil {
			continue
		}
		x := Line{Key: key}
		for _, n := range strings.Split(names, ",") {
			if n != "" && !strings.ContainsAny(n, "*?!") {
				x.Names = append(x.Names, n)
			}
		}
		good := len(x.Names) > 0
		for _, o := range options {
			k, v, _ := strings.Cut(o, "=")
			v = strings.Trim(v, `"`)
			switch strings.ToLower(k) {
			case "namespaces":
				x.Namespaces = strings.Split(v, ",")
			case "valid-after":
				x.After, err = day(v)
				good = good && err == nil
			case "valid-before":
				x.Before, err = day(v)
				good = good && err == nil
			default: // cert-authority, or one that limits the key in a way not known here
				good = false
			}
		}
		if good {
			out = append(out, x)
		}
	}
	return out
}

// day is a time of a signers file. Without a Z ssh-keygen reads it in the
// zone of the computer; here it is UTC, so that every clone says the same.
func day(s string) (time.Time, error) {
	s = strings.TrimSuffix(s, "Z")
	for _, f := range []string{"20060102", "200601021504", "20060102150405"} {
		if len(s) == len(f) {
			return time.Parse(f, s)
		}
	}
	return time.Time{}, fmt.Errorf("a time as YYYYMMDD, not %q", s)
}

// For says the line lets its key sign in a namespace.
func (l Line) For(namespace string) bool {
	return len(l.Namespaces) == 0 || slices.Contains(l.Namespaces, namespace) || slices.Contains(l.Namespaces, "*")
}

// Of are the lines of a key, in base64.
func Of(lines []Line, key string) []Line {
	return slices.DeleteFunc(slices.Clone(lines), func(l Line) bool { return base64.StdEncoding.EncodeToString(l.Key.Marshal()) != key })
}

// End is the signers file where a key counts until a day, that day out: what
// it signed before stays good.
func End(file []byte, key string, on time.Time) ([]byte, error) {
	lines := strings.Split(string(file), "\n")
	found := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "#") || !slices.Contains(strings.Fields(l), key) {
			continue
		}
		names, rest, ok := strings.Cut(strings.TrimSpace(l), " ")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(until.ReplaceAllString(rest, ""))
		sep := " "
		if !plain.MatchString(rest) { // options are there: one more
			sep = ","
		}
		lines[i], found = names+` valid-before="`+on.Format("20060102")+`"`+sep+rest, true
	}
	if !found {
		return nil, errors.New("no signer has this key")
	}
	return []byte(strings.Join(lines, "\n")), nil
}

var (
	until = regexp.MustCompile(`(,valid-before="[^"]*"|valid-before="[^"]*",?)`)
	plain = regexp.MustCompile(`^(ssh|ecdsa|sk-ssh|sk-ecdsa)-`)
)

// signature is an SSH signature's parts (OpenSSH's PROTOCOL.sshsig).
type signature struct {
	Version   uint32
	Key       []byte
	Namespace string
	Reserved  string
	Hash      string
	Sig       []byte
}

const magic = "SSHSIG"

// Blob is what the key signs for a message: PROTOCOL.sshsig's signed data.
func Blob(namespace string, message []byte) []byte {
	h := sha512.Sum512(message)
	return append([]byte(magic), ssh.Marshal(struct {
		Namespace, Reserved, Hash string
		Sum                       []byte
	}{namespace, "", "sha512", h[:]})...)
}

// Verify checks a signature of a message, in base64, and gives the names its
// key has in the signers file at a time. An error that is not ErrUnknown says
// that the signature is not one of this message.
func Verify(lines []Line, namespace string, message []byte, sig string, at time.Time) ([]string, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(sig)
	if err != nil || !bytes.HasPrefix(raw, []byte(magic)) {
		return nil, errors.New("it is no SSH signature")
	}
	var s signature
	if err := ssh.Unmarshal(raw[len(magic):], &s); err != nil || s.Version != 1 {
		return nil, errors.New("it is no SSH signature")
	}
	if s.Namespace != namespace {
		return nil, fmt.Errorf("it was made for %q", s.Namespace)
	}
	key, err := ssh.ParsePublicKey(s.Key)
	if err != nil {
		return nil, errors.New("its key does not read")
	}
	blob := Blob(namespace, message)
	switch s.Hash {
	case "sha512":
	case "sha256":
		h := sha256.Sum256(message)
		blob = append([]byte(magic), ssh.Marshal(struct {
			Namespace, Reserved, Hash string
			Sum                       []byte
		}{namespace, "", "sha256", h[:]})...)
	default:
		return nil, fmt.Errorf("its hash is %q", s.Hash)
	}
	if err := check(key, blob, s.Sig); err != nil {
		return nil, err
	}
	why := ErrUnknown
	for _, l := range lines {
		if !bytes.Equal(l.Key.Marshal(), s.Key) {
			continue
		}
		switch {
		case !l.For(namespace):
			why = fmt.Errorf("%w for changes, only for %s", ErrUnknown, strings.Join(l.Namespaces, ", "))
		case !l.After.IsZero() && at.Before(l.After):
			why = fmt.Errorf("%w before %s", ErrUnknown, l.After.Format(time.DateOnly))
		case !l.Before.IsZero() && !at.Before(l.Before):
			why = fmt.Errorf("%w after %s", ErrUnknown, l.Before.Format(time.DateOnly))
		default:
			return l.Names, nil
		}
	}
	return nil, why
}

var errChanged = errors.New("the change is not the one that was signed")

func check(key ssh.PublicKey, blob, sig []byte) error {
	var s ssh.Signature
	if err := ssh.Unmarshal(sig, &s); err != nil {
		return errors.New("it is no SSH signature")
	}
	switch s.Format {
	case ssh.KeyAlgoRSA: // SHA-1
		return errors.New("its hash is SHA-1")
	case webAuthn:
		return passkey(key, blob, s)
	}
	if err := key.Verify(blob, &s); err != nil {
		return errChanged
	}
	// a security key says that someone touched it
	if strings.HasPrefix(s.Format, "sk-") && (len(s.Rest) != 5 || s.Rest[0]&touched == 0) {
		return errors.New("nobody touched the security key")
	}
	return nil
}

// webAuthn is the format of a passkey's signature: the browser signs its own
// words around the blob (OpenSSH's PROTOCOL.u2f, webauthn signatures).
const (
	webAuthn = "webauthn-sk-ecdsa-sha2-nistp256@openssh.com"

	touched    = 0x01
	verified   = 0x04 // the finger, the face or the PIN of its person
	extensions = 0x80
)

func passkey(key ssh.PublicKey, blob []byte, s ssh.Signature) error {
	if key.Type() != ssh.KeyAlgoSKECDSA256 {
		return errors.New("it is a passkey's, and its key is not")
	}
	var k struct {
		Type, Curve string
		Point       []byte
		Application string
	}
	if err := ssh.Unmarshal(key.Marshal(), &k); err != nil {
		return errors.New("its key does not read")
	}
	if len(s.Rest) < 5 {
		return errors.New("it is cut")
	}
	flags, counter := s.Rest[0], s.Rest[1:5]
	var w struct {
		Origin     string
		Client     []byte
		Extensions []byte
	}
	if err := ssh.Unmarshal(s.Rest[5:], &w); err != nil {
		return errors.New("it is cut")
	}
	want := `{"type":"webauthn.get","challenge":"` + base64.RawURLEncoding.EncodeToString(blob) + `","origin":"` + w.Origin + `"`
	if strings.Contains(w.Origin, `"`) || !bytes.HasPrefix(w.Client, []byte(want)) {
		return errChanged
	}
	if flags&touched == 0 {
		return errors.New("nobody touched the passkey")
	}
	if flags&verified == 0 {
		return errors.New("the passkey did not check who used it")
	}
	if (flags&extensions != 0) != (len(w.Extensions) > 0) {
		return errors.New("it is cut")
	}
	// what the passkey signed, as the ordinary key of its point checks it
	app, client := sha256.Sum256([]byte(k.Application)), sha256.Sum256(w.Client)
	signed := append(app[:], flags)
	signed = append(append(append(signed, counter...), w.Extensions...), client[:]...)
	plain, err := ssh.ParsePublicKey(ssh.Marshal(struct {
		Type, Curve string
		Point       []byte
	}{ssh.KeyAlgoECDSA256, k.Curve, k.Point}))
	if err != nil {
		return errors.New("its key does not read")
	}
	if plain.Verify(signed, &ssh.Signature{Format: ssh.KeyAlgoECDSA256, Blob: s.Blob}) != nil {
		return errChanged
	}
	return nil
}

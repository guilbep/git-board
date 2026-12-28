package proof

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Signer is a line of the signers file (OpenSSH's allowed_signers): whose
// signed results count.
type Signer struct {
	Name       string `json:"name"`
	Type       string `json:"type"` // ssh-ed25519
	Key        string `json:"key"`  // the key in base64
	Namespaces string `json:"namespaces,omitempty"`
}

var (
	signerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@+-]*$`)
	keyType    = regexp.MustCompile(`^(ssh|ecdsa|sk-ssh|sk-ecdsa)-[A-Za-z0-9@.-]+$`)
	namespaces = regexp.MustCompile(`namespaces="([^"]*)"`)
)

// Signers reads a signers file: a line that is no key is left out.
func Signers(file []byte) []Signer {
	out := []Signer{}
	for _, l := range strings.Split(string(file), "\n") {
		if s, ok := signerOf(l); ok {
			out = append(out, s)
		}
	}
	return out
}

func signerOf(line string) (Signer, bool) {
	f := strings.Fields(line)
	if len(f) < 3 || strings.HasPrefix(f[0], "#") {
		return Signer{}, false
	}
	i := slices.IndexFunc(f[1:], keyType.MatchString) + 1
	if i < 1 || i+1 >= len(f) {
		return Signer{}, false
	}
	s := Signer{Name: f[0], Type: f[i], Key: f[i+1]}
	if m := namespaces.FindStringSubmatch(line); m != nil {
		s.Namespaces = m[1]
	}
	return s, true
}

// ParseKey reads a public key as ssh-keygen prints it: its type, then its
// base64, then any comment.
func ParseKey(text string) (typ, key string, err error) {
	f := strings.Fields(text)
	if len(f) < 2 || !keyType.MatchString(f[0]) {
		return "", "", errors.New("a public SSH key, as in a .pub file: ssh-ed25519 AAAA…")
	}
	// the blob starts with the length of its type, then the type
	raw, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil || len(raw) < 4+len(f[0]) || string(raw[4:4+len(f[0])]) != f[0] {
		return "", "", fmt.Errorf("the key after %s is cut or changed: copy the whole .pub line", f[0])
	}
	return f[0], f[1], nil
}

// AddSigner is the signers file with name's key at its end, trusted for
// the checks' results alone.
func AddSigner(file []byte, name, publicKey string) ([]byte, error) {
	return Trust(file, name, publicKey, Namespace)
}

// Trust is the signers file with name's key trusted in a namespace: a line at
// its end, or the line that name has for this key with the namespace added.
func Trust(file []byte, name, publicKey, namespace string) ([]byte, error) {
	if !signerName.MatchString(name) {
		return nil, fmt.Errorf("a signer's name is one word of letters, digits and . _ @ + -, not %q", name)
	}
	typ, key, err := ParseKey(publicKey)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(Signers(file), func(s Signer) bool { return s.Key == key }); i >= 0 {
		had := Signers(file)[i]
		if had.Name != name || had.Namespaces == "" || slices.Contains(strings.Split(had.Namespaces, ","), namespace) {
			return nil, fmt.Errorf("this key is %s's already", had.Name)
		}
		lines := strings.Split(string(file), "\n")
		for i, l := range lines {
			if s, ok := signerOf(l); ok && s.Key == key {
				lines[i] = strings.Replace(l, `namespaces="`+had.Namespaces+`"`, `namespaces="`+had.Namespaces+","+namespace+`"`, 1)
			}
		}
		return []byte(strings.Join(lines, "\n")), nil
	}
	out := strings.TrimRight(string(file), "\n")
	if out != "" {
		out += "\n"
	}
	return []byte(out + name + ` namespaces="` + namespace + `" ` + typ + " " + key + "\n"), nil
}

// RemoveSigner is the signers file without the line of this key.
func RemoveSigner(file []byte, key string) ([]byte, error) {
	lines := strings.Split(string(file), "\n")
	left := slices.DeleteFunc(slices.Clone(lines), func(l string) bool { s, ok := signerOf(l); return ok && s.Key == key })
	if key == "" || len(left) == len(lines) {
		return nil, errors.New("no signer has this key")
	}
	return []byte(strings.Join(left, "\n")), nil
}

// PublicKey is the public half of the key that signs this clone's
// results (SigningKey).
func PublicKey(ctx context.Context, dir string) (string, error) {
	key, err := SigningKey(ctx, dir)
	if err != nil {
		return "", err
	}
	return PublicKeyOf(ctx, key)
}

// PublicKeyOf is the public half of a key as SignAs takes it.
func PublicKeyOf(ctx context.Context, key string) (string, error) {
	if pub := literal(key); pub != "" {
		return pub, nil
	}
	for _, f := range []string{strings.TrimSuffix(key, ".pub") + ".pub", key} {
		if data, err := os.ReadFile(f); err == nil {
			if _, _, err := ParseKey(string(data)); err == nil {
				return strings.TrimSpace(string(data)), nil
			}
		}
	}
	// the private key alone; one with a passphrase says so, and never asks
	out, err := sshKeygen(ctx, nil, "-y", "-P", "", "-f", key)
	if err != nil {
		return "", fmt.Errorf("git's user.signingkey, %s, is no SSH key that can be read here: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

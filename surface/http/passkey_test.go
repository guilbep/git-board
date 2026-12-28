package httpapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// testPasskey is a passkey for board.example.com, as a browser uses one.
type testPasskey struct {
	key   *ecdsa.PrivateKey
	flags byte
}

func newPasskey(t *testing.T) (*testPasskey, string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := k.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	const kind = "sk-ecdsa-sha2-nistp256@openssh.com"
	pub := ssh.Marshal(struct {
		Type, Curve string
		Point       []byte
		Application string
	}{kind, "nistp256", point, "board.example.com"})
	return &testPasskey{k, 0x05}, kind + " " + base64.StdEncoding.EncodeToString(pub)
}

// answer is X-Git-Board-Signature for a challenge.
func (p *testPasskey) answer(t *testing.T, id string, challenge []byte) string {
	t.Helper()
	client := []byte(`{"type":"webauthn.get","challenge":"` + base64.RawURLEncoding.EncodeToString(challenge) + `","origin":"https://board.example.com","crossOrigin":false}`)
	rp := sha256.Sum256([]byte("board.example.com"))
	auth := binary.BigEndian.AppendUint32(append(rp[:], p.flags), 7)
	ch := sha256.Sum256(client)
	h := sha256.Sum256(append(append([]byte{}, auth...), ch[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, p.key, h[:])
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"id": id, "auth": auth, "client": client, "sig": sig})
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// On a server, in a project that counts signed decisions only: Claire decides
// with her passkey, and nothing is written before. No other passkey, answer or
// login does it for her.
func TestPasskeyDecides(t *testing.T) {
	t.Parallel()
	dir, _ := newBoard(t)
	claire, line := newPasskey(t)
	mallory, other := newPasskey(t)
	for name, text := range map[string]string{
		".git-board.toml":  "[fields.risk]\nsingle = true\noptions = [\"low\", \"normal\"]\n[signing]\nrequired = true\n",
		".allowed_signers": "claire namespaces=\"git-board-change\" " + line + "\nmallory namespaces=\"git-board-change\" " + other + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "who signs")
	s, err := New(ctx, Options{Dir: dir, Version: "test", Exposed: []string{"board.example.com"}, Proxied: true, LoginHeader: "X-Forwarded-User"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	do := func(method, path, body, login string, headers ...string) (int, []byte) {
		t.Helper()
		r := httptest.NewRequest(method, "http://board.example.com"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://board.example.com")
		r.Header.Set("X-Forwarded-User", login)
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Code, w.Body.Bytes()
	}
	for _, name := range []string{"claire", "mallory"} {
		if code, body := do("PUT", "/api/me", `{"name":"`+name+`","email":"`+name+`@example.com"}`, name); code >= 300 {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	var made struct{ ID string }
	code, body := do("POST", "/api/issues", `{"title":"Export crashes"}`, "claire")
	if json.Unmarshal(body, &made); code >= 300 || made.ID == "" {
		t.Fatalf("an issue, without a signature: %d %s", code, body)
	}
	const risk = `{"set":["risk=low"]}`
	path := "/api/issues/" + made.ID
	can := []string{"X-Git-Board-Passkey", "board.example.com"}

	type ask struct {
		Code    string
		Passkey struct {
			ID, What  string
			Challenge []byte
		}
	}
	asked := func(login string) ask {
		t.Helper()
		code, body := do("PATCH", path, risk, login, can...)
		var a ask
		if json.Unmarshal(body, &a); code != 428 || a.Code != "passkey" || a.Passkey.What != "risk" || len(a.Passkey.Challenge) == 0 {
			t.Fatalf("%s is asked: %d %s", login, code, body)
		}
		return a
	}
	labels := func() string {
		t.Helper()
		_, body := do("GET", "/api/issues/"+made.ID, "", "claire")
		var th struct {
			Labels []string
			Events []struct {
				Kind string
				Seal *struct{ State, By string }
			}
		}
		if err := json.Unmarshal(body, &th); err != nil {
			t.Fatal(err)
		}
		out := strings.Join(th.Labels, ",")
		if e := th.Events[len(th.Events)-1]; e.Kind == "labels" && e.Seal != nil {
			out += " " + e.Seal.State + " " + e.Seal.By
		}
		return out
	}

	// a page that can't ask is told how to decide
	if code, body := do("PATCH", path, risk, "claire"); code != 403 || !strings.Contains(string(body), "Make a passkey") {
		t.Errorf("without a passkey: %d %s", code, body)
	}
	a := asked("claire")
	with := func(sig string) []string { return append(append([]string{}, can...), "X-Git-Board-Signature", sig) }
	if code, body := do("PATCH", path, risk, "claire", with(mallory.answer(t, a.Passkey.ID, a.Passkey.Challenge))...); code != 403 {
		t.Errorf("another person's passkey: %d %s", code, body)
	}
	a = asked("claire")
	if code, body := do("PATCH", path, risk, "claire", with(claire.answer(t, a.Passkey.ID, []byte("something else")))...); code != 403 {
		t.Errorf("a signature of something else: %d %s", code, body)
	}
	a = asked("claire")
	lazy := &testPasskey{claire.key, 0x01}
	if code, body := do("PATCH", path, risk, "claire", with(lazy.answer(t, a.Passkey.ID, a.Passkey.Challenge))...); code != 403 {
		t.Errorf("a passkey that checked nobody: %d %s", code, body)
	}
	a = asked("claire")
	sig := claire.answer(t, a.Passkey.ID, a.Passkey.Challenge)
	if code, body := do("PATCH", path, `{"set":["risk=normal"]}`, "claire", with(sig)...); code != 428 {
		t.Errorf("her signature, for another decision: %d %s", code, body)
	}
	a = asked("claire")
	sig = claire.answer(t, a.Passkey.ID, a.Passkey.Challenge)
	if code, body := do("PATCH", path, risk, "mallory", with(sig)...); code != 428 {
		t.Errorf("her signature, sent by another login: %d %s", code, body)
	}
	if got := labels(); got != "" {
		t.Fatalf("something was written: %q", got)
	}
	a = asked("claire")
	sig = claire.answer(t, a.Passkey.ID, a.Passkey.Challenge)
	if code, body := do("PATCH", path, risk, "claire", with(sig)...); code >= 300 {
		t.Fatalf("her own: %d %s", code, body)
	}
	if got := labels(); got != "risk:low good claire" {
		t.Errorf("the decision: %q", got)
	}
}

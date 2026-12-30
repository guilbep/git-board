package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/home"
)

// in a process of its own, as TestHome: a home changes what each git may do
func TestHomeMoves(t *testing.T) {
	if os.Getenv(homeAlone) == "" {
		t.Parallel()
		cmd := exec.Command(os.Args[0], "-test.run", "^TestHomeMoves$", "-test.v")
		cmd.Env = append(os.Environ(), homeAlone+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	own, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", own)
	t.Setenv("USERPROFILE", own)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(own, ".config"))
	repo, code := filepath.Join(own, "git", "app"), filepath.Join(own, "code")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v, %s", err, out)
	}
	h, err := home.New(home.Options{Folder: repo, Cache: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	hs := &homes{}
	srv := httptest.NewServer(hs)
	defer srv.Close()
	hs.at = srv.URL
	s := newHomeServer(ctx, HomeOptions{Home: h, Log: slog.New(slog.DiscardHandler)})
	s.stop = stop
	hs.show(s)
	defer func() { stop(); hs.wait() }()
	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+s.door.secret) // the door is the next home's too
		req.Header.Set("Origin", srv.URL)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		got := map[string]any{}
		_ = json.Unmarshal(data, &got)
		return res.StatusCode, got
	}
	if status, got := do("GET", "/api/home/folder", ""); status != 200 || got["inside"] != repo {
		t.Errorf("its own: %d, %v", status, got)
	}
	if status, _ := do("PUT", "/api/home/folder", `{"folder":"~/no/such"}`); status != 400 {
		t.Errorf("no such folder: %d", status)
	}
	s.mu.Lock()
	s.job = &homeJob{Kind: "refresh", Running: true}
	s.mu.Unlock()
	if status, _ := do("PUT", "/api/home/folder", `{"folder":"~/code"}`); status == 200 {
		t.Error("it moved while it worked")
	}
	if kept, _ := home.KeptFolder(); kept != "" {
		t.Errorf("kept %q, refused", kept)
	}
	s.mu.Lock()
	s.job = nil
	s.mu.Unlock()
	for _, to := range []struct{ write, folder string }{{"~/code", code}, {"~/code", code}, {"~/git", filepath.Join(own, "git")}} {
		if status, got := do("PUT", "/api/home/folder", `{"folder":"`+to.write+`"}`); status != 200 {
			t.Fatalf("%s: %d, %v", to.write, status, got)
		}
		if _, got := do("GET", "/api/home", ""); got["folder"] != to.folder {
			t.Errorf("after %s home shows %v", to.write, got["folder"])
		}
		if kept, err := home.KeptFolder(); err != nil || kept != to.folder {
			t.Errorf("kept %q, %v", kept, err)
		}
	}
	if s.ctx.Err() == nil {
		t.Error("the first home goes on")
	}
}

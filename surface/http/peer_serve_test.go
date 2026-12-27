//go:build linux || darwin

package httpapi

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A real server on localhost, and the system's own answer: this user gets the
// board, and nobody is refused, also when it closes at once. The second needs
// Linux and root: .github/scripts/own-user.sh does it on each system.
func TestServeOwnUser(t *testing.T) {
	t.Parallel()
	if _, err := ownUser([]netip.Addr{netip.MustParseAddr("127.0.0.1")}); err != nil {
		t.Skip(err)
	}
	dir, ids := newBoard(t)
	shared, _ := newBoard(t)
	serve := func(dir string, o ServeOptions) (url string, logs *syncWriter) {
		t.Helper()
		logs = &syncWriter{w: new(bytes.Buffer)}
		o.Dir, o.Addr = dir, "127.0.0.1:0"
		o.Log, _ = NewLogger(logs, "warn", "text")
		ready, ended := make(chan string, 1), make(chan error, 1)
		o.Ready = func(url string) { ready <- url }
		ctx, stop := context.WithCancel(context.Background())
		go func() { ended <- Serve(ctx, o) }()
		t.Cleanup(func() {
			stop()
			if err := <-ended; err != nil {
				t.Error(err)
			}
		})
		select {
		case url = <-ready:
		case err := <-ended:
			ended <- nil
			t.Fatal(err)
		}
		return url, logs
	}
	get := func(url string, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (int, string) {
		t.Helper()
		c := http.Client{Transport: &http.Transport{DialContext: dial, DisableKeepAlives: true}, Timeout: 10 * time.Second}
		res, err := c.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	url, logs1 := serve(dir, ServeOptions{})
	if status, body := get(url+"/api/board", nil); status != 200 {
		t.Fatalf("this user: %d, %s", status, body)
	}
	if inst, ok := Running(filepath.Join(dir, ".git")); !ok || inst.URL != url {
		t.Errorf("not found running: %+v, %v", inst, ok)
	}
	if strings.Contains(logged(logs1), "every user of this computer") {
		t.Errorf("a warning, with the check on: %s", logged(logs1))
	}

	// a clone that two users share: the other's board stays the one its file
	// names, and this user's is served too
	others := httptest.NewServer((&peers{}).only(http.NotFoundHandler()))
	defer others.Close()
	inst := Instance{URL: others.URL, PID: os.Getpid()}
	if err := writeInstance(filepath.Join(shared, ".git"), inst); err != nil {
		t.Fatal(err)
	}
	url2, logs := serve(shared, ServeOptions{AnyUser: true})
	if got, ok := Served(filepath.Join(shared, ".git")); !ok || got != inst || !strings.Contains(logged(logs), "another user's board runs here") {
		t.Errorf("another user's board: %+v, %v; the log says %s", got, ok, logged(logs))
	}
	if _, ok := Running(filepath.Join(shared, ".git")); ok {
		t.Error("another user's board is taken for one's own")
	}

	if os.Geteuid() != 0 || dialAs == nil {
		t.Skip("no connection of another user can be made here")
	}
	if status, _ := get(url+"/api/board", dialAs(nobody)); status != 403 {
		t.Errorf("nobody: %d, want 403", status)
	}
	if status, _ := get(url2+"/api/board", dialAs(nobody)); status != 200 {
		t.Errorf("nobody, with --any-user: %d", status)
	}
	const body = `{"body":"from nobody"}`
	issue := "/api/issues/" + string(ids[1])
	for range 50 {
		c, err := dialAs(nobody)(t.Context(), "tcp", strings.TrimPrefix(url, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(c, "POST "+issue+"/comments HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: "+strconv.Itoa(len(body))+"\r\n\r\n"+body)
		_ = c.Close()
	}
	for end := time.Now().Add(20 * time.Second); strings.Count(logged(logs1), "/comments") < 50 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if n := strings.Count(logged(logs1), issue+"/comments"); n != 50 {
		t.Errorf("%d of nobody's 50 writes were refused", n)
	}
	if _, thread := get(url+issue, nil); strings.Contains(thread, "from nobody") || !strings.Contains(thread, "events") {
		t.Errorf("a write of nobody's landed: %s", thread)
	}
}

func logged(w *syncWriter) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w.(*bytes.Buffer).String()
}

const nobody = 65534

// The list is asked by addresses alone. Between the connection and the
// question its other end can have closed, and another user's program have the
// same port: what the list says then is of that one. ask is that moment here.
func TestConnectionStands(t *testing.T) {
	t.Parallel()
	for _, closes := range []bool{false, true} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		client, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		server, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		p := &peers{uid: 7, ask: func(_, _ netip.AddrPort) (peer, error) {
			if closes {
				_ = client.(*net.TCPConn).SetLinger(0) // a reset: the port is free at once
				_ = client.Close()
				time.Sleep(20 * time.Millisecond)
			}
			return peer{uid: 7}, nil // the one who has the port now
		}}
		who, _ := p.conn(t.Context(), server).Value(peerKey{}).(func() error)
		if err := who(); (err != nil) != closes {
			t.Errorf("closed meanwhile: %v; the answer was taken: %v", closes, err == nil)
		}
	}
}

package httpapi

import (
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// A server with the check refuses each route to another user, and to a
// connection that it can't tell the user of. It asks once for a connection.
func TestOwnUserOnly(t *testing.T) {
	t.Parallel()
	dir, ids := newBoard(t)
	asked := 0
	uid, fails := 1000, error(nil)
	p := &peers{uid: 1000, ask: func(client, server netip.AddrPort) (peer, error) { asked++; return peer{uid: uid}, fails }}
	s, err := New(ctx, Options{Dir: dir, own: p, Static: fstest.MapFS{"index.html": {Data: []byte("the page")}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	srv := httptest.NewUnstartedServer(s.Handler())
	srv.Config.ConnContext = p.conn
	srv.Start()
	t.Cleanup(srv.Close)
	const other = -1 // a refusal
	for _, c := range []struct {
		name  string
		uid   int
		fails error
		want  int
	}{
		{"the user", 1000, nil, 200}, {"root", 0, nil, 200}, {"another", 1001, nil, other}, {"nobody", 65534, nil, other},
		{"one that can't be told", 1000, errNoRow, other},
	} {
		uid, fails, asked = c.uid, c.fails, 0
		client := &http.Client{Transport: &http.Transport{}}
		for _, path := range []string{"GET /", "GET /api/board", "GET /api/events", "GET /api/uploads", "GET /nothing", "OPTIONS /api/board",
			"POST /api/issues/" + string(ids[1]) + "/comments"} {
			method, path, _ := strings.Cut(path, " ")
			if c.want == 200 && (method != "GET" || path != "/" && path != "/api/board") {
				continue
			}
			req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(""))
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == 200 && res.StatusCode != 200 {
				t.Errorf("%s: %s %s: %d", c.name, method, path, res.StatusCode)
			}
			if c.want == other {
				if strings.HasPrefix(path, "/api/") {
					if e := want[apiError](t, res, 403); e.Code != "other-user" || !strings.Contains(e.Message, "--any-user") {
						t.Errorf("%s: %s %s: %+v", c.name, method, path, e)
					}
				} else if res.StatusCode != 403 {
					t.Errorf("%s: %s %s: %d", c.name, method, path, res.StatusCode)
				}
			}
			_, _ = io.Copy(io.Discard, res.Body) // else the next goes on a connection of its own
			res.Body.Close()
		}
		client.CloseIdleConnections()
		if c.want == 200 && asked != 1 {
			t.Errorf("%s: asked %d times for one connection", c.name, asked)
		}
	}
	// a server that forgot to ask answers no one
	bare := httptest.NewServer(p.only(http.NotFoundHandler()))
	defer bare.Close()
	if res, err := http.Get(bare.URL + "/api/board"); err != nil || res.StatusCode != 403 {
		t.Errorf("no answer from the system: %v, %v", res, err)
	}
	here := []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	for name, ask := range map[string]func(_, _ netip.AddrPort) (peer, error){
		"names another user":    func(_, _ netip.AddrPort) (peer, error) { return peer{uid: 0}, nil },
		"names another process": func(_, _ netip.AddrPort) (peer, error) { return peer{uid: 1000, pid: 1}, nil },
		"can't tell":            func(_, _ netip.AddrPort) (peer, error) { return peer{uid: 1000}, errNoRow },
	} {
		if err := (&peers{uid: 1000, ask: ask}).try(here); err == nil {
			t.Errorf("a system that %s is believed, for one's own connection", name)
		}
	}
}

// macOS's table is taken only as Apple's sources write it: whatever else it
// holds, nothing is told, and no length in it is followed out of it. That it
// tells the user is proved on a Mac alone (.github/scripts/own-user.sh).
func TestPCBTableIsNotTrusted(t *testing.T) {
	t.Parallel()
	client, server := netip.MustParseAddrPort("127.0.0.1:40001"), netip.MustParseAddrPort("127.0.0.1:8080")
	rec := func(n, kind uint32, size int) []byte {
		b := make([]byte, size)
		binary.NativeEndian.PutUint32(b, n)
		binary.NativeEndian.PutUint32(b[4:], kind)
		return b
	}
	head := rec(pcbHeader, 1, pcbHeader)
	for name, table := range map[string][]byte{
		"nothing":                  nil,
		"half a header":            head[:10],
		"no end":                   head,
		"a header of another size": rec(32, 1, 32),
		"more after the end":       slices.Concat(head, head, head),
		"a length of 0":            slices.Concat(head, rec(0, pcbSocket, 104), head),
		"a length past the end":    slices.Concat(head, rec(1<<20, pcbSocket, 104), head),
		"the largest length":       slices.Concat(head, rec(1<<32-1, pcbSocket, 104), head),
		"another socket's size":    slices.Concat(head, rec(112, pcbSocket, 112), head),
		"another address's size":   slices.Concat(head, rec(112, pcbAddrs, 112), head),
		"a state with no socket":   slices.Concat(head, rec(204, pcbTCP, 208), head),
	} {
		if who, err := pcbPeer(table, client, server); !errors.Is(err, errPCB) {
			t.Errorf("%s: %+v, %v", name, who, err)
		}
	}
	if _, err := pcbPeer(slices.Concat(head, head), client, server); !errors.Is(err, errNoRow) {
		t.Errorf("a table with no connection: %v", err)
	}
}

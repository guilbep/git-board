package httpapi

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// The system's list of connections, as Linux writes it: the user of a live
// one, and no user for one that is closed, half closed or not there.
func TestProcUser(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const head = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	row := func(client, server, state, uid, inode string) string {
		return "   0: " + client + " " + server + " " + state + " 00000000:00000000 00:00000000 00000000 " + uid + "        0 " + inode + " 1 0000000066f3fba9 20 4 30 10 -1\n"
	}
	const at, at6, mapped = "0100007F:1F90", "00000000000000000000000001000000:1F90", "0000000000000000FFFF00000100007F:"
	for name, rows := range map[string]string{
		"tcp": row(at, "0100007F:9C41", "01", "7", "9") + // the server's end of the first
			row("0100007F:9C41", at, "01", "1000", "101") +
			row("0100007F:9C42", at, "01", "0", "0") +
			row("0100007F:9C43", at, "05", "1000", "103") +
			row("0100007F:9C44", at, "06", "0", "0") +
			row("0100007F:9C45", "0100007F:1F91", "01", "1000", "105"), // to another server
		"tcp6": row("00000000000000000000000001000000:9C41", at6, "01", "1001", "201") +
			row(mapped+"9C46", mapped+"1F90", "01", "1002", "202"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(head+rows), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name, client, server string
		uid                  int // -1: none
	}{
		{"a user's", "127.0.0.1:40001", "127.0.0.1:8080", 1000},
		{"closed, and listed as root's", "127.0.0.1:40002", "127.0.0.1:8080", -1},
		{"half closed", "127.0.0.1:40003", "127.0.0.1:8080", -1},
		{"over", "127.0.0.1:40004", "127.0.0.1:8080", -1},
		{"to another server", "127.0.0.1:40005", "127.0.0.1:8080", -1},
		{"IPv4 of an IPv6 socket", "127.0.0.1:40006", "127.0.0.1:8080", 1002},
		{"the same, as the server may see it", "[::ffff:127.0.0.1]:40006", "[::ffff:127.0.0.1]:8080", 1002},
		{"IPv6", "[::1]:40001", "[::1]:8080", 1001},
		{"not there", "127.0.0.1:40007", "127.0.0.1:8080", -1},
	} {
		uid, err := procUser(dir, netip.MustParseAddrPort(c.client), netip.MustParseAddrPort(c.server))
		if err != nil {
			uid = -1
		}
		if uid != c.uid {
			t.Errorf("%s: user %d (%v), want %d", c.name, uid, err, c.uid)
		}
	}
	if _, err := procUser(t.TempDir(), netip.MustParseAddrPort("127.0.0.1:1"), netip.MustParseAddrPort("127.0.0.1:2")); err == nil {
		t.Error("no list, and no error")
	}
	for name, c := range map[string]struct {
		proc fstest.MapFS
		ok   bool
	}{
		"Linux":       {fstest.MapFS{"sys/kernel/osrelease": {Data: []byte("6.8.0-generic\n")}}, true},
		"WSL":         {fstest.MapFS{"sys/kernel/osrelease": {Data: []byte("5.15.153.1-microsoft-standard-WSL2\n")}}, false},
		"a container": {fstest.MapFS{"sys/kernel/overflowuid": {Data: []byte(strconv.Itoa(os.Geteuid()) + "\n")}, "self/uid_map": {Data: []byte("0 1000 1\n")}}, false},
		"nobody":      {fstest.MapFS{"sys/kernel/overflowuid": {Data: []byte(strconv.Itoa(os.Geteuid()) + "\n")}, "self/uid_map": {Data: []byte("         0          0 4294967295\n")}}, true},
	} {
		if err := peersOn(c.proc); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A server with the check refuses each route to another user, and to a
// connection that it can't tell the user of. It asks once for a connection.
func TestOwnUserOnly(t *testing.T) {
	t.Parallel()
	dir, ids := newBoard(t)
	asked := 0
	uid, fails := 1000, error(nil)
	p := &peers{uid: 1000, ask: func(client, server netip.AddrPort) (int, error) { asked++; return uid, fails }}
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
	if err := (&peers{uid: 1000, ask: func(_, _ netip.AddrPort) (int, error) { return 0, nil }}).try([]netip.Addr{netip.MustParseAddr("127.0.0.1")}); err == nil {
		t.Error("a system that names another user for one's own connection is believed")
	}
	if err := (&peers{ask: func(_, _ netip.AddrPort) (int, error) { return 0, errors.New("x") }}).try([]netip.Addr{netip.MustParseAddr("127.0.0.1")}); err == nil {
		t.Error("a system that can't tell is believed")
	}
}

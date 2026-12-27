package httpapi

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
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

// dialAs connects as another user: a socket is of the user that its thread
// has for files when it makes it.
var dialAs = func(uid int) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = syscall.RawSyscall(syscall.SYS_SETFSUID, uintptr(uid), 0, 0)
		defer func() { _, _, _ = syscall.RawSyscall(syscall.SYS_SETFSUID, uintptr(os.Geteuid()), 0, 0) }()
		return new(net.Dialer).DialContext(ctx, network, addr)
	}
}

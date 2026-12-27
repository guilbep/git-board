package httpapi

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"golang.org/x/sys/unix"
)

var dialAs func(uid int) func(ctx context.Context, network, addr string) (net.Conn, error)

// The kernel's own table names this process for its own connection, and none
// once it closed it. Cut anywhere, it tells nothing.
func TestPCBTable(t *testing.T) {
	t.Parallel()
	p, err := ownUser([]netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client, server := netip.MustParseAddrPort(c.LocalAddr().String()), netip.MustParseAddrPort(c.RemoteAddr().String())
	table, err := unix.SysctlRaw("net.inet.tcp.pcblist_n")
	if err != nil {
		t.Fatal(err)
	}
	for n := range len(table) {
		if who, err := pcbPeer(table[:n], client, server); err == nil {
			t.Fatalf("cut at %d of %d bytes: %+v", n, len(table), who)
		}
	}
	_ = c.Close()
	if who, err := p.ask(client, server); err == nil {
		t.Errorf("a closed connection is of %+v", who)
	}
}

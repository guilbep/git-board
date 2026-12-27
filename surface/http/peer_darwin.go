package httpapi

import (
	"net/netip"

	"golang.org/x/sys/unix"
)

// peersKnown says why this system can't tell who makes a connection: on
// macOS the try at the start does.
func peersKnown() error { return nil }

// peerOf is who made the connection from client to server, by the kernel's
// table of TCP connections, the one that netstat reads.
func peerOf(client, server netip.AddrPort) (peer, error) {
	var table []byte
	var err error
	for range 3 { // it can grow between the question of its size and the read
		if table, err = unix.SysctlRaw("net.inet.tcp.pcblist_n"); err != unix.ENOMEM {
			break
		}
	}
	if err != nil {
		return peer{}, err
	}
	return pcbPeer(table, client, server)
}

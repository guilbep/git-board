package httpapi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
)

// macOS's table of TCP connections, net.inet.tcp.pcblist_n, as Apple's
// sources write it (xnu: get_pcblist_n in bsd/netinet/in_pcblist.c) and
// netstat reads it (network_cmds: netstat.tproj/inet.c). It is no promise of
// Apple's: the lengths below are those of macOS 10.15 to 26, and with another
// one nothing is told.
//
// A header, then six records for each connection, each with its length and its
// kind first and padded to 8 bytes, then the header again. The structures are
// packed to 4 bytes (#pragma pack(4)).
const (
	pcbHeader = 24 // struct xinpgen

	// struct xinpcb_n: the addresses
	pcbAddrs       = 0x10 // XSO_INPCB
	pcbAddrsLen    = 104
	pcbForeignPort = 16
	pcbLocalPort   = 18
	pcbVersion     = 44 // inp_vflag
	pcbForeign     = 48 // 16 bytes: an IPv4 address is the last 4
	pcbLocal       = 64

	// struct xsocket_n: the socket. One that no program has is all zero, its
	// user too; so is the user of a connection that a program's own network
	// code made
	pcbSocket       = 0x01 // XSO_SOCKET
	pcbSocketLen    = 104
	pcbSocketLenOld = 76 // before macOS 13
	pcbSocketID     = 8
	pcbSocketState  = 26
	pcbSocketUser   = 64
	pcbSocketPID    = 68

	// struct xtcpcb_n: the state
	pcbTCP      = 0x20 // XSO_TCPCB
	pcbTCPLen   = 204
	pcbTCPState = 36

	pcbIPv4, pcbIPv6             = 0x1, 0x2 // INP_IPV4, INP_IPV6
	socketNoFile, socketLinked   = 0x1, 0x2 // SS_NOFDREF, SS_ISCONNECTED
	tcpEstablished, tcpLastState = 4, 10
)

var errPCB = errors.New("the system's table of connections is not as git-board knows it")

// pcbPeer is who made the connection from client to server, as the table says.
// The connection must be live, of a socket that a program holds.
func pcbPeer(table []byte, client, server netip.AddrPort) (peer, error) {
	u32 := func(rec []byte, at int) uint32 { return binary.NativeEndian.Uint32(rec[at:]) }
	if len(table) < pcbHeader || u32(table, 0) != pcbHeader {
		return peer{}, errPCB
	}
	var found *peer
	var addrs, socket []byte
	why := errNoRow
	for rest := table[pcbHeader:]; ; {
		if len(rest) < 8 {
			return peer{}, errPCB // it ends with a header
		}
		n := uint64(u32(rest, 0))
		if n == pcbHeader {
			if len(rest) != pcbHeader {
				return peer{}, errPCB
			}
			break
		}
		padded := (n + 7) &^ 7
		if n < 8 || padded > uint64(len(rest)) {
			return peer{}, errPCB
		}
		rec := rest[:n]
		rest = rest[padded:]
		switch u32(rec, 4) {
		case pcbAddrs:
			if n != pcbAddrsLen || addrs != nil {
				return peer{}, errPCB
			}
			addrs = rec
		case pcbSocket:
			if n != pcbSocketLen && n != pcbSocketLenOld || socket != nil {
				return peer{}, errPCB
			}
			socket = rec
		case pcbTCP:
			if n != pcbTCPLen || addrs == nil || socket == nil || u32(rec, pcbTCPState) > tcpLastState {
				return peer{}, errPCB
			}
			a, s := addrs, socket
			addrs, socket = nil, nil
			if pcbAddr(a, pcbLocal, pcbLocalPort) != unmapped(client) || pcbAddr(a, pcbForeign, pcbForeignPort) != unmapped(server) {
				continue
			}
			state := binary.NativeEndian.Uint16(s[pcbSocketState:])
			switch {
			case binary.NativeEndian.Uint64(s[pcbSocketID:]) == 0 || u32(s, pcbSocketPID) == 0:
				why = errors.New("the system does not say whose it is")
				continue
			case u32(rec, pcbTCPState) != tcpEstablished || state&socketNoFile != 0 || state&socketLinked == 0:
				why = errClosed
				continue
			}
			who := peer{uid: int(u32(s, pcbSocketUser)), pid: int(u32(s, pcbSocketPID))}
			if found != nil && found.uid != who.uid {
				return peer{}, fmt.Errorf("the system lists it twice, for users %d and %d", found.uid, who.uid)
			}
			found = &who
		}
	}
	if found == nil {
		return peer{}, why
	}
	return *found, nil
}

// pcbAddr is an address of a record and its port; the zero one for a socket
// of neither IPv4 nor IPv6.
func pcbAddr(rec []byte, at, port int) netip.AddrPort {
	var ip netip.Addr
	switch v := rec[pcbVersion]; {
	case v&pcbIPv4 != 0:
		ip = netip.AddrFrom4([4]byte(rec[at+12 : at+16]))
	case v&pcbIPv6 != 0:
		ip = netip.AddrFrom16([16]byte(rec[at : at+16])).Unmap()
	}
	return netip.AddrPortFrom(ip, binary.BigEndian.Uint16(rec[port:]))
}

func unmapped(at netip.AddrPort) netip.AddrPort {
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}

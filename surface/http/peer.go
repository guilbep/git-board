package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

// Who a board on localhost answers (ADR 0010, section 7): every user of this
// computer reaches its port, and only the one who runs it gets an answer, or
// root, who can do all that they can. Linux and macOS list each connection of
// this computer with the user who made it (peer_linux.go, peer_darwin.go).
//
// The user is the one who opened the connection, whoever holds it now: a
// proxy, or a tunnel, that a user runs counts as that user.

// peers asks who is at the other end of a server's connections.
type peers struct {
	uid int // the server's own
	ask func(client, server netip.AddrPort) (peer, error)
}

// peer is who made a connection.
type peer struct {
	uid int
	pid int // 0: the system doesn't say
}

var (
	errOtherUser = &coded{code: "other-user", status: http.StatusForbidden, err: errors.New("this board answers only the user who started it. " +
		"Run git board as yourself in your own clone. If you started it as another user, or behind a proxy, git board serve --any-user answers every user of this computer")}
	errNoRow  = errors.New("the system does not list this connection")
	errClosed = errors.New("its program closed it")
)

type peerKey struct{}

// conn is http.Server's ConnContext: it asks once for a connection, however
// many requests come on it. Not before the first of them: the server accepts
// the next connection meanwhile.
func (p *peers) conn(ctx context.Context, c net.Conn) context.Context {
	return context.WithValue(ctx, peerKey{}, sync.OnceValue(func() error {
		client, err := netip.ParseAddrPort(c.RemoteAddr().String())
		if err != nil {
			return err
		}
		server, err := netip.ParseAddrPort(c.LocalAddr().String())
		if err != nil {
			return err
		}
		who, err := p.ask(client, server)
		// the list names a connection by its two addresses. While this end of
		// it stands, no other can have had them: the answer is of this one.
		if err == nil && !stands(c) {
			err = errClosed
		}
		if err == nil && who.uid != p.uid && who.uid != 0 {
			err = fmt.Errorf("it is user %d's", who.uid)
		}
		return err
	}))
}

// only answers next to the server's own user. A connection that it can't tell
// the user of is refused.
func (p *peers) only(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, ok := r.Context().Value(peerKey{}).(func() error)
		err := errNoRow
		if ok {
			err = who()
		}
		if err == nil {
			next.ServeHTTP(w, r)
			return
		}
		logOf(r.Context()).LogAttrs(r.Context(), slog.LevelWarn, "refused", slog.String("method", r.Method),
			slog.String("path", r.URL.Path), slog.String("why", "the connection is not of the user who runs this board: "+err.Error()))
		w.Header().Set("Connection", "close")
		if !strings.HasPrefix(r.URL.Path, "/api/") { // a page: a person reads it
			http.Error(w, errOtherUser.Error(), errOtherUser.status)
			return
		}
		writeError(w, r, nil, errOtherUser)
	})
}

// try asks for a connection that this process makes to itself, at each
// address: an error says why the system can't tell who makes one.
func (p *peers) try(ips []netip.Addr) error {
	for _, ip := range ips {
		l, err := net.Listen("tcp", netip.AddrPortFrom(ip, 0).String())
		if err != nil {
			return err
		}
		c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
		if err == nil {
			var who peer
			who, err = p.ask(netip.MustParseAddrPort(c.LocalAddr().String()), netip.MustParseAddrPort(c.RemoteAddr().String()))
			if err == nil && (who.uid != p.uid || who.pid != 0 && who.pid != os.Getpid()) {
				err = fmt.Errorf("the system says user %d, process %d for a connection of user %d, process %d", who.uid, who.pid, p.uid, os.Getpid())
			}
			_ = c.Close()
		}
		_ = l.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ownUser is the check for a server that listens at ips, all loopback
// addresses. nil: this system can't tell, and err says why.
func ownUser(ips []netip.Addr) (*peers, error) {
	if err := peersKnown(); err != nil {
		return nil, err
	}
	p := &peers{uid: os.Geteuid(), ask: func(client, server netip.AddrPort) (who peer, err error) {
		for try := range 3 { // a long list that changes while it is read can miss a row
			time.Sleep(time.Duration(try) * 2 * time.Millisecond)
			if who, err = peerOf(client, server); !errors.Is(err, errNoRow) {
				break
			}
		}
		return who, err
	}}
	if err := p.try(ips); err != nil {
		return nil, err
	}
	return p, nil
}

// stands says that a connection is open at both ends still, as the system
// says it.
func stands(c net.Conn) bool {
	t, ok := c.(*net.TCPConn)
	if !ok {
		return false
	}
	raw, err := t.SyscallConn()
	if err != nil {
		return false
	}
	open := false
	err = raw.Control(func(fd uintptr) { open = established(int(fd)) })
	return err == nil && open
}

// loopbackOf are the addresses of ls; nil when one is no loopback address.
func loopbackOf(ls []net.Listener) []netip.Addr {
	var ips []netip.Addr
	for _, l := range ls {
		at, err := netip.ParseAddrPort(l.Addr().String())
		if err != nil || !at.Addr().Unmap().IsLoopback() {
			return nil
		}
		ips = append(ips, at.Addr())
	}
	return ips
}

// notChecked says, in words, that every user of this computer reaches a
// board, and why.
func notChecked(log *slog.Logger, what string, err error) {
	level := slog.LevelWarn
	if errors.Is(err, errOtherSystem) { // the guide says it: nothing went wrong
		level = slog.LevelInfo
	}
	log.Log(context.Background(), level, "every user of this computer can read and write "+what+": git-board can't tell here who connects", "why", err.Error())
}

var errOtherSystem = errors.New("this is done on Linux and macOS only")

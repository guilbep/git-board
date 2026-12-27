package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Who a board on localhost answers (ADR 0010, section 7): every user of this
// computer reaches its port, and only the one who runs it gets an answer, or
// root, who can do all that they can. The system knows which user made a
// connection: Linux lists each one of this computer in /proc/net/tcp.
//
// The user is the one who opened the connection, whoever holds it now: a
// proxy, or a tunnel, that a user runs counts as that user.

// peers asks who is at the other end of a server's connections.
type peers struct {
	uid int // the server's own
	ask func(client, server netip.AddrPort) (uid int, err error)
}

var (
	errOtherUser = &coded{code: "other-user", status: http.StatusForbidden, err: errors.New("this board answers only the user who started it. " +
		"Run git board as yourself in your own clone. If you started it as another user, or behind a proxy, git board serve --any-user answers every user of this computer")}
	errNoRow = errors.New("the system does not list this connection")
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
		uid, err := p.ask(client, server)
		if err == nil && uid != p.uid && uid != 0 {
			err = fmt.Errorf("it is user %d's", uid)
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
			var uid int
			uid, err = p.ask(netip.MustParseAddrPort(c.LocalAddr().String()), netip.MustParseAddrPort(c.RemoteAddr().String()))
			if err == nil && uid != p.uid {
				err = fmt.Errorf("the system says user %d for a connection of user %d", uid, p.uid)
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
	if err := peersKnown(os.DirFS("/proc")); err != nil {
		return nil, err
	}
	p := &peers{uid: os.Geteuid(), ask: func(client, server netip.AddrPort) (int, error) { return procUser("/proc/net", client, server) }}
	if err := p.try(ips); err != nil {
		return nil, err
	}
	return p, nil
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

var errOtherSystem = errors.New("this is done on Linux only")

// peersOn is peersKnown on Linux, where proc is /proc.
func peersOn(proc fs.FS) error {
	// WSL lets Windows' programs connect as if from here, and lists none
	release, _ := fs.ReadFile(proc, "sys/kernel/osrelease")
	if strings.Contains(strings.ToLower(string(release)), "microsoft") {
		return errors.New("this is Linux inside Windows (WSL), whose programs are not listed")
	}
	// in a user namespace, each user that it has no number for is shown as
	// the overflow one: a server with that number can't tell itself from them
	overflow, _ := fs.ReadFile(proc, "sys/kernel/overflowuid")
	if strings.TrimSpace(string(overflow)) == strconv.Itoa(os.Geteuid()) {
		all, _ := fs.ReadFile(proc, "self/uid_map")
		if strings.Join(strings.Fields(string(all)), " ") != "0 0 4294967295" {
			return errors.New("this container shows other users with the number of this one")
		}
	}
	return nil
}

// procUser is the user who made the connection from client to server, both on
// this computer, as dir's tcp and tcp6 list it (/proc/net). Its row must be of
// a live socket: one that its program closed is listed as root's.
func procUser(dir string, client, server netip.AddrPort) (int, error) {
	err := errNoRow
	for try := range 3 { // a long list that changes while it is read can miss a row
		time.Sleep(time.Duration(try) * 2 * time.Millisecond)
		// an IPv4 connection of an IPv6 socket is in tcp6
		for _, t := range []struct {
			file string
			six  bool
		}{{"tcp", false}, {"tcp6", true}} {
			if !t.six && !client.Addr().Unmap().Is4() {
				continue
			}
			uid, found, e := procRow(filepath.Join(dir, t.file), procAddr(client, t.six)+" "+procAddr(server, t.six))
			switch {
			case found:
				return uid, e
			case e != nil && !errors.Is(e, fs.ErrNotExist): // no IPv6 here: no tcp6
				err = e
			}
		}
	}
	return 0, err
}

// procRow is the user of the row whose two addresses are pair.
func procRow(file, pair string) (uid int, found bool, err error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, false, err
	}
	defer f.Close()
	want := []byte(" " + pair + " ")
	rows := bufio.NewScanner(bufio.NewReaderSize(f, 64<<10))
	for rows.Scan() {
		if !bytes.Contains(rows.Bytes(), want) {
			continue
		}
		// sl local remote state queues timer retransmits uid timeout inode
		row := strings.Fields(rows.Text())
		if len(row) < 10 {
			return 0, true, errors.New("a row of " + file + " that can't be read")
		}
		if row[3] != "01" || row[9] == "0" {
			return 0, true, errors.New("it is closed")
		}
		uid, err := strconv.Atoi(row[7])
		return uid, true, err
	}
	return 0, false, rows.Err()
}

// procAddr is an address as the kernel writes it there: each four bytes as a
// number of this machine, in hex, then the port.
func procAddr(at netip.AddrPort, six bool) string {
	b := at.Addr().Unmap().AsSlice()
	if six {
		all := at.Addr().As16()
		b = all[:]
	}
	var out strings.Builder
	for i := 0; i < len(b); i += 4 {
		fmt.Fprintf(&out, "%08X", binary.NativeEndian.Uint32(b[i:]))
	}
	return fmt.Sprintf("%s:%04X", &out, at.Port())
}

package httpapi

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// peersKnown says why this system can't tell who makes a connection, nil
// when it may.
func peersKnown() error { return peersOn(os.DirFS("/proc")) }

// peerOf is who made the connection from client to server.
func peerOf(client, server netip.AddrPort) (peer, error) {
	uid, err := procUser("/proc/net", client, server)
	return peer{uid: uid}, err
}

// established says that this end of a connection is open, and that the other
// has closed neither way.
func established(fd int) bool {
	at, err := unix.GetsockoptTCPInfo(fd, unix.IPPROTO_TCP, unix.TCP_INFO)
	return err == nil && at.State == unix.BPF_TCP_ESTABLISHED
}

// peersOn is peersKnown, where proc is /proc.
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
	if client.Addr().Unmap().Is4() {
		uid, err := procRow(filepath.Join(dir, "tcp"), procAddr(client, false)+" "+procAddr(server, false))
		if !errors.Is(err, errNoRow) {
			return uid, err
		}
	}
	// an IPv4 connection of an IPv6 socket is here too
	uid, err := procRow(filepath.Join(dir, "tcp6"), procAddr(client, true)+" "+procAddr(server, true))
	if errors.Is(err, fs.ErrNotExist) { // no IPv6 here
		err = errNoRow
	}
	return uid, err
}

// procRow is the user of the row whose two addresses are pair.
func procRow(file, pair string) (int, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, err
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
			return 0, errors.New("a row of " + file + " that can't be read")
		}
		if row[3] != "01" || row[9] == "0" {
			return 0, errClosed
		}
		return strconv.Atoi(row[7])
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return 0, errNoRow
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

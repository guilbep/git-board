package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
	bsync "github.com/guilbep/git-board/sync"
)

// What a person read in home (docs/plans/257-home.md, 17): one file for all
// the repositories, beside their settings, never in a clone and never on a
// forge. The inbox of each board on this computer reads it too. Each line is
// one act of reading, added at the end under a lock: two processes that
// write at once lose nothing.

// SeenMark is an issue read. A board's events have ids for good. The copy
// of a forge gets new ones when it is made again: there the address and
// what each event is count too.
type SeenMark struct {
	At      int64    `json:"at"` // when it was read
	By      string   `json:"by"` // SeenBy
	Issue   string   `json:"issue"`
	Events  []string `json:"events"`
	Until   int64    `json:"until"` // the latest event's time
	Address string   `json:"address,omitempty"`
	Same    []string `json:"same,omitempty"` // the events' keys (issues.EventKeys)
}

// SeenBy names who read: two people, or a person and an agent, can share
// one account of the computer. A person's id is of their board; a copy has
// its people anew each time, so their login. "" is no one.
func SeenBy(me issues.InboxMe, copied bool) string {
	if me.ID != "" && !copied {
		return me.ID
	}
	if me.Login == "" {
		return ""
	}
	return "@" + strings.ToLower(me.Login)
}

// Seen is what was read in home, by who read it.
type Seen map[string]issues.Marks

// Of is what one of them read.
func (s Seen) Of(by string) issues.Marks { return s[by] }

// counts says that a mark can still name an event that the inbox shows: of
// its 14 days, or later than its reading, from a computer whose clock is ahead.
func (m SeenMark) counts(now time.Time) bool { return max(m.At, m.Until) >= now.Add(-seenFor).Unix() }

// seenFor is how long a mark counts: what was read before is older than
// the inbox looks back.
const seenFor = issues.Window + 24*time.Hour

// seenSize is the file's size from which the marks that no longer count
// are taken out.
const seenSize = 1 << 20

func seenPath() (string, error) {
	p := GlobalPath()
	if p == "" {
		return "", fmt.Errorf("no home folder to keep what you have read")
	}
	return filepath.Join(filepath.Dir(p), "seen.jsonl"), nil
}

// SeenStamp names the file's state.
func SeenStamp() string {
	p, err := seenPath()
	if err != nil {
		return "none"
	}
	st, err := os.Stat(p)
	if err != nil {
		return "none"
	}
	return fmt.Sprintf("%d %d", st.Size(), st.ModTime().UnixNano())
}

// ReadSeen is what was read in home. A line that doesn't read is left
// aside: its issue is new once more.
func ReadSeen() Seen {
	p, err := seenPath()
	if err != nil {
		return nil
	}
	return readSeen(p, time.Now())
}

func readSeen(p string, now time.Time) Seen {
	out := Seen{}
	data, _ := seenFile(p) // none yet, or none that reads
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) != nil || m.By == "" || !m.counts(now) {
			continue
		}
		of, ok := out[m.By]
		if !ok {
			of = issues.Marks{Events: map[string][]string{}, Same: map[string][]string{}}
			out[m.By] = of
		}
		of.Events[m.Issue] = append(of.Events[m.Issue], m.Events...)
		if m.Address != "" {
			k := strings.ToLower(m.Address)
			of.Same[k] = append(of.Same[k], m.Same...)
		}
	}
	return out
}

// seenFile is the file's text; none is no error. A pipe in its place would
// hold every inbox: only a plain file is opened.
func seenFile(p string) ([]byte, error) {
	st, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", p)
	}
	return os.ReadFile(p)
}

// AddSeen notes that issues were read, now.
func AddSeen(ctx context.Context, marks []SeenMark) error {
	if len(marks) == 0 {
		return nil
	}
	p, err := seenPath()
	if err != nil {
		return err
	}
	return addSeen(ctx, p, marks, time.Now(), seenSize)
}

func addSeen(ctx context.Context, p string, marks []SeenMark, now time.Time, size int64) error {
	var lines bytes.Buffer
	for _, m := range marks {
		m.At = now.Unix()
		data, err := json.Marshal(m)
		if err != nil {
			return err
		}
		lines.Write(append(data, '\n'))
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	release, err := bsync.HoldFile(ctx, p+".lock") // a line added while another trims would be lost
	if err != nil {
		return err
	}
	defer release()
	data, err := seenFile(p)
	if err != nil {
		return err
	}
	if int64(len(data)) > size {
		if data, err = trimSeen(p, data, now); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0o600); err != nil { // one made by hand
		return err
	}
	add := lines.Bytes()
	if len(data) > 0 && data[len(data)-1] != '\n' { // a line cut short spoils no other
		add = append([]byte{'\n'}, add...)
	}
	if _, err := f.Write(add); err != nil {
		return err
	}
	return f.Close()
}

// trimSeen takes out the marks that no longer count, once they are half of
// the file: one full of those that do is not written again for each mark.
// It answers what the file has then. The lock is held.
func trimSeen(p string, data []byte, now time.Time) ([]byte, error) {
	var keep []byte
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) == nil && m.By != "" && m.counts(now) {
			keep = append(bytes.TrimSuffix(append(keep, line...), []byte{'\n'}), '\n')
		}
	}
	if len(keep) > len(data)/2 {
		return data, nil
	}
	f, err := os.CreateTemp(filepath.Dir(p), "seen-*.tmp") // 0600
	if err != nil {
		return nil, err
	}
	_, err = f.Write(keep)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return nil, err
	}
	return keep, nil
}

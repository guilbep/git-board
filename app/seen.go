package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
// of a forge gets new ones when it is built again: there the address and
// the time of the last event count.
type SeenMark struct {
	At      int64    `json:"at"` // when it was read
	Issue   string   `json:"issue,omitempty"`
	Events  []string `json:"events,omitempty"`
	Address string   `json:"address,omitempty"`
	Until   int64    `json:"until,omitempty"` // the last event's time
}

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
func ReadSeen() issues.Marks {
	p, err := seenPath()
	if err != nil {
		p = "" // reads as no file
	}
	return readSeen(p, time.Now())
}

func readSeen(p string, now time.Time) issues.Marks {
	out := issues.Marks{Events: map[string][]string{}, Until: map[string]int64{}}
	data, _ := os.ReadFile(p) // none yet
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) != nil || !m.counts(now) {
			continue
		}
		if m.Issue != "" {
			out.Events[m.Issue] = append(out.Events[m.Issue], m.Events...)
		}
		if m.Address != "" {
			k := strings.ToLower(m.Address)
			out.Until[k] = max(out.Until[k], m.Until)
		}
	}
	return out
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
	if st, err := os.Stat(p); err == nil && st.Size() > size {
		if err := trimSeen(p, now); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(lines.Bytes()) // one write: whole lines
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// trimSeen takes out the marks that no longer count. The lock is held.
func trimSeen(p string, now time.Time) error {
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var keep []byte
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) == nil && m.counts(now) {
			keep = append(keep, line...)
		}
	}
	tmp := p + ".new"
	if err := os.WriteFile(tmp, keep, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

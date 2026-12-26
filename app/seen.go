package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues"
)

// What a person read in home (docs/plans/257-home.md, 17): one file for all
// the repositories, beside their settings, never in a clone and never on a
// forge. The inbox of each board on this computer reads it too. Each line is
// one act of reading, added at the end: two processes that write at once
// lose nothing, without a lock.

// SeenMark is an issue read. A board's events have ids for good. The copy
// of a forge gets new ones when it is built again: there the address and
// the time of the last event count.
type SeenMark struct {
	At      int64    `json:"at"` // when it was read
	Issue   string   `json:"issue,omitempty"`
	Events  []string `json:"events,omitempty"`
	Address string   `json:"address,omitempty"`
	Until   int64    `json:"until,omitempty"`
}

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
	out := issues.Marks{Events: map[string][]string{}, Until: map[string]int64{}}
	p, err := seenPath()
	if err != nil {
		return out
	}
	data, _ := os.ReadFile(p) // none yet
	since := time.Now().Add(-seenFor).Unix()
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) != nil || m.At < since {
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
func AddSeen(marks []SeenMark) error {
	if len(marks) == 0 {
		return nil
	}
	p, err := seenPath()
	if err != nil {
		return err
	}
	now := time.Now()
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
	if st, err := os.Stat(p); err == nil && st.Size() > seenSize {
		if err := trimSeen(p, now.Add(-seenFor).Unix()); err != nil {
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

// trimSeen takes out the marks older than since.
// ponytail: a mark that another process adds in this instant is lost, and
// its issue shows once more; a lock when that shows.
func trimSeen(p string, since int64) error {
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var keep []byte
	for line := range bytes.Lines(data) {
		var m SeenMark
		if json.Unmarshal(line, &m) == nil && m.At >= since {
			keep = append(keep, line...)
		}
	}
	tmp := fmt.Sprintf("%s.%d", p, os.Getpid())
	if err := os.WriteFile(tmp, keep, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

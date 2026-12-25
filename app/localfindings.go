package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The security findings kept beside the board, not in it
// (docs/plans/121-say-what-a-send-writes.md, decision 5): no push, no
// sync and no export reads them. Their text never goes into an error, a
// log or a trace.

// findingEntry is a finding, an answer to one, or a look: what the comment
// it may become has, with an id of the same form. Meta is free: a key the
// cycle does not know is kept.
type findingEntry struct {
	ID     string            `json:"id"`
	Author kernel.ID         `json:"author"`
	Time   time.Time         `json:"time"`
	Body   string            `json:"body"`
	Meta   map[string]string `json:"meta"`
}

// errFindings is entries that do not read: which place, and why.
type errFindings struct{ error }

func (e errFindings) Unwrap() error { return e.error }

// findingStore is a place that keeps entries, by issue (its whole id).
type findingStore interface {
	// Read is the issue's entries, in the order added; none when it has
	// none. What does not read is an errFindings, never none: the merge would go
	// on without its findings.
	Read(ctx context.Context, issue string) ([]findingEntry, error)
	// Add adds entries, all or none; one whose id is there already is not
	// added again.
	Add(ctx context.Context, issue string, entries ...findingEntry) error
	// Take takes entries out, by id.
	Take(ctx context.Context, issue string, ids ...string) error
	// Stamps are each issue's that has entries: one moves when they do.
	Stamps(ctx context.Context) (map[string]string, error)
	// Where says to a person where the issue's entries are.
	Where(issue string) string
}

// hereFindings is this clone's place: one folder beside the board, the
// same for every worktree and every datastore of the clone.
func (b *Board) hereFindings() findingStore {
	return findingFiles{dir: filepath.Join(b.Kernel.Store().Folder(), "security")}
}

var (
	wholeIssue = regexp.MustCompile(`^[0-9a-f]{40}$`)
	entryID    = regexp.MustCompile(`^[0-9a-f]{40}:[0-9]+$`)
)

// newEntryID is a random id with a comment's form.
func newEntryID() string {
	var b [20]byte
	_, _ = rand.Read(b[:]) // never fails (crypto/rand)
	return hex.EncodeToString(b[:]) + ":0"
}

// isFinding says the entry is a finding, not an answer or a look.
func (e findingEntry) isFinding() bool { return e.Meta["security:severity"] != "" }

// valid says the cycle reads the entry: one it would leave aside is a
// broken place, not a finding less.
func (e findingEntry) valid() bool {
	m := e.Meta
	return entryID.MatchString(e.ID) && e.Author != "" && !e.Time.IsZero() &&
		(m["security:look"] != "" ||
			slices.Contains(cycle.Severities, m["security:severity"]) ||
			m["security:of"] != "" && slices.Contains(cycle.Settled, m["security:state"]))
}

// mergeEntries is had, then those of add whose id is not there yet.
func mergeEntries(had, add []findingEntry) []findingEntry {
	seen := make(map[string]bool, len(had)+len(add))
	for _, e := range had {
		seen[e.ID] = true
	}
	for _, e := range add {
		if !seen[e.ID] {
			seen[e.ID] = true
			had = append(had, e)
		}
	}
	return had
}

// findingFiles keeps the entries in one file for each issue,
// <issue id>.json. In the git directory no git command sends it: no push,
// no mirror, no bundle.
type findingFiles struct{ dir string }

func (s findingFiles) Where(issue string) string { return filepath.Join(s.dir, issue+".json") }

func (s findingFiles) Read(_ context.Context, issue string) ([]findingEntry, error) {
	if !wholeIssue.MatchString(issue) {
		return nil, fmt.Errorf("issue %q: not a whole id", issue)
	}
	path := s.Where(issue)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errFindings{fmt.Errorf("reading the security findings of this clone: %w", err)}
	}
	var out []findingEntry
	// an empty list is broken too: the last entry taken out removes the file
	if json.Unmarshal(data, &out) != nil || len(out) == 0 || slices.ContainsFunc(out, func(e findingEntry) bool { return !e.valid() }) {
		return nil, errFindings{fmt.Errorf("the security findings in %s do not read: repair the file, or move it away to go on without them", path)}
	}
	return out, nil
}

func (s findingFiles) Add(ctx context.Context, issue string, entries ...findingEntry) error {
	if slices.ContainsFunc(entries, func(e findingEntry) bool { return !e.valid() }) {
		return errors.New("a security entry the cycle does not read is not kept")
	}
	return s.change(ctx, issue, func(had []findingEntry) []findingEntry { return mergeEntries(had, entries) })
}

func (s findingFiles) Take(ctx context.Context, issue string, ids ...string) error {
	return s.change(ctx, issue, func(had []findingEntry) []findingEntry {
		return slices.DeleteFunc(had, func(e findingEntry) bool { return slices.Contains(ids, e.ID) })
	})
}

// change reads the issue's entries, changes them and writes them, as the
// only writer of the folder: a crash leaves the old file or the new one.
func (s findingFiles) change(ctx context.Context, issue string, change func([]findingEntry) []findingEntry) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(s.dir, 0o700); err != nil { // a folder something else made
		return err
	}
	release, err := bsync.HoldFile(ctx, filepath.Join(s.dir, "lock"))
	if err != nil {
		return err
	}
	defer release()
	// what a crash left: under the lock, no writer is at work
	left, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	for _, p := range left {
		_ = os.Remove(p)
	}
	had, err := s.Read(ctx, issue)
	if err != nil {
		return err
	}
	path, now := s.Where(issue), change(had)
	if len(now) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(now, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, "*.tmp") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Stamps are the files' sizes, times and rights.
func (s findingFiles) Stamps(context.Context) (map[string]string, error) {
	des, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	out := map[string]string{}
	for _, de := range des {
		id, ok := strings.CutSuffix(de.Name(), ".json")
		if !ok || !wholeIssue.MatchString(id) {
			continue
		}
		st, ierr := de.Info()
		if errors.Is(ierr, fs.ErrNotExist) { // taken out meanwhile
			continue
		}
		if ierr != nil {
			err = ierr
			break
		}
		out[id] = fmt.Sprintf("%d %d %o", st.Size(), st.ModTime().UnixNano(), st.Mode())
	}
	if err != nil {
		return nil, fmt.Errorf("reading the security findings of this clone: %w", err)
	}
	return out, nil
}

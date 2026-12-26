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
	"runtime"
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
	return b.securityFolder()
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
			m["security:of"] != "" && (m["security:still"] != "" || slices.Contains(cycle.Settled, m["security:state"])))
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
type findingFiles struct {
	dir string
	// readOnly refuses a write, and leaves the rights of the files as they
	// are: a board opened to be read (Reader)
	readOnly bool
}

func (s findingFiles) Where(issue string) string { return filepath.Join(s.dir, issue+".json") }

// maxFindings is how large an issue's file may be: far more than a scan's
// whole report.
const maxFindings = 32 << 20

// there says the folder is there, a real one that only this user reads. A
// link in its place is an error, dangling or not: what it points at is
// another place, and a missing one would read as no findings.
func (s findingFiles) there() (bool, error) {
	st, err := os.Lstat(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		err = private(s.dir, st, true, s.readOnly)
	}
	if err != nil {
		return false, errFindings{fmt.Errorf("reading the security findings of this clone: %w", err)}
	}
	return true, nil
}

// private refuses what is no plain file, or folder, and takes the rights
// others have on it, unless readOnly: a file copied or restored by hand has
// some.
func private(path string, st fs.FileInfo, dir, readOnly bool) error {
	kind, want := "file", fs.FileMode(0o600)
	ok := st.Mode().IsRegular()
	if dir {
		kind, want, ok = "folder", 0o700, st.IsDir()
	}
	switch {
	case !ok:
		return fmt.Errorf("%s is no plain %s", path, kind)
	case !readOnly && runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0:
		if err := os.Chmod(path, want); err != nil {
			return fmt.Errorf("others on this machine can read %s: %w", path, err)
		}
	}
	return nil
}

func (s findingFiles) Read(_ context.Context, issue string) ([]findingEntry, error) {
	if !wholeIssue.MatchString(issue) {
		return nil, fmt.Errorf("issue %q: not a whole id", issue)
	}
	path := s.Where(issue)
	there, err := s.there()
	if !there {
		return nil, err
	}
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = private(path, st, false, s.readOnly)
	}
	if err == nil && st.Size() > maxFindings {
		err = fmt.Errorf("%s has %d MB, more than the %d MB git-board reads", path, st.Size()>>20, maxFindings>>20)
	}
	var data []byte
	if err == nil {
		data, err = os.ReadFile(path)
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

// hold makes the folder and is its only writer until release.
func (s findingFiles) hold(ctx context.Context) (release func(), err error) {
	if s.readOnly {
		return nil, ErrReadOnly
	}
	if there, err := s.there(); err != nil {
		return nil, err
	} else if !there {
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			return nil, err
		}
	}
	if release, err = bsync.HoldFile(ctx, filepath.Join(s.dir, "lock")); err != nil {
		return nil, err
	}
	// what a crash left: under the lock, no writer is at work
	left, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	for _, p := range left {
		_ = os.Remove(p)
	}
	return release, nil
}

// securityFolder is the clone's folder of them, which has the key of an
// import's hashes too (scanKey).
func (b *Board) securityFolder() findingFiles {
	return findingFiles{dir: filepath.Join(b.folder, "security"), readOnly: b.readOnly}
}

// change reads the issue's entries, changes them and writes them, as the
// only writer of the folder.
func (s findingFiles) change(ctx context.Context, issue string, change func([]findingEntry) []findingEntry) error {
	release, err := s.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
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
	if len(data) >= maxFindings {
		return fmt.Errorf("%s would have more than the %d MB git-board reads", path, maxFindings>>20)
	}
	return s.put(path, append(data, '\n'))
}

// put writes a file of the folder, which is held: a crash leaves the old
// one or the new one.
func (s findingFiles) put(path string, data []byte) error {
	f, err := os.CreateTemp(s.dir, "*.tmp") // 0600
	if err != nil {
		return err
	}
	_, err = f.Write(data)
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
		return err
	}
	// the rename itself, on the disk; Windows opens no folder for that
	if d, err := os.Open(s.dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// Stamps are the files' sizes, times and rights.
func (s findingFiles) Stamps(context.Context) (map[string]string, error) {
	if there, err := s.there(); !there {
		return nil, err
	}
	des, err := os.ReadDir(s.dir)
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

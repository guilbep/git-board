package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/obs"
)

// Each write moves a ref, and a git process for each takes 2 to 5 ms. After
// a few, as in a sync or an import, one git update-ref stays open and takes
// the next ones, each in a transaction of its own.

const (
	alone    = 2               // the writes that start a git each: a command's
	refsIdle = 5 * time.Second // then the open one ends
)

// samePack is how near two git pack-refs may be to look like one. An open git
// keeps packed-refs in memory, and knows a new one by its date, size and inode:
// two of the same instant can have them equal. It would then take a write on an
// old head, and drop the one between. So the open git is not used near a change
// of that file, and ends after one (TestConformance, loaded while written).
const samePack = 2 * time.Second

// packedAt is when packed-refs last changed; the zero time for none.
func (s *Store) packedAt() time.Time {
	st, err := os.Stat(filepath.Join(s.commonDir, "packed-refs"))
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// refWriter is the git update-ref that stays open.
type refWriter struct {
	mu     sync.Mutex
	writes int  // so far
	never  bool // this git takes one transaction only (before 2.28)
	closed bool

	used   time.Time // the last write through it
	cmd    *exec.Cmd // nil: none is open
	in     io.WriteCloser
	out    *bufio.Reader
	stderr *bytes.Buffer
	timer  *time.Timer
}

// moveRef moves name to next if it is still at prev, as git update-ref does:
// its error says what git said.
func (s *Store) moveRef(ctx context.Context, name, next, prev string) (err error) {
	w := &s.refWriter
	w.mu.Lock()
	defer w.mu.Unlock()
	packed := s.packedAt()
	if !packed.Before(w.used.Add(-samePack)) {
		w.end() // it may answer from the packed-refs of before
	}
	if w.writes++; w.writes <= alone || w.never || w.closed || time.Since(packed) < samePack {
		_, err := s.git(ctx, nil, "update-ref", name, next, prev)
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, end := obs.Start(ctx, "git update-ref")
	defer func() { end(err) }()
	fresh := w.cmd == nil
	if fresh {
		if err := w.open(ctx, s); err != nil {
			return err
		}
	}
	w.timer.Reset(refsIdle)
	w.used = time.Now()
	_, err = fmt.Fprintf(w.in, "start\nupdate %s %s %s\ncommit\n", name, next, prev)
	for _, want := range []string{"start: ok\n", "commit: ok\n"} {
		if err != nil {
			break
		}
		var got string
		if got, err = w.out.ReadString('\n'); err == nil && got != want {
			err = fmt.Errorf("git update-ref answered %q", got)
		}
	}
	if err == nil {
		return nil
	}
	// git ends at a refusal, and says why
	said := w.end()
	old := strings.Contains(said, "unknown command") || strings.Contains(said, "transaction is closed")
	if old || !fresh && said == "" { // too old for this, or gone: killed, or by itself
		w.never = old
		_, err := s.git(ctx, nil, "update-ref", name, next, prev)
		if err == nil {
			return nil
		}
		if refs, e := s.refs(ctx, name); e == nil && refs[name] == next {
			return nil // it was moved before the answer was lost
		}
		return err
	}
	return fmt.Errorf("git update-ref: %w: %s", err, said)
}

func (w *refWriter) open(ctx context.Context, s *Store) error {
	cmd := s.command(context.WithoutCancel(ctx), "update-ref", "--stdin") // it outlives the write
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	w.stderr = &bytes.Buffer{}
	cmd.Stderr = w.stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	w.cmd, w.in, w.out = cmd, in, bufio.NewReader(out)
	w.timer = time.AfterFunc(refsIdle, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.cmd == cmd {
			w.end()
		}
	})
	return nil
}

// end closes the open git, and answers what it said. w.mu is held.
func (w *refWriter) end() string {
	if w.cmd == nil {
		return ""
	}
	w.timer.Stop()
	_ = w.in.Close()
	_, _ = io.Copy(io.Discard, w.out)
	_ = w.cmd.Wait()
	said := strings.TrimSpace(w.stderr.String())
	w.cmd = nil
	return said
}

// close ends it for good.
func (w *refWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	w.end()
}

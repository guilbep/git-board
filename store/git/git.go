// Package git is the git datastore (docs/spec/storage.md): an entity is
// a chain of commits under refs/board/<kind>/<id>, each holding one pack.
//
// It reads refs itself, the loose ones first, then packed-refs, as git
// does, so a listing keeps every ref git moves or packs meanwhile. It
// reads objects through `git cat-file --batch-command`, one process per
// CPU for a bulk load, walking each entity level by level. It writes
// objects in process, as loose objects, and moves refs with `git
// update-ref`, the compare-and-swap (ADR 0002, ADR 0006).
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/kernel/pack"
	"github.com/guilbep/git-board/store"

	"github.com/guilbep/git-board/obs"
)

// Store is a git repository's board.
type Store struct {
	gitDir    string // this worktree's
	commonDir string // every worktree's: refs, objects, the board's folder
	warm      sync.Once
	warmed    chan warmed // a cat-file Warm started, for the next load
	refWriter refWriter
	packed    packedRefs
	idle      chan *walker // cat-files a load is done with, for the next: one process a command, not one a read
	quiet     bool         // Quiet
}

var _ store.Datastore = (*Store)(nil)

// Open opens the board of the repository at dir, or above it, as git
// finds it. A linked worktree reads its main repository's board.
func Open(ctx context.Context, dir string) (*Store, error) {
	if s, ok := find(dir); ok {
		return s, s.supported()
	}
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: not a git repository: %s", dir, strings.TrimSpace(stderr.String()))
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return nil, fmt.Errorf("%s: git rev-parse said %q", dir, out)
	}
	s := &Store{gitDir: lines[0], commonDir: lines[1], warmed: make(chan warmed, 1), idle: make(chan *walker, idleWalkers)}
	return s, s.supported()
}

// OpenGitDir opens the board of the git directory gitDir itself (a bare
// repository's), never one above it.
func OpenGitDir(gitDir string) (*Store, error) {
	abs, err := filepath.Abs(gitDir)
	if err != nil {
		return nil, err
	}
	s, ok := gitDirAt(abs)
	if !ok {
		return nil, fmt.Errorf("%s: not a git directory", gitDir)
	}
	return s, s.supported()
}

// supported refuses a repository whose refs or objects git-board doesn't
// read: SHA-256 objects (storage.md: ids and versions are SHA-1), and
// refs in a reftable (git 2.45+), where Heads, which reads the loose refs
// and packed-refs, would list none of what git writes. Their marks are
// the extensions of the repository's config.
func (s *Store) supported() error {
	data, err := os.ReadFile(filepath.Join(s.commonDir, "config"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	section := ""
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			name, _, _ := strings.Cut(strings.Trim(line, "[]"), " ")
			section = strings.ToLower(strings.TrimSpace(name))
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.ToLower(strings.Trim(strings.TrimSpace(value), `"`))
		switch {
		case section != "extensions":
		case key == "objectformat" && value != "sha1":
			return fmt.Errorf("%s: a SHA-256 repository (extensions.objectFormat = %s): git-board reads SHA-1 repositories only", s.commonDir, value)
		case key == "refstorage" && value != "files":
			return fmt.Errorf("%s: a repository whose refs are in a %s (extensions.refStorage): git-board reads loose refs and packed-refs only; `git refs migrate --ref-format=files` (git 2.46+) converts it", s.commonDir, value)
		}
	}
	return nil
}

// find is the repository holding dir, found as git finds it in the
// common case, without starting git: a .git directory, or a .git file
// naming a worktree's, up from dir. Anything else (GIT_DIR and its
// kind, a bare repository) is git rev-parse's to answer.
func find(dir string) (*Store, bool) {
	for _, env := range []string{"GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM"} {
		if _, set := os.LookupEnv(env); set {
			return nil, false
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, false
	}
	for {
		dot := filepath.Join(dir, ".git")
		fi, err := os.Stat(dot)
		switch {
		case err == nil && fi.IsDir():
			return gitDirAt(dot)
		case err == nil:
			b, err := os.ReadFile(dot)
			gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
			if err != nil || !ok {
				return nil, false
			}
			if !filepath.IsAbs(gd) {
				gd = filepath.Join(dir, gd)
			}
			return gitDirAt(filepath.Clean(gd))
		case !errors.Is(err, fs.ErrNotExist):
			return nil, false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, false
		}
		dir = parent
	}
}

// gitDirAt is the store of a git directory: its common one is itself, or
// what its commondir file names (a linked worktree's).
func gitDirAt(gitDir string) (*Store, bool) {
	if _, err := os.Stat(filepath.Join(gitDir, "HEAD")); err != nil {
		return nil, false
	}
	common := gitDir
	if b, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		common = strings.TrimSpace(string(b))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
		common = filepath.Clean(common)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false
	}
	return &Store{gitDir: gitDir, commonDir: common, warmed: make(chan warmed, 1), idle: make(chan *walker, idleWalkers)}, true
}

// Caps: a version is a commit, which names its packs for good; the
// counter is refs/board/seq.
func (s *Store) Caps() store.Caps { return store.Caps{Pinned: true, Counter: s, Put: s, Remote: s} }

// Folder is <common dir>/board, shared by every worktree.
func (s *Store) Folder() string { return filepath.Join(s.commonDir, "board") }

// Close ends a walker Warm started and no load took, and lets go of what was
// read of packed-refs. The store reads on after it.
func (s *Store) Close() error {
	s.packed.forget()
	s.refWriter.close()
	var errs []error
	select {
	case w := <-s.warmed:
		if w.err == nil {
			errs = append(errs, w.w.close())
		}
	default:
	}
	for {
		select {
		case w := <-s.idle:
			errs = append(errs, w.close())
		default:
			return errors.Join(errs...)
		}
	}
}

// GitDir is this worktree's git directory: its config.
func (s *Store) GitDir() string { return s.gitDir }

func refName(kind, id string) string { return "refs/board/" + kind + "/" + id }

// Heads lists the kinds' entities. The loose refs are read before
// packed-refs: `git pack-refs` writes packed-refs before it removes them,
// so a ref packed meanwhile is in one or the other. A directory is read
// without a stat of each entry: a <ref>.lock renamed over its ref between
// the two would fail it (fbda0b3, which once listed no issue at all).
func (s *Store) Heads(ctx context.Context, kinds ...string) ([]store.Head, error) {
	if c := store.CountsOf(ctx); c != nil {
		c.Listings.Add(1)
	}
	kinds = slices.Sorted(slices.Values(kinds))
	loose := make([]map[string]string, len(kinds))
	for i, kind := range kinds {
		var err error
		if loose[i], err = s.loose(kind); err != nil {
			return nil, err
		}
	}
	packed, err := s.packed.heads(filepath.Join(s.commonDir, "packed-refs"), kinds)
	if err != nil {
		return nil, err
	}
	n := 8
	for i := range kinds {
		n += len(packed[i]) + len(loose[i])
	}
	out := make([]store.Head, 0, n)
	for i, kind := range kinds {
		if len(loose[i]) == 0 {
			out = append(out, packed[i]...)
			continue
		}
		start := len(out)
		for _, h := range packed[i] {
			if _, there := loose[i][h.ID]; !there { // a loose ref wins over its packed copy
				out = append(out, h)
			}
		}
		// a few, after a write: merged in, not sorted with the rest
		var more []store.Head
		for id, v := range loose[i] {
			more = append(more, store.Head{Kind: kind, ID: id, Version: v})
		}
		byID := func(a, b store.Head) int { return strings.Compare(a.ID, b.ID) }
		slices.SortFunc(more, byID)
		out = append(out[:start], merge(out[start:], more, byID)...)
	}
	return out, nil
}

// merge is two sorted lists as one.
func merge[T any](a, b []T, cmp func(T, T) int) []T {
	out := make([]T, 0, len(a)+len(b))
	for len(a) > 0 && len(b) > 0 {
		if cmp(a[0], b[0]) <= 0 {
			out, a = append(out, a[0]), a[1:]
		} else {
			out, b = append(out, b[0]), b[1:]
		}
	}
	return append(append(out, a...), b...)
}

// loose are a kind's loose refs, by id.
func (s *Store) loose(kind string) (map[string]string, error) {
	dir := filepath.Join(s.commonDir, "refs", "board", kind)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		id := e.Name()
		if !store.IsID(id) || e.IsDir() {
			continue // a .lock, a name that isn't an id (storage.md, Refs)
		}
		b, err := os.ReadFile(filepath.Join(dir, id))
		if errors.Is(err, fs.ErrNotExist) { // deleted, or packed: then in packed-refs
			continue
		}
		if err != nil {
			return nil, err
		}
		if h := string(bytes.TrimSpace(b)); isHash(h) { // not a symbolic ref, nor one being written
			out[id] = h
		}
	}
	return out, nil
}

// lines are s's lines, without their line feeds.
func lines(s string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for len(s) > 0 {
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				yield(s)
				return
			}
			if !yield(s[:i]) {
				return
			}
			s = s[i+1:]
		}
	}
}

// seek is where, in a sorted packed-refs, the refs from prefix on start:
// a binary search over its lines, as git reads it. Peeled lines (^) and
// the header sort before any name, so a line it lands on is skipped to
// the next whole record.
func seek(packed, prefix string) int {
	lo, hi := 0, len(packed)
	for lo < hi {
		mid := lo + (hi-lo)/2
		start := strings.LastIndexByte(packed[:mid], '\n') + 1
		end := strings.IndexByte(packed[start:], '\n')
		if end < 0 {
			end = len(packed) - start
		}
		line, next := packed[start:start+end], start+end+1
		if len(line) < 41 || line[40] != ' ' || line[41:] < prefix {
			lo = next
		} else {
			hi = start
		}
	}
	return min(lo, len(packed))
}

// isHash says h is a SHA-1 in lowercase hex: a ref's value, a version.
func isHash(h string) bool { return store.IsID(h) }

// Add writes pack in a commit on prev, then moves the ref there if it is
// still at prev. A pack whose clock isn't 1 + prev's (1 with no prev) is
// refused: a reader would refuse the entity after it.
func (s *Store) Add(ctx context.Context, kind, id string, data []byte, prev string) (string, error) {
	if c := store.CountsOf(ctx); c != nil {
		c.Adds.Add(1)
	}
	if !store.IsID(id) || kind == "" || strings.ContainsAny(kind, "/.") {
		return "", fmt.Errorf("git: bad name %s", refName(kind, id))
	}
	clock, empty, err := pack.Header(data)
	if err != nil {
		return "", fmt.Errorf("git: %s: pack: %w", refName(kind, id), err)
	}
	if empty {
		return "", fmt.Errorf("git: %s: %w", refName(kind, id), pack.ErrEmpty)
	}
	want := uint64(1)
	var parents []string
	if prev != "" {
		if !isHash(prev) {
			return "", fmt.Errorf("git: %s: bad version %q", refName(kind, id), prev)
		}
		head, err := s.node(ctx, prev)
		if err != nil {
			return "", fmt.Errorf("git: %s: %w", refName(kind, id), err)
		}
		want, parents = head.clock+1, []string{prev}
	}
	if clock != want {
		return "", fmt.Errorf("git: %s: a pack of clock %d on one of clock %d", refName(kind, id), clock, want-1)
	}
	commit, err := s.writePack(data, parents)
	if err != nil {
		return "", err
	}
	old := prev
	if old == "" {
		old = zero
	}
	if err := s.updateRef(ctx, refName(kind, id), commit, old); err != nil {
		return "", err
	}
	return commit, nil
}

const zero = "0000000000000000000000000000000000000000"

// node reads one commit and its pack, not its parents: Add's check of
// prev.
func (s *Store) node(ctx context.Context, commit string) (*node, error) {
	w, err := s.startWalker(ctx)
	if err != nil {
		return nil, err
	}
	defer w.close()
	e := &entity{ref: store.Ref{Version: commit}, seen: map[string]bool{}}
	todo := []request{{e: e, kind: reqCommit, oid: commit}}
	for len(todo) > 0 && e.err == nil {
		rq := todo[0]
		if err := w.send(todo[:1]); err != nil {
			return nil, err
		}
		oid, typ, body, err := w.read()
		if err != nil {
			return nil, err
		}
		todo = w.answer(todo[1:], rq, oid, typ, body)
		if rq.kind == reqCommit { // its parents stay unread
			todo = slices.DeleteFunc(todo, func(r request) bool { return r.kind == reqCommit })
		}
	}
	if e.err != nil {
		return nil, e.err
	}
	return e.nodes[0], nil
}

// writePack writes data as a blob, in a tree as "pack", in a commit on
// parents with an empty identity and no message, as v1 writes them
// (storage.md, Commits).
func (s *Store) writePack(data []byte, parents []string) (string, error) {
	blob, err := s.writeObject("blob", data)
	if err != nil {
		return "", err
	}
	raw, _ := hexDecode(blob)
	tree, err := s.writeObject("tree", append([]byte("100644 pack\x00"), raw...))
	if err != nil {
		return "", err
	}
	return s.writeCommit(tree, parents)
}

// writeCommit writes a commit of tree on parents, with an empty identity
// and no message, as v1 writes the board's.
func (s *Store) writeCommit(tree string, parents []string) (string, error) {
	now := time.Now()
	when := fmt.Sprintf("%d %s", now.Unix(), now.Format("-0700"))
	var c bytes.Buffer
	fmt.Fprintf(&c, "tree %s\n", tree)
	for _, p := range parents {
		fmt.Fprintf(&c, "parent %s\n", p)
	}
	fmt.Fprintf(&c, "author  <> %s\ncommitter  <> %s\n\n", when, when)
	return s.writeObject("commit", c.Bytes())
}

// updateRef moves name to next if it is still at prev (zero: absent).
// git's refusal, a moved ref, an existing one, a lock held, is ErrMoved.
func (s *Store) updateRef(ctx context.Context, name, next, prev string) error {
	err := s.moveRef(ctx, name, next, prev)
	for ClearCutOff(err) {
		err = s.moveRef(ctx, name, next, prev)
	}
	if err == nil {
		return nil
	}
	for _, m := range []string{"but expected", "reference already exists", ".lock': File exists", "unable to resolve reference"} {
		if strings.Contains(err.Error(), m) {
			return fmt.Errorf("%w: %s", store.ErrMoved, err)
		}
	}
	return err
}

// git runs git on the repository, in the C locale: updateRef reads its
// refusals by their English text. A cancelled git gets SIGINT, on which it
// removes its lock files; what a killed one left is cleared (cutoff.go).
func (s *Store) git(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	out, err := s.gitOnce(ctx, stdin, args...)
	for ClearCutOff(err) { // a file less each time
		out, err = s.gitOnce(ctx, stdin, args...)
	}
	return out, err
}

func (s *Store) gitOnce(ctx context.Context, stdin []byte, args ...string) (_ []byte, err error) {
	ctx, end := obs.Start(ctx, "git "+args[0])
	defer func() { end(err) }()
	cmd := s.command(ctx, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, plainHeld(strings.TrimSpace(stderr.String())))
	}
	return stdout.Bytes(), nil
}

// Quiet makes git ask for no password, ever: without a login that git knows,
// a fetch or a push fails.
func (s *Store) Quiet() { s.quiet = true }

func (s *Store) command(ctx context.Context, args ...string) *exec.Cmd {
	if c := store.CountsOf(ctx); c != nil {
		c.Processes.Add(1)
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir", s.gitDir}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if s.quiet {
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never")
		if os.Getenv("GIT_SSH_COMMAND") == "" {
			cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
		}
	}
	cmd.Cancel = func() error { return interrupt(cmd.Process) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// Put writes another datastore's packs as commits, clocks and all
// (datastore copy): each clock a level, each commit of a level on every
// commit of the level below, and, when the top level has more than one,
// a merge on them. On an entity git has at prev, the packs it lacks must
// all sort after its head, the first a clock above it: they are chained
// on it. Else git's history would have to be written again, and Put
// refuses. A merge's pack (no operation) whose level below holds one
// commit is also put on a commit under it: a merge keeps two parents.
func (s *Store) Put(ctx context.Context, kind, id string, packs [][]byte, prev string) (string, error) {
	if !store.IsID(id) || kind == "" || strings.ContainsAny(kind, "/.") {
		return "", fmt.Errorf("git: bad name %s", refName(kind, id))
	}
	have := map[string]bool{}
	var base uint64
	if prev != "" {
		err := s.Load(ctx, []store.Ref{{Kind: kind, ID: id, Version: prev}}, func(_ store.Ref, mine [][]byte, err error) error {
			for _, p := range mine {
				have[pack.Hash(p)] = true
				if c, _, err := pack.Header(p); err == nil {
					base = max(base, c)
				}
			}
			return err
		})
		if err != nil {
			return "", err
		}
	}
	levels := map[uint64][][]byte{}
	var top uint64
	for _, p := range packs {
		h := pack.Hash(p)
		if have[h] {
			continue
		}
		have[h] = true
		c, _, err := pack.Header(p)
		if err != nil {
			return "", fmt.Errorf("git: %s: pack %s: %w", refName(kind, id), h, err)
		}
		if c <= base {
			return "", fmt.Errorf("git: %s: pack %s of clock %d is below the head's, %d: git can't take it without writing its history again", refName(kind, id), h, c, base)
		}
		levels[c] = append(levels[c], p)
		top = max(top, c)
	}
	if top == 0 {
		return prev, nil
	}
	var below, older []string // the level below, and every commit under it
	if prev != "" {
		below = []string{prev}
	}
	for c := base + 1; c <= top; c++ {
		if len(levels[c]) == 0 {
			return "", fmt.Errorf("git: %s: no pack of clock %d, below one of %d", refName(kind, id), c, top)
		}
		var level []string
		for _, p := range levels[c] {
			parents := below
			if _, empty, _ := pack.Header(p); empty && len(below) < 2 {
				// A merge whose level below holds one commit: one side
				// wrote more than the other. It joins that commit and
				// one under it, as where it was made: a merge has two
				// parents (storage.md, Clock).
				if len(older) == 0 && prev != "" {
					out, err := s.git(ctx, nil, "rev-parse", prev+"^@")
					if err != nil {
						return "", err
					}
					older = strings.Fields(string(out))
				}
				if len(older) == 0 {
					return "", fmt.Errorf("git: %s: pack %s: %w, and nothing under clock %d to join", refName(kind, id), pack.Hash(p), pack.ErrEmpty, c)
				}
				parents = append(slices.Clone(below), older[0])
			}
			commit, err := s.writePack(p, parents)
			if err != nil {
				return "", err
			}
			level = append(level, commit)
		}
		older = append(slices.Clone(below), older...)
		below = level
	}
	head := below[0]
	if len(below) > 1 {
		var err error
		if head, err = s.writePack(fmt.Appendf(nil, `{"clock":%d,"ops":[]}`, top+1), below); err != nil {
			return "", err
		}
	}
	old := prev
	if old == "" {
		old = zero
	}
	if err := s.updateRef(ctx, refName(kind, id), head, old); err != nil {
		return "", err
	}
	return head, nil
}

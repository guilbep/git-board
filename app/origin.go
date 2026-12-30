package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/guilbep/git-board/domain/issues"
)

// Numbers on git (docs/spec/datastores.md, The counter): origin's
// refs/board/seq hands them out. A pull takes origin's counter, or sends
// this clone's when it is strictly ahead; a push numbers the issues origin
// then has, by pushing the counter on top of the one fetched, not forced:
// a clone that pushed first took those numbers, and this one numbers again.
// As v1's internal/store/numbers.go.

const seqRef = "refs/board/seq"

func seqCopy(remote string) string { return "refs/board-remotes/" + remote + "/seq" }

// ErrNumbersAhead: this clone's counter has numbers the remote hasn't.
var ErrNumbersAhead = errors.New("refs/board/seq has numbers the remote hasn't")

// ref is where a ref is, "" for nowhere.
func (b *Board) ref(ctx context.Context, name string) (string, error) {
	out, err := gitRun(ctx, b.Dir, "for-each-ref", "--format=%(objectname)", name)
	return strings.TrimSpace(out), err
}

// behind says ours is theirs or one of its ancestors: taking theirs then
// drops nothing.
func (b *Board) behind(ctx context.Context, ours, theirs string) bool {
	if ours == "" || ours == theirs {
		return true
	}
	_, err := gitRun(ctx, b.Dir, "merge-base", "--is-ancestor", ours, theirs)
	return err == nil
}

// remoteSeq fetches the remote's counter, and says where it is: "" for
// none.
func (b *Board) remoteSeq(ctx context.Context, remote string) (string, error) {
	x := exchangeOf(ctx)
	if x.knowsSeq(remote) {
		return b.ref(ctx, seqCopy(remote))
	}
	if _, err := gitRun(ctx, b.Dir, "fetch", "--no-write-fetch-head", "--quiet", remote, "+"+seqRef+":"+seqCopy(remote)); err != nil {
		if strings.Contains(err.Error(), "couldn't find remote ref") {
			return "", nil
		}
		return "", fmt.Errorf("fetching the numbers from %s: %w", remote, err)
	}
	x.setSeq(remote, true)
	return b.ref(ctx, seqCopy(remote))
}

// setSeq points this clone's counter at h.
func (b *Board) setSeq(ctx context.Context, h string) error {
	ours, err := b.ref(ctx, seqRef)
	if err != nil || ours == h {
		return err
	}
	if h == "" {
		_, err = gitRun(ctx, b.Dir, "update-ref", "-d", seqRef, ours)
		return err
	}
	_, err = gitRun(ctx, b.Dir, "update-ref", seqRef, h, ours)
	return err
}

// fetchNumbers takes the remote's counter; ErrNumbersAhead when this
// clone's isn't it nor behind it.
func (b *Board) fetchNumbers(ctx context.Context, remote string) error {
	theirs, err := b.remoteSeq(ctx, remote)
	if err != nil || theirs == "" {
		return err
	}
	ours, err := b.ref(ctx, seqRef)
	if err != nil {
		return err
	}
	if !b.behind(ctx, ours, theirs) {
		return fmt.Errorf("%w: git push %s %s first; or, to drop them, git update-ref %s %s",
			ErrNumbersAhead, remote, seqRef, seqRef, seqCopy(remote))
	}
	return b.setSeq(ctx, theirs)
}

// pullNumbers is a pull's step on origin: this clone's counter sent when
// strictly ahead of the remote's, else the remote's taken. It says what
// it sent. With receive it sends nothing: numbers of this clone's that the
// remote hasn't wait for a sync that sends.
func (b *Board) pullNumbers(ctx context.Context, remote string, receive bool) (string, error) {
	if remote != NumbersRemote {
		return "", nil
	}
	theirs, err := b.remoteSeq(ctx, remote)
	if err != nil || theirs == "" {
		return "", err
	}
	ours, err := b.ref(ctx, seqRef)
	if err != nil {
		return "", err
	}
	if ours != "" && ours != theirs && b.behind(ctx, theirs, ours) {
		if receive {
			return "numbers " + remote + " hasn't wait to be sent", nil
		}
		exchangeOf(ctx).setSeq(remote, false)
		if _, err := gitRun(ctx, b.Dir, "push", "--quiet", remote, seqRef+":"+seqRef); err != nil {
			return "", fmt.Errorf("sending the numbers to %s: %w", remote, err)
		}
		return "sent refs/board/seq: numbers " + remote + " hadn't", b.fetchNumbers(ctx, remote)
	}
	return "", b.fetchNumbers(ctx, remote)
}

// pullCheck is Pull's check: a fetch, which merges nothing, what waits
// to be received and sent, and what it would do with the numbers.
func (b *Board) pullCheck(ctx context.Context, remote string, receive bool) (Waiting, string, error) {
	ctx = exchanging(ctx)
	w, err := b.Fetch(ctx, remote)
	if err != nil {
		return w, "", err
	}
	if err := b.switched(ctx); err != nil {
		return w, "", err
	}
	note := w.Words()
	if remote != NumbersRemote {
		return w, note, nil
	}
	theirs, err := b.remoteSeq(ctx, remote)
	if err != nil || theirs == "" {
		return w, note, err
	}
	ours, err := b.ref(ctx, seqRef)
	if err != nil {
		return w, "", err
	}
	if ours != "" && ours != theirs && b.behind(ctx, theirs, ours) {
		seq := "would send refs/board/seq: numbers " + remote + " hasn't"
		if receive {
			seq = "numbers " + remote + " hasn't wait to be sent"
		}
		if note == "" {
			return w, seq, nil
		}
		return w, note + "; " + seq, nil
	}
	return w, note, nil
}

// Words is what waits, in the words the page gives a fetch
// (web/src/ways.ts, remoteWords): "2 issues to send · 1 to receive;
// 1 release record to send · 0 to receive". A kind with nothing waiting
// is left out. Nothing waiting at all is no words, as a check said
// before (the recordings of sync --check).
func (w Waiting) Words() string {
	var parts []string
	for _, k := range []struct {
		a         Ahead
		one, many string
	}{{w.Issues, "issue", "issues"}, {w.People, "person", "people"}, {w.Releases, "release record", "release records"}} {
		if k.a == (Ahead{}) {
			continue
		}
		name := k.many
		if k.a.Send == 1 {
			name = k.one
		}
		parts = append(parts, fmt.Sprintf("%d %s to send · %d to receive", k.a.Send, name, k.a.Receive))
	}
	return strings.Join(parts, "; ")
}

// counterAt is this clone's counter and where it is; ok false for none.
func (b *Board) counterAt(ctx context.Context) (c issues.Counter, at string, ok bool, err error) {
	data, at, err := b.Kernel.Store().Caps().Counter.Count(ctx)
	if err != nil || data == nil {
		return c, at, false, err
	}
	c, err = issues.ParseCounter(data)
	return c, at, err == nil, err
}

// pushCounter commits c on parent ("" for the first) and pushes it. When
// the push fails, the remote's counter says what happened: ours (it
// landed), someone else's (rejected: they took the numbers), or still
// parent (a failure, the counter as it was).
func (b *Board) pushCounter(ctx context.Context, remote string, c issues.Counter, parent string) (rejected bool, err error) {
	commit, err := b.Kernel.Store().Caps().Counter.SetCount(ctx, c.Bytes(), parent)
	if err != nil {
		return false, err
	}
	exchangeOf(ctx).setSeq(remote, false)
	if _, err := gitRun(ctx, b.Dir, "push", "--quiet", remote, seqRef+":"+seqRef); err != nil {
		err = fmt.Errorf("pushing the numbers to %s: %w", remote, err)
		theirs, ferr := b.remoteSeq(ctx, remote)
		switch {
		case ferr != nil:
			return false, errors.Join(err, ferr, b.setSeq(ctx, parent))
		case theirs == commit:
			return false, nil
		case theirs == parent:
			return false, errors.Join(err, b.setSeq(ctx, parent))
		}
		return true, errors.Join(err, b.setSeq(ctx, theirs))
	}
	// what the remote has now, for who asks no remote (Numbers)
	_, err = gitRun(ctx, b.Dir, "update-ref", seqCopy(remote), commit)
	return false, err
}

// numberIssues gives the issues the remote has without a number the next
// ones, oldest first, and says how many; one made here waits for its
// push. A project that doesn't number its issues touches no remote.
func (b *Board) numberIssues(ctx context.Context, remote string) (int, error) {
	if _, _, ok, err := b.counterAt(ctx); !ok {
		return 0, err
	}
	var last error
	for range 5 {
		if err := b.fetchNumbers(ctx, remote); err != nil {
			return 0, err
		}
		n, rejected, err := b.numberOnce(ctx, remote)
		if !rejected {
			return n, err
		}
		last = err
	}
	return 0, fmt.Errorf("%w, sync again: %w", issues.ErrNumbersMoved, last)
}

func (b *Board) numberOnce(ctx context.Context, remote string) (int, bool, error) {
	c, head, _, err := b.counterAt(ctx)
	if err != nil {
		return 0, false, err
	}
	todo, _, err := b.waitForNumbers(ctx, remote, c)
	if err != nil || len(todo) == 0 {
		return 0, false, err
	}
	next := c.Next()
	for i, id := range todo {
		c.ByID[id] = next + i
	}
	rejected, err := b.pushCounter(ctx, remote, c, head)
	if err != nil {
		return 0, rejected, err
	}
	return len(todo), false, nil
}

// waitForNumbers are the issues without a number, oldest first: todo, those
// that the remote has; here, how many wait for their push.
func (b *Board) waitForNumbers(ctx context.Context, remote string, c issues.Counter) (todo []string, here int, err error) {
	all, err := b.Issues.Unnumbered(ctx, c)
	if err != nil || len(all) == 0 {
		return nil, 0, err
	}
	out, err := gitRun(ctx, b.Dir, "for-each-ref", "--format=%(refname)", "refs/board-remotes/"+remote+"/issue/")
	if err != nil {
		return nil, 0, err
	}
	there := map[string]bool{}
	for _, name := range strings.Fields(out) {
		there[strings.TrimPrefix(name, "refs/board-remotes/"+remote+"/issue/")] = true
	}
	for _, id := range all {
		if there[id] {
			todo = append(todo, id)
		}
	}
	return todo, len(all) - len(todo), nil
}

// initOrigin makes the project number its issues, prefix-N from start:
// the counter's first commit, pushed to origin. Pushing it is the switch.
// When origin has one already, or another clone pushed one first, it
// says so (ErrNumbered) and this clone takes that one.
func (b *Board) initOrigin(ctx context.Context, prefix string, start int) error {
	if err := b.fetchNumbers(ctx, NumbersRemote); err != nil {
		return err
	}
	numbered := func() error {
		c, _, ok, err := b.counterAt(ctx)
		if err == nil && ok {
			err = fmt.Errorf("%w: %s, from %d", issues.ErrNumbered, c.Prefix, c.Start)
		}
		return err
	}
	if err := numbered(); err != nil {
		return err
	}
	rejected, err := b.pushCounter(ctx, NumbersRemote, issues.Counter{Prefix: prefix, Start: start, ByID: map[string]int{}, GitHub: b.Issues.GitHub}, "")
	if rejected {
		if e := numbered(); e != nil {
			return e
		}
	}
	return err
}

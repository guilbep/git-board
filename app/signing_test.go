package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/kernel"
	"github.com/guilbep/git-board/kernel/pack"
	"github.com/guilbep/git-board/store"
)

// sshKey is a new key's file and its public line.
func sshKey(t *testing.T) (file, pub string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	file = filepath.Join(t.TempDir(), "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", file).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	data, err := os.ReadFile(file + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return file, strings.TrimSpace(string(data))
}

// signedBoard is a board whose person, dev, signs with a key that its base
// lists; more is in its .git-board.toml.
func signedBoard(t *testing.T, more string) (dir string, b *Board) {
	t.Helper()
	dir, b, _ = cycleBoardWith(t, more)
	key, pub := sshKey(t)
	gitT(t, dir, "config", "user.signingkey", key)
	if err := b.AddKey(t.Context(), "dev", pub); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "add", ".")
	gitT(t, dir, "commit", "-q", "-m", "who signs")
	gitT(t, dir, "push", "-q", "origin", "dev")
	return dir, b
}

// evidence is what the cycle reads of an issue now.
func evidence(t *testing.T, b *Board, id string) cycle.Input {
	t.Helper()
	v, err := b.Cycle(t.Context(), id, "")
	if err != nil {
		t.Fatal(err)
	}
	return v.Evidence
}

func last(t *testing.T, b *Board, id string) issues.Event {
	t.Helper()
	th, err := b.Issues.Show(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return th.Events[len(th.Events)-1]
}

// In a project that counts signed decisions only, one that somebody writes in
// a person's name does not count, and a plain delete takes no decision back.
func TestSignedDecisions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b := signedBoard(t, "\n[signing]\nrequired = true\n")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	id, me := is.ID, string(b.Issues.Me)
	// what a person who can push the board writes in dev's name: no key signs it
	forge := func(ops ...kernel.Op) {
		t.Helper()
		if _, err := issuesync.DoIssue(ctx, b.Kernel, id, ops...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.Act(ctx, CycleAct{Name: id, Action: "set-risk", Risk: "normal"}); err != nil {
		t.Fatal(err)
	}
	if e := last(t, b, id); e.Seal == nil || e.Seal.State != issues.SealGood || e.Seal.By != "dev" {
		t.Fatalf("a signed change: %+v", e.Seal)
	}
	forge(issuesync.ChangeLabels(me, []string{"risk:low"}, []string{"risk:normal"}))
	ev := evidence(t, b, id)
	if ev.Risk != "normal" || len(ev.Uncounted) != 1 || ev.Uncounted[0].What != "risk" || !strings.Contains(ev.Uncounted[0].Why, "not signed") {
		t.Errorf("a risk nobody signed: %s, %+v", ev.Risk, ev.Uncounted)
	}

	signoff := map[string]string{"signoff:status": "qa"}
	forge(issuesync.NewCommentMeta(me, "Signed off qa", signoff))
	if e := last(t, b, id); e.Seal == nil || e.Seal.State != issues.SealNone {
		t.Errorf("a comment without a signature: %+v", e.Seal)
	}
	if ev := evidence(t, b, id); len(ev.Signoffs) != 0 || len(ev.Uncounted) != 2 {
		t.Errorf("a sign-off nobody signed: %+v", ev)
	}
	op, _, err := b.Issues.CommentMeta(ctx, id, "Signed off qa", signoff)
	if err != nil {
		t.Fatal(err)
	}
	if ev := evidence(t, b, id); len(ev.Signoffs) != 1 {
		t.Errorf("a signed sign-off: %+v", ev.Uncounted)
	}

	// on another issue, the same signature is not one of what it says there
	other, err := b.Issues.New(ctx, issues.NewReq{Title: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	moved := func(to string, clock uint64, sig string, ops []kernel.Op) {
		t.Helper()
		data, err := pack.Encode(pack.Pack{Clock: clock, Ops: ops})
		if err != nil {
			t.Fatal(err)
		}
		e, err := issues.Kind.Get(ctx, b.Kernel, kernel.ID(to))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Kernel.Store().Add(ctx, "issue", to, pack.Seal(data, sig), string(e.Version)); err != nil {
			t.Fatal(err)
		}
	}
	var stolen pack.Pack
	err = b.Kernel.Store().Load(ctx, []store.Ref{{Kind: "issue", ID: id}}, func(_ store.Ref, packs [][]byte, err error) error {
		for _, p := range packs {
			if x, derr := pack.Decode(p); derr == nil && len(x.Ops) == 1 && x.Sig != "" && x.Ops[0].Kind == "comment" {
				stolen = x
			}
		}
		return err
	})
	if err != nil || stolen.Sig == "" {
		t.Fatalf("no signed pack: %v", err)
	}
	moved(other.ID, 2, stolen.Sig, stolen.Ops)
	if ev := evidence(t, b, other.ID); len(ev.Signoffs) != 0 || len(ev.Uncounted) != 1 || !strings.Contains(ev.Uncounted[0].Why, "not the one that was signed") {
		t.Errorf("a signature moved to another issue: %+v, %+v", ev.Signoffs, ev.Uncounted)
	}

	// a delete that nobody signed hides the comment, not the decision
	forge(kernel.Op{Kind: "delete", Author: me, Time: time.Now().Unix(), Data: []byte(`{"target":"` + string(op) + `"}`)})
	th, err := b.Issues.Show(ctx, id)
	if err != nil || len(th.Gone) != 1 {
		t.Fatalf("a deleted decision: %d, %v", len(th.Gone), err)
	}
	if ev := evidence(t, b, id); len(ev.Signoffs) != 1 {
		t.Errorf("a decision that a plain delete took back: %+v", ev)
	}
	if op, _, err = b.Issues.CommentMeta(ctx, id, "Signed off qa", signoff); err != nil {
		t.Fatal(err)
	}
	if err := b.Issues.DeleteComment(ctx, id, op); err != nil {
		t.Fatal(err)
	}
	if ev := evidence(t, b, id); len(ev.Signoffs) != 1 { // the first one's stands
		t.Errorf("a decision its author took back: %+v", ev.Signoffs)
	}

	// an agent's key is not a person's, whatever the comment says
	agent, pub := sshKey(t)
	person := gitT(t, dir, "config", "user.signingkey")
	if err := b.AddKey(ctx, "coder@dev", pub); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "commit", "-q", "-a", "-m", "an agent")
	gitT(t, dir, "push", "-q", "origin", "dev")
	gitT(t, dir, "config", "user.signingkey", agent)
	if _, _, err := b.Issues.CommentMeta(ctx, id, "Signed off qa", signoff); err != nil {
		t.Fatal(err)
	}
	if e := last(t, b, id); e.Seal.State != issues.SealGood || e.Seal.Agent != "coder" {
		t.Errorf("an agent's key: %+v", e.Seal)
	}
	if ev := evidence(t, b, id); len(ev.Signoffs) != 1 {
		t.Errorf("a sign-off by an agent's key: %+v", ev.Signoffs)
	}
	gitT(t, dir, "config", "user.signingkey", strings.TrimSpace(person))

	// without a key: a comment is written, a decision is refused, and says why
	hosted := b.As(b.Issues.Me, func(context.Context, kernel.ID) error { return nil })
	if _, _, err := hosted.Issues.CommentMeta(ctx, id, "Signed off qa", signoff); Code(err) != "forbidden" || !strings.Contains(err.Error(), "the server signs for nobody") {
		t.Errorf("a decision on a server: %v", err)
	}
	stranger, _ := sshKey(t)
	gitT(t, dir, "config", "user.signingkey", stranger)
	if _, _, err := b.Issues.CommentMeta(ctx, id, "Signed off qa", signoff); Code(err) != "forbidden" || !strings.Contains(err.Error(), ".allowed_signers") {
		t.Errorf("a decision by a key that is not listed: %v", err)
	}
	gitT(t, dir, "config", "--unset", "user.signingkey")
	if _, _, err := b.Issues.CommentMeta(ctx, id, "Signed off qa", signoff); Code(err) != "forbidden" {
		t.Errorf("a decision without a key: %v", err)
	}
	if _, _, err := b.Issues.Comment(ctx, id, "A question"); err != nil {
		t.Error(err)
	}
	if e := last(t, b, id); e.Seal.State != issues.SealNone || e.Body != "A question" {
		t.Errorf("a comment without a key: %+v", e)
	}
}

// Without the setting, all counts as before, but for a signature that is not
// one of the change; and what this computer signs is a setting.
func TestSignedByDefault(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir, b := signedBoard(t, "")
	is, err := b.Issues.New(ctx, issues.NewReq{Title: "Save works", Assign: []string{"status=ready"}})
	if err != nil {
		t.Fatal(err)
	}
	state := func(meta map[string]string) string {
		t.Helper()
		if _, _, err := b.Issues.CommentMeta(ctx, is.ID, "x", meta); err != nil {
			t.Fatal(err)
		}
		return last(t, b, is.ID).Seal.State
	}
	signoff := map[string]string{"signoff:status": "qa"}
	if s := state(nil); s != issues.SealGood {
		t.Errorf("a comment: %s", s)
	}
	for mode, want := range map[string][2]string{"decisions": {issues.SealNone, issues.SealGood}, "none": {issues.SealNone, issues.SealNone}} {
		if err := b.SetSigns(ctx, mode); err != nil {
			t.Fatal(err)
		}
		if got := [2]string{state(nil), state(signoff)}; got != want {
			t.Errorf("%s: %v, want %v", mode, got, want)
		}
	}
	if ev := evidence(t, b, is.ID); len(ev.Signoffs) != 2 || len(ev.Uncounted) != 0 {
		t.Errorf("unsigned decisions count here: %+v", ev)
	}
	// a key that is gone loses no text
	if err := b.SetSigns(ctx, "all"); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "broken")
	if err := os.WriteFile(broken, []byte("no key"), 0o600); err != nil {
		t.Fatal(err)
	}
	was := gitT(t, dir, "config", "user.signingkey")
	gitT(t, dir, "config", "user.signingkey", broken)
	if s := state(signoff); s != issues.SealNone {
		t.Errorf("a key that does not answer: %s", s)
	}
	if k, err := b.Keys(ctx); err != nil || k.Silent == "" || k.KeyError == "" {
		t.Errorf("the page says so: %+v, %v", k, err)
	}
	gitT(t, dir, "config", "user.signingkey", strings.TrimSpace(was))
	if k, err := b.Keys(ctx); err != nil || len(k.Keys) != 1 || !k.Keys[0].Yours || !k.Keys[0].OnBase || k.NotOnBase || k.Yours == nil || k.Signs != "all" || strings.Join(k.Keys[0].For, ",") != "changes" {
		t.Errorf("the keys: %+v, %v", k, err)
	}
	// the key signs checks too, on its one line; and ends
	if err := b.AddCycleSigner(ctx, "dev", ""); err != nil {
		t.Fatal(err)
	}
	k, err := b.Keys(ctx)
	if err != nil || len(k.Keys) != 1 || strings.Join(k.Keys[0].For, ",") != "changes,checks" || !k.NotOnBase || k.Keys[0].OnBase {
		t.Errorf("one line for both: %+v, %v", k, err)
	}
	if err := b.EndKey(k.Keys[0].Key, time.Now().AddDate(0, 0, 1).Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	if k, _ = b.Keys(ctx); len(k.Keys) != 1 || k.Keys[0].Before == "" {
		t.Errorf("a key with an end: %+v", k.Keys)
	}
	if err := b.RemoveKey(k.Keys[0].Key); err != nil {
		t.Fatal(err)
	}
	if k, _ = b.Keys(ctx); len(k.Keys) != 0 {
		t.Errorf("a key removed: %+v", k.Keys)
	}
}

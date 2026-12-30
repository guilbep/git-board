package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/kernel/pack"
	"github.com/guilbep/git-board/store/mem"
	"github.com/guilbep/git-board/store/pg/pgtest"
)

const otherIssue = "89abcdef0123456789abcdef0123456789abcdef"

// machine is a clone of the board, with its own findings and its own way to
// the place.
type machine struct {
	findingExchange
	t *testing.T
}

func aMachine(t *testing.T, open func(findingFiles) findingPlace) machine {
	t.Helper()
	files := findingFiles{dir: filepath.Join(t.TempDir(), "security")}
	return machine{t: t, findingExchange: findingExchange{files: files, place: open(files),
		issues:    func(context.Context) (map[string]bool, error) { return map[string]bool{entryIssue: true}, nil },
		published: func(context.Context, string, findingEntry) (bool, error) { return false, nil }}}
}

func (m machine) exchange(got, sent int) {
	m.t.Helper()
	did, err := m.run(m.t.Context(), "")
	if err != nil || did != (Exchanged{got, sent}) {
		m.t.Fatalf("the exchange: %+v, %v; want %d got and %d sent", did, err, got, sent)
	}
}

func (m machine) add(issue string, es ...findingEntry) {
	m.t.Helper()
	if err := m.files.Add(m.t.Context(), issue, es...); err != nil {
		m.t.Fatal(err)
	}
}

func (m machine) texts(issue string) string {
	m.t.Helper()
	var out []string
	for _, e := range entriesOf(m.t, m.files, issue) {
		_, text, _ := strings.Cut(e.Body, "\n\n")
		out = append(out, text)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// places are the kinds of a private place, each opened by any number of
// machines.
func places(t *testing.T, test func(t *testing.T, open func(findingFiles) findingPlace)) {
	t.Run("memory", func(t *testing.T) {
		t.Parallel()
		s := mem.New(t.TempDir())
		test(t, func(findingFiles) findingPlace { return findingPlace{store: s, address: "memory"} })
	})
	opened := func(t *testing.T, address, login string) func(findingFiles) findingPlace {
		return func(f findingFiles) findingPlace {
			p, err := f.openPlace(t.Context(), address, login)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { p.store.Close() })
			return p
		}
	}
	t.Run("git", func(t *testing.T) {
		t.Parallel()
		test(t, opened(t, bareRepo(t), ""))
	})
	t.Run("postgres", func(t *testing.T) {
		t.Parallel()
		test(t, opened(t, "postgres://db.example.org/findings", pgtest.DSN(t)))
	})
}

func bareRepo(t *testing.T) string {
	dir := filepath.Join(t.TempDir(), "findings.git")
	gitT(t, t.TempDir(), "init", "-q", "--bare", dir)
	return dir
}

// Two machines end with the same entries, each once, whoever wrote first;
// another board's findings are left alone, and what was published here does
// not come back.
func TestExchange(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	places(t, func(t *testing.T, open func(findingFiles) findingPlace) {
		a, b := aMachine(t, open), aMachine(t, open)
		a.exchange(0, 0) // nothing anywhere
		one, two, three := anEntry("high", "one"), anEntry("low", "two"), anEntry("low", "three")
		a.add(entryIssue, one)
		a.exchange(0, 1)
		a.exchange(0, 0)
		b.add(entryIssue, two)
		b.exchange(1, 1)
		a.exchange(1, 0)
		for _, m := range []machine{a, b} {
			if got := m.texts(entryIssue); got != "one two" {
				t.Fatalf("a machine has %q", got)
			}
		}

		// b wrote without the network meanwhile
		a.add(entryIssue, three)
		b.add(entryIssue, anEntry("low", "four"))
		a.exchange(0, 1)
		b.exchange(1, 1)
		a.exchange(1, 0)
		if x, y := a.texts(entryIssue), b.texts(entryIssue); x != "four one three two" || x != y {
			t.Fatalf("a has %q, b has %q", x, y)
		}

		// another board shares the place
		c := aMachine(t, open)
		c.issues = func(context.Context) (map[string]bool, error) { return map[string]bool{otherIssue: true}, nil }
		c.add(otherIssue, anEntry("high", "another board's"))
		c.exchange(0, 1)
		a.exchange(0, 0)
		if got := a.texts(otherIssue); got != "" {
			t.Fatalf("a took another board's: %q", got)
		}

		// one is published on a: it leaves this clone, and stays away
		if err := a.files.Take(t.Context(), entryIssue, one.ID); err != nil {
			t.Fatal(err)
		}
		b.add(entryIssue, anEntry("low", "five"))
		b.exchange(0, 1)
		a.exchange(1, 0)
		if got := a.texts(entryIssue); got != "five four three two" {
			t.Fatalf("after the publish a has %q", got)
		}
		// and a new machine whose board has the comment does not take it
		d := aMachine(t, open)
		d.published = func(_ context.Context, _ string, e findingEntry) (bool, error) { return e.ID == one.ID, nil }
		d.exchange(4, 0)
	})
}

// The keys of the imports are shared, so that a scan gives the same findings
// on each machine.
func TestExchangeKeys(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	places(t, func(t *testing.T, open func(findingFiles) findingPlace) {
		a, b := aMachine(t, open), aMachine(t, open)
		for _, m := range []machine{a, b} {
			if _, err := m.files.scanKey(t.Context(), true); err != nil {
				t.Fatal(err)
			}
		}
		a.exchange(0, 0)
		b.exchange(0, 0)
		a.exchange(0, 0)
		x, err := a.files.note(a.place.address)
		if err != nil {
			t.Fatal(err)
		}
		y, err := b.files.note(b.place.address)
		if err != nil || len(x.Keys) != 2 || !slices.Equal(x.Keys, y.Keys) {
			t.Fatalf("the keys differ: %d and %d, %v", len(x.Keys), len(y.Keys), err)
		}
	})
}

// A machine that sends at the same time is no loss: the exchange starts
// again.
func TestExchangeRace(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	places(t, func(t *testing.T, open func(findingFiles) findingPlace) {
		const machines = 3
		errs := make(chan error, machines)
		var ms []machine
		for range machines {
			m := aMachine(t, open)
			m.add(entryIssue, anEntry("low", "mine"))
			ms = append(ms, m)
		}
		for _, m := range ms {
			go func() { _, err := m.run(context.Background(), ""); errs <- err }()
		}
		for range machines {
			if err := <-errs; err != nil {
				t.Error(err)
			}
		}
		for _, m := range ms {
			if _, err := m.run(t.Context(), ""); err != nil {
				t.Fatal(err)
			}
			if got := entriesOf(t, m.files, entryIssue); len(got) != machines {
				t.Errorf("a machine has %d of %d entries", len(got), machines)
			}
		}
	})
}

// Cut before the place has it, an entry is not taken for sent, and it goes
// the next time.
func TestExchangeCut(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	bare := bareRepo(t)
	open := func(f findingFiles) findingPlace {
		p, err := f.openPlace(t.Context(), bare, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := aMachine(t, open)
	one := anEntry("high", "one")
	a.add(entryIssue, one)
	hook := filepath.Join(bare, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	seen := func() bool {
		n, err := a.files.note(bare)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(n.Issues[entryIssue].Seen, one.ID)
	}
	for range 2 { // the second finds its own copy ahead
		if _, err := a.run(t.Context(), ""); err == nil || seen() {
			t.Fatalf("refused by the place: %v, noted as sent %v", err, seen())
		}
	}
	if err := os.Rename(bare, bare+".away"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.run(t.Context(), ""); err == nil || seen() {
		t.Fatalf("the place is away: %v, noted as sent %v", err, seen())
	}
	if err := os.Rename(bare+".away", bare); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	a.exchange(0, 1)
	if !seen() {
		t.Error("sent, and not noted")
	}
	b := aMachine(t, open)
	b.exchange(1, 0)
}

// An entry that the cycle does not read is an error, not a finding less, and
// the other issues go on.
func TestExchangeBroken(t *testing.T) {
	t.Parallel()
	s := mem.New(t.TempDir())
	a := aMachine(t, func(findingFiles) findingPlace { return findingPlace{store: s, address: "memory"} })
	a.issues = func(context.Context) (map[string]bool, error) {
		return map[string]bool{entryIssue: true, otherIssue: true}, nil
	}
	for issue, data := range map[string]string{entryIssue: `{"id":"x"}`, otherIssue: ""} {
		if data == "" {
			raw, err := json.Marshal(anEntry("high", "good"))
			if err != nil {
				t.Fatal(err)
			}
			data = string(raw)
		}
		p, err := pack.Encode(pack.Pack{Clock: 1, Ops: []pack.Op{{Kind: "entry", Time: 1, Data: json.RawMessage(data)}, {Kind: "later", Time: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Add(t.Context(), findingKind, issue, p, ""); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // it is not taken for read the second time
		var broken errFindings
		if _, err := a.run(t.Context(), ""); !errors.As(err, &broken) {
			t.Fatalf("a broken entry: %v", err)
		}
	}
	if got := a.texts(otherIssue); got != "good" {
		t.Errorf("the other issue has %q", got)
	}
	n, err := a.files.note("memory")
	if err != nil || !n.ReadAt.IsZero() {
		t.Errorf("the place was not read whole: %v, %v", n.ReadAt, err)
	}
}

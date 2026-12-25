package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/domain/releases/releasesync"
	"github.com/guilbep/git-board/forge"
)

// The summary, its question, its details and the end, in words.
func TestSendingWords(t *testing.T) {
	t.Parallel()
	s := NewSending()
	s.named = []NamedForge{} // no forge opened: the key's part has no name
	s.public["k"] = forge.Internal
	f := s.forge("k")
	f.Name, f.Kind, f.Project = "gl", "gitlab", "team/app"
	at := func(what, field, before, after string) issuesync.Write {
		return issuesync.Write{Forge: "k", Issue: "i", Title: "Save\nworks", What: what, Field: field, Old: before, New: after}
	}
	for _, w := range []issuesync.Write{
		at(issuesync.WriteCreate, "", "", "the text"), at(issuesync.WriteChange, "title", "Save", "Save\nworks"),
		at(issuesync.WriteChange, "label", "", "bug"), at(issuesync.WriteChange, "assignee", "ann", ""),
		at(issuesync.WriteComment, "", "", "hello\n\nyou"), at(issuesync.WriteEdit, "", "hello", "bye"), at(issuesync.WriteEdit, "", "bye", "bye"),
		at(issuesync.WriteClose, "", "", "gone"),
	} {
		w.Comment = w.New // each its own
		s.wrote(w)
	}
	_, wrote := s.releaseHooks(true)
	wrote(releasesync.Write{Forge: "k", What: "created", Tag: "v1", New: "first"})
	f.Held = 3
	s.Project = &SendingProject{Name: "o/1", Edits: 2}
	s.Git = &SendingGit{Remote: "origin", Visibility: forge.Public, Issues: 4}
	s.leave("gh", errors.New("visibility: https://u:p@example.com says 403"))
	want := []string{"this sends:",
		"  gl · GitLab · team/app · internal, everyone signed in there can read it",
		"    1 issue created, 2 comments posted, 2 comments edited, 1 release published",
		"    3 issues to create wait for --allow-create",
		"  The GitHub Project o/1", "    2 values changed",
		`  "gh" can't be read, so nothing goes there (visibility: https://example.com says 403)`,
		"  Then git push to origin · public, everyone can read it", "    4 issues, with their comments and any change made since"}
	want[2] = strings.Replace(want[2], "2 comments posted", "1 comment posted", 1)
	if got := s.Lines(); !slices.Equal(got, want) || s.Question() != "Send?" {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	want = []string{"  gl · GitLab · team/app · internal, everyone signed in there can read it",
		`    "Save works": create it, with the text "the text"`, `    "Save works": title "Save" → "Save works"`,
		`    "Save works": add the label "bug"`, `    "Save works": remove the assignee "ann"`,
		`    "Save works": comment "hello you"`, `    "Save works": edit a comment, "hello" → "bye"`,
		`    "Save works": update what the comment "bye" carries`, `    "Save works": close it, as it is deleted here, with the note "gone"`,
		`    release "v1": publish it, with the text "first"`,
		"  The GitHub Project o/1: git board project push --check lists its values"}
	if got := s.Details(); !slices.Equal(got, want) {
		t.Errorf("details:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// the page's: the same words, the readers apart
	if w := s.Words(); len(w.Places) != 2 || w.Places[0].Where != "gl · GitLab · team/app" || w.Places[0].Readers != "internal, everyone signed in there can read it" ||
		len(w.Places[0].Says) != 2 || len(w.Places[0].Writes) != 9 || w.Places[0].More != 0 || len(w.Left) != 1 || w.Git == nil || w.Git.Readers != "public, everyone can read it" || w.Question != "Send?" {
		t.Errorf("the page's words: %+v", w)
	}

	s.now = map[string]forge.Visibility{"k": forge.Public}
	s.waiting = 2
	want = []string{`"other" was left out, its issues neither read nor written (no token)`,
		`"gh" couldn't be read before the send, so nothing went there (visibility: https://example.com says 403)`,
		`"gl" has more readers than you were told (now public, everyone can read it): nothing went there`,
		"2 newer changes wait: the next sync asks about them"}
	if got := EndWords(s, []SendingLeft{{Name: "other", Why: "no token"}}); !slices.Equal(got, want) {
		t.Errorf("the end:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := EndWords(nil, nil); len(got) != 0 {
		t.Errorf("a run with nothing to tell says %q", got)
	}

	s = NewSending()
	s.Unknown = "this board is kept in PostgreSQL"
	if len(s.Lines()) != 0 || s.Question() != "git-board can't list what this sends: this board is kept in PostgreSQL. Send anyway?" {
		t.Errorf("unknown: %q %q", s.Lines(), s.Question())
	}
}

// A text from a forge can't redraw the question: no line of its own, no
// escape sequence, no text turned around.
func TestSendingWordsArePlain(t *testing.T) {
	t.Parallel()
	w := SendingWrite{Title: "a\x1b[2J\rSend? yes\u202egnp", What: issuesync.WriteComment, New: "one\n\x07two"}
	if got := w.words(); got != `"a[2J Send? yesgnp": comment "one two"` {
		t.Errorf("%q", got)
	}
}

// The details show the first writes, and say how many more there are.
func TestSendingDetailsSayHowManyMore(t *testing.T) {
	t.Parallel()
	s := NewSending()
	for range maxSendingWrites + 5 {
		s.wrote(issuesync.Write{Forge: "k", What: issuesync.WriteCreate})
	}
	if d := s.Details(); len(d) != maxSendingWrites+2 || d[len(d)-1] != "    and 5 more" {
		t.Errorf("%d lines, the last %q", len(d), d[len(d)-1])
	}
}

// A check made to ask stops at a fetch that fails, as the sync would, and at
// a forge step that fails: its summary could be half of it.
func TestACheckToAsk(t *testing.T) {
	t.Parallel()
	b := sendingBoard(t)
	broken := func(context.Context) error { return errors.New("no token for gh") }
	s := NewSending()
	if err := b.SyncWhole(t.Context(), Whole{Remote: "origin", DryRun: true, Sending: s, Forges: broken}); err == nil || !strings.Contains(err.Error(), "no token for gh") || len(s.Left) != 0 {
		t.Errorf("a forge step that fails: %v, left %+v", err, s.Left)
	}
	if _, err := gitRun(t.Context(), b.Dir, "remote", "add", "origin", filepath.Join(t.TempDir(), "nowhere")); err != nil {
		t.Fatal(err)
	}
	asked := false
	err := b.SyncWhole(t.Context(), Whole{Remote: "origin", DryRun: true, Sending: NewSending(), Forges: func(context.Context) error { asked = true; return nil }})
	if err == nil || asked {
		t.Errorf("past a failed fetch: %v, the forges asked %v", err, asked)
	}
}

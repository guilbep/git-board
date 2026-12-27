package home

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// What is new for you: once for an issue that is in two places, for 14 days,
// until it is read, in home or in the board's own inbox; and reading it
// changes no clone.
func TestNews(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: make ci-full runs it")
	}
	t.Parallel()
	ctx, root, now := t.Context(), t.TempDir(), time.Now()
	owner := fmt.Sprintf("n%d", now.UnixNano()) // what was read stays, for the next -count too
	at := func(name string) string { return filepath.Join(root, name) }
	// a board of ana, whose issues sam wrote, each on the forge as its number
	made := map[string]string{} // title -> id
	var more []kernel.Op        // on one of them alone: "On two" of lib2
	var bot string
	mirror := func(name string, texts map[string]time.Duration) {
		t.Helper()
		board(t, at(name), statusField, func(b *app.Board) {
			git(t, at(name), "remote", "add", "origin", "https://github.com/"+owner+"/"+strings.TrimRight(name, "2")+".git")
			ana := b.People.Me
			sam, err := b.People.New(ctx, "sam", "sam@example.com")
			if err == nil {
				agent, aerr := b.People.New(ctx, "bot", "bot@example.com")
				err = errors.Join(aerr, b.People.Adopt(ctx, string(ana)))
				if name == "app" && err == nil {
					bot = string(agent.ID)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			op := func(kind string, ago time.Duration, data any) kernel.Op {
				d, err := json.Marshal(data)
				if err != nil {
					t.Fatal(err)
				}
				return kernel.Op{Kind: kind, Author: string(sam.ID), Time: now.Add(-ago).Unix(), Data: d}
			}
			var links []kernel.Op
			for title, ago := range texts {
				ops := []kernel.Op{op("create", ago+time.Hour, map[string]string{"title": title, "body": "x"}),
					op("comment", ago, map[string]string{"body": "@ana @bot look \x1b[31m"})}
				if title == "Yours" { // it waits for ana
					ops = slices.Insert(ops, 1, op("change-labels", ago+time.Minute, map[string][]string{"add": {"assignee:ana"}}))
				}
				if name == "lib2" {
					for _, o := range more {
						o.Author = string(sam.ID)
						ops = append(ops, o)
					}
				}
				is, err := issues.Kind.Create(ctx, b.Kernel, "", ops...)
				if err != nil {
					t.Fatal(err)
				}
				made[title] = string(is.ID)
				url := fmt.Sprintf("https://github.com/%s/%s/issues/%d", owner, strings.TrimRight(name, "2"), len(title))
				links = append(links, op("link", 0, map[string]string{"issue": string(is.ID), "forge_id": url, "number": fmt.Sprint(len(title)), "url": url}))
			}
			if _, err := bsync.Kind.Create(ctx, b.Kernel, bsync.StateID("github.com/"+owner+"/"+strings.TrimRight(name, "2")), links...); err != nil {
				t.Fatal(err)
			}
		})
	}
	day := 24 * time.Hour
	mirror("app", map[string]time.Duration{"Newest": time.Hour, "Read there": 2 * day, "Read in home": 3 * day, "Yours": 4 * day, "Of the other week": 13 * day, "Too old": 15 * day})
	if err := os.CopyFS(at("app-again"), os.DirFS(at("app"))); err != nil { // the same board, cloned twice
		t.Fatal(err)
	}
	// two boards that mirror one forge, the second kept as the forge's copy
	copied := func() {
		mirror("lib2", map[string]time.Duration{"On two": 5 * time.Hour})
		if _, err := app.CopyDatastore(ctx, at("lib2"), "", "forge"); err != nil {
			t.Fatal(err)
		}
		git(t, at("lib2"), "config", app.DatastoreKey, "forge")
	}
	mention := func(text string, ago time.Duration) kernel.Op {
		d, _ := json.Marshal(map[string]string{"body": "@ana " + text})
		return kernel.Op{Kind: "comment", Time: now.Add(-ago).Unix(), Data: d}
	}
	mirror("lib", map[string]time.Duration{"On two": 5 * time.Hour})
	more = append(more, mention("only in the copy", 6*time.Hour))
	copied()

	cache := t.TempDir()
	h, err := New(Options{Folder: root, Cache: cache})
	if err != nil {
		t.Fatal(err)
	}
	look := func(when string, want ...string) []News {
		t.Helper()
		r, err := h.Look(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, n := range r.News {
			if n.Waits != (n.Title == "Yours") {
				t.Errorf("%s: %s waits for you: %v", when, n.Title, n.Waits)
			}
			got = append(got, fmt.Sprintf("%s %s: %s by %s", n.Address, n.Title, n.What, strings.Join(n.Who, ", ")))
		}
		// in both clones; it still waits when its news is read
		if len(r.Waits) != 2 {
			t.Errorf("%s, what waits: %+v", when, r.Waits)
		}
		for _, w := range r.Waits {
			if (w.New != nil && w.New.Title == w.Title) != slices.Contains(want, w.Title) {
				t.Errorf("%s, new on %s of %s: %+v", when, w.Title, w.Repository, w.New)
			}
		}
		for i, title := range want {
			board, what := "app", "1 comment, new issue"
			if title == "Yours" {
				what += ", added you as assignee"
			}
			title, other, _ := strings.Cut(title, "; ")
			if title == "On two" {
				board = "lib"
			}
			if title == "Newest" && i == 0 && when != "at first" { // but for its last comment
				what = "1 comment"
			}
			what = cmp.Or(other, what)
			want[i] = fmt.Sprintf("github.com/%s/%s#%d %s: %s, mentioned you by sam", owner, board, len(title), title, what)
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s, new:\n%s\nwant:\n%s", when, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		return r.News
	}
	shown := look("at first", "Newest", "On two", "Read there", "Read in home", "Yours", "Of the other week")

	// a sync brings a mention to a board of sam's issue
	brings := func(title string, op kernel.Op) {
		t.Helper()
		b, err := app.Open(ctx, at("app"), app.Options{Who: true})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		th, err := b.Issues.Show(ctx, made[title])
		if err != nil {
			t.Fatal(err)
		}
		op.Author = string(th.Events[0].Author.ID)
		if _, err := issues.Kind.Do(ctx, b.Kernel, kernel.ID(th.ID), func(kernel.Entity[issues.State]) ([]kernel.Op, error) { return []kernel.Op{op}, nil }); err != nil {
			t.Fatal(err)
		}
	}
	// between what the page shows and the click, and home has read it
	brings("Newest", mention("just now", time.Minute))
	if _, err := h.Look(ctx, nil); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, root)
	read := func(title string, rows []News) { // the row, as the page sends it back
		t.Helper()
		n := rows[slices.IndexFunc(rows, func(n News) bool { return n.Title == title })]
		if err := h.MarkRead(ctx, []ReadItem{{n.Repository, n.ID, n.Events}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, title := range []string{"Read in home", "On two", "Yours", "Newest"} {
		read(title, shown)
	}
	// the copy has a mention that the board read has not: that one stays new
	shown = look("read in home", "Newest", "On two; 1 comment", "Read there", "Of the other week")
	read("On two", shown)
	if h, err = New(Options{Folder: root, Cache: cache}); err != nil {
		t.Fatal(err)
	}
	look("in a new process", "Newest", "Read there", "Of the other week")
	if err := h.MarkRead(ctx, []ReadItem{{Repository: "../src", ID: made["Newest"]}, {Repository: "app", ID: "../x"}}); err == nil {
		t.Error("read in a repository that is not in the list")
	}
	sameFiles(t, before, root)

	// the board's own inbox knows it, and home knows what is read there
	b, err := app.OpenReader(ctx, at("app"), filepath.Join(cache, "x"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	st, err := b.Status(ctx, now)
	if n := len(st.Opened) + len(st.Follows); err != nil || n != 3 {
		t.Errorf("the board's inbox: %d new, %v, want 3", n, err)
	}
	inbox := filepath.Join("git-board/inbox", string(st.Me.ID)+".json")
	th, err := b.Show(ctx, made["Read there"])
	if err != nil {
		t.Fatal(err)
	}
	seen, _ := json.Marshal(map[string]any{"seen": map[string][]string{th.ID: {th.Events[0].ID, th.Events[1].ID}}})
	for _, clone := range []string{"app", "app-again"} {
		write(t, filepath.Join(at(clone), ".git/board", inbox), string(seen))
	}
	look("read in the board", "Newest", "Of the other week")

	// the forge's copy made again has new ids: what was read stays read
	if err := os.RemoveAll(at("lib2")); err != nil {
		t.Fatal(err)
	}
	was := made["On two"]
	copied()
	if made["On two"] == was {
		t.Fatal("the copy has the ids it had")
	}
	look("the copy made again", "Newest", "Of the other week")

	// a mention that a sync brings late, older than what was read, or of the
	// same second, is new: on a board, and in a copy made again
	if err := os.RemoveAll(at("lib2")); err != nil {
		t.Fatal(err)
	}
	more = append(more, mention("late", 5*time.Hour), more[0]) // the last says the same again
	copied()
	brings("Read in home", mention("late", 3*day+time.Minute))
	look("late", "Newest", "On two; 2 comments", "Read in home; 1 comment", "Of the other week")

	// an agent with a person of its own, on the same account, has read nothing
	git(t, at("app-again"), "config", "board.me", bot)
	r, err := h.Look(ctx, nil)
	if err != nil || !slices.ContainsFunc(r.News, func(n News) bool { return n.Repository == "app-again" && n.Title == "Yours" }) {
		t.Errorf("another person's news: %v, %+v", err, r.News)
	}
}

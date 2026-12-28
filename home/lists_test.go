package home

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guilbep/git-board/app"
)

// The forge's own list adds what no board tells, once, as links to the
// host that was added. It is asked when the forge allows it; one that does
// not come takes nothing away; and what is read here is told to nobody.
func TestForgeLists(t *testing.T) {
	t.Parallel()
	ctx, root, t0 := t.Context(), t.TempDir(), time.Now().Add(-time.Hour).Truncate(time.Second)
	f := newLab(t, "github") // which fails on anything but a read
	h := homeAt(t, root)
	org := Organization{Place: f.host + "/lab", Kind: "github", Folder: root}
	if err := changeSettings(ctx, func(s *homeSettings) { s.Organizations = append(s.Organizations, org) }); err != nil {
		t.Fatal(err)
	}
	item := func(id int, kind, path string, ago time.Duration) map[string]any {
		return map[string]any{"id": fmt.Sprint(id), "reason": "review_requested", "updated_at": t0.Add(-ago),
			"subject":    map[string]string{"title": "Item\x1b[31m " + fmt.Sprint(id), "type": kind, "url": fmt.Sprintf("https://evil.example/pulls/%d", id)},
			"repository": map[string]string{"full_name": path, "html_url": "https://evil.example/"}}
	}
	items := []map[string]any{item(1, "PullRequest", "lab/a", 0), item(2, "Issue", "lab/a", time.Minute), item(3, "Issue", "lab/a", 2*time.Minute), item(4, "Issue", "lab/a", 3*time.Minute),
		item(5, "PullRequest", "elsewhere/a", 0), item(6, "PullRequest", "labs/a", 0), item(7, "PullRequest", "lab/../up", 0)}
	code, asked, since, poll := 200, 0, "", "3600"
	var silent atomic.Pointer[string] // the requests that get no answer
	f.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if s := silent.Load(); s != nil && strings.HasPrefix(r.URL.Path, *s) && r.URL.Path != "/api/v3/notifications" {
			<-r.Context().Done()
			return true
		}
		if r.URL.Path != "/api/v3/notifications" {
			return false
		}
		asked++
		since = r.Header.Get("If-Modified-Since")
		w.Header().Set("Last-Modified", "the last change")
		w.Header().Set("X-Poll-Interval", poll)
		if since != "" {
			w.WriteHeader(304)
		} else if w.WriteHeader(code); code == 200 {
			_ = json.NewEncoder(w).Encode(items)
		}
		return true
	})
	at := func(n int) string { return fmt.Sprintf("%s/lab/a#%d", f.host, n) }
	rows := func() (Rows, string) {
		t.Helper()
		// what the boards tell: 2 is new there, and 3 waits with nothing new
		r := Rows{News: []News{{Address: at(2)}}, Waits: []Waiting{{Address: at(3), Yours: true}, {Address: at(4)}}}
		h.withLists(&r)
		out := ""
		for _, n := range r.OnForges {
			out += fmt.Sprintf("%s %s %s %v; ", n.Title, n.What, n.URL, n.Waits)
		}
		if r.Waits[1].New != nil {
			t.Error("what waits for anyone says what is new for you")
		}
		for _, l := range r.ForgeLists {
			out += fmt.Sprintf("%d others at %s, %s", l.Others, l.URL, l.Problem)
		}
		return r, strings.ReplaceAll(out, f.host, "HOST")
	}
	refresh := func() {
		t.Helper()
		if got, err := h.Refresh(ctx, "", nil); err != nil || got[0].Problem != "" { // the list never fails it
			t.Fatalf("refresh: %+v, %v", got, err)
		}
	}
	due := func(whole bool) { // the time has come to ask again
		l := h.hostList(f.host)
		l.Next = time.Time{}
		if whole {
			l.Whole = time.Time{}
		}
		data, _ := json.Marshal(l)
		if err := replace(h.hostFile(f.host), data); err != nil {
			t.Fatal(err)
		}
	}
	refresh()
	if l := h.hostList(f.host); l.Others != 2 || len(l.Items) != 4 {
		t.Errorf("kept of repositories elsewhere: %+v", l)
	}
	const one, three, four, others = "Item[31m 1 asks for your review http://HOST/lab/a/pull/1 false; ", "Item[31m 3 asks for your review http://HOST/lab/a/issues/3 true; ",
		"Item[31m 4 asks for your review http://HOST/lab/a/issues/4 false; ", "2 others at http://HOST/notifications, "
	r, got := rows()
	same(t, "the list", got, one+three+four+others)
	if r.Waits[0].New == nil || r.Waits[0].New.URL == "" {
		t.Errorf("what waits for you does not say what is new: %+v", r.Waits[0])
	}
	// the forge's interval, over two refreshes and two organizations
	refresh()
	if asked != 1 {
		t.Errorf("asked %d times in the interval", asked)
	}
	due(false)
	refresh()
	if _, got := rows(); asked != 2 || since != "the last change" || got != one+three+four+others {
		t.Errorf("unchanged: asked %d times, since %q: %s", asked, since, got)
	}

	// read here: the item that was shown, and an issue in its board, up to
	// what was read there
	if err := h.MarkRead(ctx, []ReadItem{{Repository: f.host + "/lab/a", ID: at(1), Events: r.OnForges[0].Events}, {ID: at(3), Events: []string{"another"}}}); err != nil {
		t.Fatal(err)
	}
	if err := app.AddSeen(ctx, h.listMarks(nil, map[string]int64{at(4): t0.Add(-3*time.Minute - 50*time.Second).Unix(), at(3): t0.Add(-3*time.Minute - 10*time.Second).Unix()})); err != nil {
		t.Fatal(err)
	}
	_, got = rows()
	same(t, "read here", got, three+others)
	items[0]["updated_at"] = t0.Add(time.Minute) // something came on it since
	items = items[:3]
	due(true)
	refresh()
	_, got = rows()
	same(t, "new again", got, one+three+strings.ReplaceAll(others, "2 others", "0 others"))

	for code_, why := range map[int]string{
		403: "HOST gives its notifications to a classic token alone, with the scope notifications or repo: this login has another one",
		401: "HOST refuses the login",
		429: "GitHub's rate limit: ",
	} {
		code = code_
		due(true)
		refresh()
		if _, got := rows(); !strings.HasPrefix(got, one+three+"0 others at http://HOST/notifications, ") || !strings.Contains(got, why) {
			t.Errorf("%d: %s", code, got)
		}
	}
	code, poll = 200, "0"
	due(true)
	refresh()
	was := asked
	h.listing = 100 * time.Millisecond
	for _, s := range []string{"/", "/api/v3/orgs/"} { // from the login on, or for the repositories
		silent.Store(&s)
		due(true)
		if got, err := h.Refresh(ctx, "", nil); err != nil || !strings.Contains(got[0].Problem, "no answer in 100ms") || asked != was {
			t.Errorf("silent for %s: %+v, %v, asked %d times more", s, got, err, asked-was)
		}
	}
	silent.Store(nil)
	f.noLogin(root, h.o.Cache)
	if _, err := h.Remove(ctx, org.Place, true, nil); err != nil {
		t.Fatal(err)
	}
	if l := h.hostList(f.host); l.Login != "" {
		t.Errorf("the list stays when its organization goes: %+v", l)
	}
}

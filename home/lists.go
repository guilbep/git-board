package home

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/forge"
)

// The forges' own lists (ADR 0026): what GitHub's
// notifications and GitLab's to-dos have for the login, which no board
// tells: a review that is asked, an answer in a pull request. Home reads
// them with a refresh, for the hosts of the organizations that a person
// added, and links to them. What is read in home stays on this computer.

const (
	listPatience = 20 * time.Second // the boards are read already: the list holds nobody up
	// a list is asked for whole at least this often: a forge that says
	// "nothing new" does not say what was read there
	wholeEach = time.Hour
	// a forge keeps an item longer than an inbox looks back, so what was
	// read of it counts as long
	listedFor = 180 * 24 * time.Hour
	// a forge dates an item some seconds after the comment that it is of: what
	// came in the minute after the last that was read is taken as read too
	sameMoment = 60
)

// hostList is what a host's list had last.
type hostList struct {
	Kind    string
	Login   string
	Items   []forge.Notice
	For     []string  `json:",omitempty"` // the organizations whose items are kept
	Others  int       `json:",omitempty"` // of other repositories: only how many
	Cut     bool      `json:",omitempty"`
	Since   string    `json:",omitempty"` // forge.Notices.Since
	Read    time.Time // when it was last answered
	Whole   time.Time // when it last came whole
	Next    time.Time // not to be asked before
	Problem string    `json:",omitempty"`
}

func (h *Home) hostFile(host string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(host)))
	return filepath.Join(h.o.Cache, "lists", hex.EncodeToString(sum[:8])+".json")
}

func (h *Home) hostList(host string) hostList {
	var out hostList
	data, err := os.ReadFile(h.hostFile(host))
	if err != nil || json.Unmarshal(data, &out) != nil {
		return hostList{}
	}
	return out
}

// askList reads the list of an organization's host, when its time has come.
// after is how the refresh before it ended: a forge that asks to wait is
// or was silent is asked no more. A failure is said beside the list, and what it had stays.
func (h *Home) askList(ctx context.Context, org *app.Organization, kind string, after error) {
	host, now := org.Place.Host, time.Now()
	l := h.hostList(host)
	if l.Login != org.Login || l.Kind != kind {
		l = hostList{Login: org.Login, Kind: kind}
	}
	var w *app.ForgeWait
	if errors.As(after, &w) || errors.Is(after, app.ErrSilent) || ctx.Err() != nil || now.Before(l.Next) && l.Next.Before(now.Add(25*time.Hour)) {
		return
	}
	s, err := readSettings()
	if err != nil {
		return
	}
	var of []string // of every folder: they share the list
	for _, o := range s.Organizations {
		if strings.EqualFold(o.at().Host, host) {
			of = append(of, strings.ToLower(o.at().Path)+"/")
		}
	}
	slices.Sort(of)
	of = slices.Compact(of)
	ctx, end := app.Hurried(ctx)
	defer end()
	ctx, stop := context.WithTimeout(ctx, listPatience)
	defer stop()
	since := l.Since
	if now.Sub(l.Whole) > wholeEach || !slices.Equal(of, l.For) {
		since = ""
	}
	got, err := org.Notices(ctx, since)
	switch {
	case errors.Is(ctx.Err(), context.Canceled) && errors.Is(app.Waited(ctx, err), context.Canceled):
		return // a person stopped it
	case err != nil:
		err = app.Waited(ctx, err)
		if l.Next = now.Add(time.Minute); errors.As(err, &w) && w.Until.After(l.Next) {
			l.Next = w.Until
		}
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.New(host + " did not answer in " + listPatience.String())
		}
		l.Problem = app.PlainLine(app.NoCredentials(err.Error()))
	default:
		l.Problem, l.Read, l.Next = "", now, now.Add(got.Wait)
		if !got.Same {
			l.Items, l.Others, l.Cut, l.Since, l.Whole, l.For = nil, 0, got.Cut, got.Since, now, of
			for _, n := range got.Items {
				if _, ok := issues.NewPlace(host, n.Path); !ok {
					continue
				} else if !slices.ContainsFunc(of, func(p string) bool { return strings.HasPrefix(strings.ToLower(n.Path), p) }) {
					l.Others++
					continue
				}
				l.Items = append(l.Items, n)
			}
		}
	}
	if data, err := json.Marshal(l); err == nil {
		_ = replace(h.hostFile(host), data) // one that isn't kept is asked again
	}
}

// dropLists forgets the lists of hosts that no organization is of any more.
func (h *Home) dropLists(host string) {
	s, err := readSettings()
	if err == nil && !slices.ContainsFunc(s.Organizations, func(o Organization) bool { return strings.EqualFold(o.at().Host, host) }) {
		_ = os.Remove(h.hostFile(host))
	}
}

// ForgeList is the state of a host's list, as a page shows it.
type ForgeList struct {
	Host    string    `json:"host"`
	URL     string    `json:"url"`               // the list's own page
	Read    time.Time `json:"read"`              // zero: never
	Problem string    `json:"problem,omitempty"` // why it did not come the last time
	Others  int       `json:"others"`            // new items of repositories that are in no organization of this folder
	Cut     bool      `json:"cut,omitempty"`     // the forge has more than home reads
}

// noticeID is what the read marks call an item of a list.
func noticeID(host string, n forge.Notice) string {
	return "list:" + strings.ToLower(host) + ":" + n.ID + ":" + strconv.FormatInt(n.Updated.UnixNano(), 10)
}

func listAddress(host, kind string, n forge.Notice) (address, url string) {
	mark, at := "#", "/issues/"
	if kind == "gitlab" {
		at = "/-/issues/"
	}
	switch {
	case n.Pull && kind == "gitlab":
		mark, at = "!", "/-/merge_requests/"
	case n.Pull && kind == "forgejo":
		at = "/pulls/"
	case n.Pull:
		at = "/pull/"
	}
	number := strconv.Itoa(n.Number)
	// made here from the host that the person named: no address that a
	// forge says is opened
	return host + "/" + n.Path + mark + number, strings.TrimSuffix(app.CloneURL(host, n.Path), ".git") + at + number
}

// withLists adds what the forges' lists have. An issue that home shows as
// new is there once: with what waits for you, or in the news.
func (h *Home) withLists(out *Rows) {
	out.OnForges, out.ForgeLists = []News{}, []ForgeList{}
	_, all, err := h.organizations()
	if err != nil {
		return
	}
	news := map[string]bool{}
	for _, n := range out.News {
		news[strings.ToLower(n.Address)] = true
	}
	seen := h.marks()
	done := map[string]bool{}
	for _, o := range all {
		host := o.at().Host
		if done[host] {
			continue
		}
		done[host] = true
		l := h.hostList(host)
		if l.Read.IsZero() && l.Problem == "" {
			continue
		}
		url := strings.TrimSuffix(app.CloneURL(host, "notifications"), ".git")
		if l.Kind == "gitlab" {
			url = strings.TrimSuffix(app.CloneURL(host, "dashboard/todos"), ".git")
		}
		state := ForgeList{Host: host, URL: url, Read: l.Read, Problem: l.Problem, Others: l.Others, Cut: l.Cut}
		marks := seen.Of("@" + strings.ToLower(l.Login)).Events
		by := map[string]*News{} // a merge request can have several to-dos
		var order []*News
		for _, n := range l.Items {
			id := noticeID(host, n)
			if _, read := marks[id]; read {
				continue
			}
			in := slices.ContainsFunc(all, func(o Organization) bool {
				return o.at().Host == host && strings.HasPrefix(strings.ToLower(n.Path), strings.ToLower(o.at().Path)+"/")
			})
			if _, ok := issues.NewPlace(host, n.Path); !ok {
				continue
			} else if !in {
				state.Others++
				continue
			}
			address, url := listAddress(host, l.Kind, n)
			if !n.Pull && news[strings.ToLower(address)] {
				continue
			}
			row := by[address]
			if row == nil {
				row = &News{Repository: host + "/" + n.Path, ID: address, Address: address, Title: app.PlainLine(n.Title), Who: []string{}, URL: url}
				by[address], order = row, append(order, row)
			}
			if !slices.Contains(strings.Split(row.What, ", "), n.What) {
				row.What = strings.TrimPrefix(row.What+", "+n.What, ", ")
			}
			if who := app.PlainLine(n.Who); who != "" && !slices.Contains(row.Who, who) {
				row.Who = append(row.Who, who)
			}
			if n.Updated.After(row.At) {
				row.At = n.Updated
			}
			row.Events = append(row.Events, id)
		}
		for _, row := range order {
			out.OnForges = append(out.OnForges, *row)
		}
		out.ForgeLists = append(out.ForgeLists, state)
	}
	slices.SortStableFunc(out.OnForges, func(a, b News) int { return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Address, b.Address)) })
	for i := range out.Waits {
		w := &out.Waits[i]
		if !w.Yours || w.New != nil {
			continue
		}
		if j := slices.IndexFunc(out.OnForges, func(n News) bool { return strings.EqualFold(n.Address, w.Address) }); j >= 0 {
			out.OnForges[j].Waits, w.New = true, &out.OnForges[j]
		}
	}
}

// listMarks are the marks of what was read of the lists: the items that a
// page shows, by their ids, and the issues read in a board of this computer.
// until is the time of the last event read of an address: an item that is
// more than a minute later says something that the board did not have, and stays new.
func (h *Home) listMarks(items []ReadItem, until map[string]int64) (marks []app.SeenMark) {
	_, all, _ := h.organizations()
	done := map[string]bool{}
	for _, o := range all {
		host := o.at().Host
		if done[host] {
			continue
		}
		done[host] = true
		l := h.hostList(host)
		if l.Login == "" {
			continue
		}
		for _, n := range l.Items {
			address, _ := listAddress(host, l.Kind, n)
			id := noticeID(host, n)
			at, read := until[strings.ToLower(address)]
			read = read && !n.Pull && n.Updated.Unix() <= at+sameMoment
			for _, x := range items {
				read = read || strings.EqualFold(x.ID, address) && (x.Events == nil || slices.Contains(x.Events, id))
			}
			if read {
				marks = append(marks, app.SeenMark{By: "@" + strings.ToLower(l.Login), Issue: id, Events: []string{id}, Until: time.Now().Add(listedFor).Unix()})
			}
		}
	}
	return marks
}

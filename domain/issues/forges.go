package issues

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// reading is what turning rows into issues reads once: the counter, and
// the sync entities' records (docs/spec/sync.md, Records). now marks, in
// a thread, what waits for a forge: not on a board as it was then.
type reading struct {
	cnt  *Counter
	recs map[string][]bsync.Record // nil when kept is set
	kept *keptSource               // the kept file, read as asked
	sum  string                    // the sync entities' versions, for a cache's key
	now  bool
}

// reading is the board's counter and records. Records that don't read
// are told to notice: the issues show without their forges.
func (s *Service) reading(ctx context.Context, notice Notice, now bool) reading {
	o, _ := ctx.Value(readOnceKey{}).(*readOnce)
	if o == nil {
		return s.read1(ctx, notice, now)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if rd, ok := o.kept[now]; ok {
		return rd
	}
	rd := s.read1(ctx, notice, now)
	o.kept[now] = rd
	return rd
}

// ReadOnce marks ctx as many reads that write nothing (a batch of
// lists): the counter and the forges' records are read once for all of
// them, where each list read them again.
func ReadOnce(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnceKey{}, &readOnce{kept: map[bool]reading{}})
}

type readOnceKey struct{}

type readOnce struct {
	mu      sync.Mutex
	kept    map[bool]reading // by now
	version *string          // the board's, for the kept list (Service.version)
}

func (s *Service) read1(ctx context.Context, notice Notice, now bool) (rd reading) {
	rd = reading{cnt: s.counter(ctx, notice), now: now}
	defer func() { // the counter's GitHub repository, from the records too
		if rd.cnt != nil {
			c := s.withRepo(*rd.cnt, rd)
			rd.cnt = &c
		}
	}()
	heads, err := s.Board.Store().Heads(ctx, bsync.Kind.Name())
	if err == nil && len(heads) == 0 {
		return rd
	}
	if err == nil {
		var b strings.Builder
		for _, h := range heads {
			b.WriteString(h.ID + " " + h.Version + "\n")
		}
		rd.sum = b.String()
		if recs, ok := s.Records.at(rd.sum); ok {
			rd.recs = recs
			return rd
		}
		if p := s.keptPath(); p != "" {
			if k, err := openKeptFile(p, rd.sum); err == nil {
				// spike: without ReadOnce, each reading opens the file again;
				// the fallback holds this call's ctx (a CLI process's).
				if s.Records == nil || !s.Records.Whole { // a process reads what it needs
					sum := rd.sum
					rd.kept = &keptSource{k: k, fallback: func() map[string][]bsync.Record {
						recs, _ := s.fromEntities(ctx, sum, notice)
						return recs
					}}
					return rd
				}
				// the server keeps the whole set, never a part of it
				recs, err := k.all()
				k.close()
				if err == nil {
					rd.recs = recs
					s.Records.keep(rd.sum, recs)
					return rd
				}
			}
		}
		rd.recs, err = s.fromEntities(ctx, rd.sum, notice)
	}
	if err != nil && notice != nil {
		notice("the sync records: %v; the issues show without their forges", err)
	}
	return rd
}

// fromEntities reads the records from the sync entities, and keeps them
// (in memory and on disk) when every entity read and no number was left
// aside.
func (s *Service) fromEntities(ctx context.Context, sum string, notice Notice) (map[string][]bsync.Record, error) {
	broken := false
	recs, err := bsync.Records(ctx, s.Board, func(id kernel.ID, err error) {
		broken = true
		if notice != nil {
			notice("sync %s: %v", id, err)
		}
	})
	if err == nil {
		aside := cleanNumbers(recs, notice)
		if !broken {
			s.Records.keep(sum, recs)
			if !aside { // the next process tells them again
				s.keepOnDisk(sum, recs)
			}
		}
	}
	return recs, err
}

// links are the issue's records without Seen and Posted, for where it is.
func (rd reading) links(id string) []bsync.Record {
	if rd.kept != nil {
		return rd.kept.of(id, false)
	}
	return rd.recs[id]
}

// full are the issue's records whole, for what is pending.
func (rd reading) full(id string) []bsync.Record {
	if rd.kept != nil {
		return rd.kept.of(id, true)
	}
	return rd.recs[id]
}

// repo is repoWalk over every record.
func (rd reading) repo() string {
	if rd.kept != nil {
		return rd.kept.k.repo
	}
	return repoWalk(rd.recs)
}

// keptSource reads the kept file as a reading asks: a list the links of
// every issue in one read, a thread its issue's block alone. A read that
// fails reads the sync entities instead, once, and writes the file again.
type keptSource struct {
	k        *keptIndex
	fallback func() map[string][]bsync.Record
	mu       sync.Mutex
	fell     bool
	all      map[string][]bsync.Record // after a fallback
	linked   map[string][]bsync.Record
	ones     int // lookups that read one block
}

func (ks *keptSource) of(id string, full bool) []bsync.Record {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	if !ks.fell {
		var rs []bsync.Record
		var err error
		switch {
		case full || (ks.linked == nil && ks.ones < 64):
			// spike: a caller doesn't say it lists: the first 64 lookups
			// read their issue's block alone (show, new), then the links
			// section is read whole (ls, numbering). A landing passes the
			// intent instead.
			ks.ones++
			rs, err = ks.k.full(id)
		case ks.linked == nil:
			ks.linked, err = ks.k.links()
			rs = ks.linked[id]
		default:
			rs = ks.linked[id]
		}
		if err == nil {
			return rs
		}
		ks.fell, ks.all = true, ks.fallback()
	}
	return ks.all[id]
}

// cleanNumbers leaves aside a record's forge number that isn't one, and
// says whether it left any.
func cleanNumbers(all map[string][]bsync.Record, notice Notice) (aside bool) {
	for _, recs := range all {
		for i, r := range recs {
			if r.Number != "" && !isNumber(r.Number) {
				aside = true
				if notice != nil {
					notice("sync %s: issue %s's forge number %q isn't one, left aside", r.Forge, r.Issue, r.Number)
				}
				recs[i].Number = ""
			}
		}
	}
	return aside
}

// KeptRecords are the sync entities' records as read1 last read them, by
// their heads' sum: each thread, follow and list read them whole again
// (~200 ms on a board of a thousand synced issues). Shared: no reader
// changes them. A read that found an entity broken keeps nothing, so it
// says so again.
// ponytail: kept whole by the sync heads' sum; a forge number left aside
// is told on the read that kept them, not on each request.
type KeptRecords struct {
	// Whole: a long-lived process (the server) reads the kept file whole
	// and keeps it; a CLI process reads only what it needs of it, and
	// keeps nothing it read from there.
	// spike: set by the server after app.Open; a landing says it in
	// app.Options.
	Whole bool
	mu    sync.Mutex
	sum   string
	recs  map[string][]bsync.Record
}

func (k *KeptRecords) at(sum string) (map[string][]bsync.Record, bool) {
	if k == nil {
		return nil, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.recs, k.sum != "" && k.sum == sum
}

func (k *KeptRecords) keep(sum string, recs map[string][]bsync.Record) {
	if k == nil {
		return
	}
	k.mu.Lock()
	k.sum, k.recs = sum, recs
	k.mu.Unlock()
}

// The kept file holds the records read1 last kept, by their heads' sum,
// in the disposable view's folder: a CLI process starts cold, and reading
// every sync entity again cost it ~80 ms on 20,000 synced issues. A
// missing, unreadable or other sum's file is read past, never an error
// (recfile.go).

// keptVersion is the file's: change it with Record or the records' fold.
const keptVersion = 2

func (s *Service) keptPath() string {
	if s.Folder == "" {
		return ""
	}
	return filepath.Join(s.Folder, "v2", "records.bin")
}

// keepOnDisk writes the file through a temporary one and a rename: a
// reader sees the old file or the new one. A failed write keeps nothing.
func (s *Service) keepOnDisk(sum string, recs map[string][]bsync.Record) {
	p := s.keptPath()
	if p == "" {
		return
	}
	data := encodeKept(sum, recs)
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(p), "records-*.tmp")
	if err != nil {
		return
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
}

// forged sets where the issue is on forges, from its records, and its
// GitHub page: the first GitHub one's.
func (is *Issue) forged(recs []bsync.Record) {
	for _, r := range recs {
		n := r.Number
		if !isNumber(n) { // board data: anyone who can push refs/board/sync/* writes it
			n = lastNumber(r.URL)
		}
		f := Forge{Name: ForgeName(r.URL), URL: webURL(r.URL), Number: n, Sync: r.Forge}
		is.Forges = append(is.Forges, f)
		if f.Name == "GitHub" && is.GithubURL == "" {
			is.GithubURL = f.URL
		}
	}
}

// webURL is u when it is an absolute http(s) URL, else "": a record's URL
// travels through git, anyone who can push the board's refs writes it,
// and a client would make it a link (a javascript: one runs in the page).
func webURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || (!strings.EqualFold(p.Scheme, "https") && !strings.EqualFold(p.Scheme, "http")) {
		return ""
	}
	return u
}

// ForgeName is the forge a URL is on, as people name it: GitHub, GitLab
// (a gitlab.* host), else the host.
func ForgeName(u string) string {
	parsed, err := url.Parse(u)
	if err != nil {
		return u
	}
	switch host := parsed.Hostname(); {
	case host == "github.com":
		return "GitHub"
	case strings.HasPrefix(host, "gitlab."):
		return "GitLab"
	default:
		return host
	}
}

// lastNumber is the issue number ending a forge URL, if it ends with one.
func lastNumber(u string) string {
	if last := path.Base(u); isNumber(last) {
		return last
	}
	return ""
}

// isNumber says s is a forge number: digits only, at least one. A number
// read from board data goes in file names (NNN-slug.md), branch names
// and searches; anything else in it is refused where it is read.
func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// pending marks what hasn't reached the forge of r yet, from its record:
// a comment neither posted there nor pulled from it; a description or a
// comment there whose text git-board changed since (EditWas, the
// forge's); the latest title and status changes, and each label's, when
// git-board's value isn't the one last seen. A line comment never goes
// (isLocal), nor a label the sync holds off that forge (Held).
// ponytail: compares git-board's texts with the forge's as they are; one
// that came from another forge, whose #n and @ sync rewrites, shows as an
// edit waiting.
func (s *Service) pending(th *Thread, st *State, r bsync.Record, from map[int]*kernel.Origin, changed map[int][2][]string) {
	name := ForgeName(r.URL)
	_, key, _ := strings.Cut(r.URL, "://")
	held := func(l string) bool { return s.Held != nil && s.Held(key, l) }
	mark := func(i int) {
		if e := &th.Events[i]; !slices.Contains(e.Pending, name) {
			e.Pending = append(e.Pending, name)
		}
	}
	edit := func(e *Event, was string) {
		e.EditPending = append(e.EditPending, name)
		if e.EditWas == "" {
			e.EditWas = was
		}
	}
	title, status := -1, -1
	last := map[string]int{} // a label -> its last change's event
	for i := range th.Events {
		e := &th.Events[i]
		switch e.Kind {
		case "created":
			if was, ok := r.Seen["body"]; ok && was != st.Body {
				edit(e, was)
			}
		case "comment":
			if isLocal(e.Meta) {
				continue
			}
			fc := r.Posted[e.ID]
			if o := from[i]; fc == "" && o != nil && bsync.StateID(o.Forge) == r.Forge {
				fc = strings.TrimPrefix(o.Event, "comment:")
			}
			if fc == "" {
				mark(i)
			} else if was, ok := r.Seen["comment:"+fc]; ok && was != e.Body {
				edit(e, was)
			}
		case "title":
			title = i
		case "status":
			status = i
		case "labels":
			for _, l := range slices.Concat(changed[i][0], changed[i][1]) {
				last[l] = i
			}
		}
	}
	if title >= 0 && st.Title != r.Seen["title"] {
		mark(title)
	}
	if status >= 0 && string(st.Status) != r.Seen["status"] {
		mark(status)
	}
	seen := map[string]bool{}
	for l := range strings.SplitSeq(r.Seen["labels"], "\n") {
		seen[l] = l != ""
	}
	for l, i := range last {
		if !isAssigneeLabel(l) && !held(l) && slices.Contains(st.Labels, l) != seen[l] {
			mark(i)
		}
	}
}

// isLocal says a comment stays in git-board: a line comment, its review:*
// metadata.
func isLocal(meta map[string]string) bool {
	for k := range meta {
		if strings.HasPrefix(k, "review:") {
			return true
		}
	}
	return false
}

func isAssigneeLabel(l string) bool { return strings.HasPrefix(strings.ToLower(l), "assignee:") }

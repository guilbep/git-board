package issues

import (
	"bufio"
	"context"
	"encoding/gob"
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
	recs map[string][]bsync.Record
	sum  string // the sync entities' versions, for a cache's key
	now  bool
	// texts: the records hold Seen and Posted, which pending reads
	texts bool
}

// readKey is what a reading was asked for: texts asks for each record's
// Seen and Posted too, which only a thread's pending marks read.
type readKey struct{ now, texts bool }

// reading is the board's counter and records. Records that don't read
// are told to notice: the issues show without their forges. Without
// texts the records may lack Seen and Posted.
func (s *Service) reading(ctx context.Context, notice Notice, now, texts bool) reading {
	o, _ := ctx.Value(readOnceKey{}).(*readOnce)
	if o == nil {
		return s.read1(ctx, notice, now, texts)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if rd, ok := o.kept[readKey{now, true}]; ok {
		return rd
	}
	if rd, ok := o.kept[readKey{now, texts}]; ok {
		return rd
	}
	rd := s.read1(ctx, notice, now, texts)
	o.kept[readKey{now, texts}] = rd
	return rd
}

// ReadOnce marks ctx as many reads that write nothing (a batch of
// lists): the counter and the forges' records are read once for all of
// them, where each list read them again.
func ReadOnce(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnceKey{}, &readOnce{kept: map[readKey]reading{}})
}

type readOnceKey struct{}

type readOnce struct {
	mu      sync.Mutex
	kept    map[readKey]reading
	version *string // the board's, for the kept list (Service.version)
}

func (s *Service) read1(ctx context.Context, notice Notice, now, texts bool) (rd reading) {
	rd = reading{cnt: s.counter(ctx, notice), now: now, texts: texts}
	defer func() { // the counter's GitHub repository, from the records too
		if rd.cnt != nil {
			c := s.withRepo(*rd.cnt, rd.recs)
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
		if recs, ok := s.keptOnDisk(rd.sum, texts); ok {
			rd.recs = recs
			// spike: a links-only hit is never kept in s.Records (a
			// partial set isn't the board's), so a server that only lists
			// decodes links.gob on each request until a thread read keeps
			// the whole set or the sum changes.
			if texts {
				s.Records.keep(rd.sum, recs)
			}
			return rd
		}
		broken := false
		rd.recs, err = bsync.Records(ctx, s.Board, func(id kernel.ID, err error) {
			broken = true
			if notice != nil {
				notice("sync %s: %v", id, err)
			}
		})
		if err == nil {
			aside := cleanNumbers(rd.recs, notice)
			if !broken {
				s.Records.keep(rd.sum, rd.recs)
				if !aside { // the next process tells them again
					s.keepOnDisk(rd.sum, rd.recs)
				}
			}
		}
	}
	if err != nil && notice != nil {
		notice("the sync records: %v; the issues show without their forges", err)
	}
	return rd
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
	mu   sync.Mutex
	sum  string
	recs map[string][]bsync.Record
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

// keptHead heads the files the records read1 last kept, by their heads'
// sum, in the disposable view's folder: a CLI process starts cold, and
// reading every sync entity again cost it ~80 ms on 20,000 synced issues.
// Each file is two gob values, this head then its part, so another sum's
// or another binary's file is read past before its part decodes. The
// links file holds the records without Seen and Posted, the texts file
// those, record by record: a list reads the links alone. A missing,
// unreadable or other sum's file is read past, never an error.
type keptHead struct {
	Version int // keptVersion: another binary's file is read past
	Sum     string
}

// keptTexts are a record's texts, in the texts file.
type keptTexts struct{ Seen, Posted map[string]string }

// spike: main's records.json is left in the folder, never removed.
// spike: the two files are one pair by their head's sum alone; the texts
// are matched to the links by issue and index, checked by length only.
//
// keptVersion is the files': change it with Record or the records' fold.
const keptVersion = 3

func (s *Service) keptPath(name string) string {
	if s.Folder == "" {
		return ""
	}
	return filepath.Join(s.Folder, "v2", name)
}

// keptPart decodes the part of the file name kept for sum into v.
func (s *Service) keptPart(name, sum string, v any) bool {
	p := s.keptPath(name)
	if p == "" {
		return false
	}
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	d := gob.NewDecoder(bufio.NewReaderSize(f, 1<<16))
	var h keptHead
	return d.Decode(&h) == nil && h.Version == keptVersion && h.Sum == sum && d.Decode(v) == nil
}

func (s *Service) keptOnDisk(sum string, texts bool) (map[string][]bsync.Record, bool) {
	// spike: gob decodes an empty Seen or Posted as nil; every reader
	// only looks keys up, so nil and empty read the same.
	var recs map[string][]bsync.Record
	if !s.keptPart("links.gob", sum, &recs) || recs == nil {
		return nil, false
	}
	if !texts {
		return recs, true
	}
	var ts map[string][]keptTexts
	if !s.keptPart("texts.gob", sum, &ts) || len(ts) != len(recs) {
		return nil, false
	}
	for id, rs := range recs {
		t := ts[id]
		if len(t) != len(rs) {
			return nil, false
		}
		for i := range rs {
			rs[i].Seen, rs[i].Posted = t[i].Seen, t[i].Posted
		}
	}
	return recs, true
}

// keepOnDisk writes the texts file, then the links one, each through a
// temporary file and a rename: a reader sees each old or new, and reads
// past a pair whose sums differ. A failed write keeps nothing.
func (s *Service) keepOnDisk(sum string, recs map[string][]bsync.Record) {
	links := make(map[string][]bsync.Record, len(recs))
	ts := make(map[string][]keptTexts, len(recs))
	for id, rs := range recs {
		l, t := make([]bsync.Record, len(rs)), make([]keptTexts, len(rs))
		for i, r := range rs {
			t[i] = keptTexts{r.Seen, r.Posted}
			r.Seen, r.Posted = nil, nil
			l[i] = r
		}
		links[id], ts[id] = l, t
	}
	if s.keepPart("texts.gob", sum, ts) {
		s.keepPart("links.gob", sum, links)
	}
}

func (s *Service) keepPart(name, sum string, v any) bool {
	p := s.keptPath(name)
	if p == "" || os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(p), "records-*.tmp")
	if err != nil {
		return false
	}
	w := bufio.NewWriterSize(f, 1<<16)
	e := gob.NewEncoder(w)
	err = errors.Join(e.Encode(keptHead{Version: keptVersion, Sum: sum}), e.Encode(v), w.Flush(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err == nil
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

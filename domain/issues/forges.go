package issues

import (
	"context"
	"encoding/json"
	"maps"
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

// CameIn is how many changes the last whole sync brought into each issue, by
// the forge's sync entity and the issue's id. Mark moves with them.
type CameIn struct {
	Mark string
	Of   map[kernel.ID]map[string]int
}

// reading is what turning rows into issues reads once: the counter, and
// the sync entities' records (docs/spec/sync.md, Records). now marks, in
// a thread, what waits for a forge: not on a board as it was then.
type reading struct {
	cnt  *Counter
	recs map[string][]bsync.Record // read whole: in memory, or from the entities
	kept *keptRows                 // else read from the view as asked
	sum  string                    // the sync entities' versions, for a cache's key
	left map[kernel.ID]string      // the forges the last sync left out (Service.Left), read with now
	came CameIn                    // what the last sync brought in (Service.CameIn), idem
	off  map[string][]string       // where the last sync kept something off (Service.KeptOff), idem
	now  bool
	// seals reads the signatures of a thread, read with now
	seals Seals
	bare  bool // of reads none: a list's forges come later (ListLate)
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
	if now && s.Left != nil {
		rd.left = s.Left(ctx)
	}
	if now && s.CameIn != nil {
		rd.came = s.CameIn(ctx)
	}
	if now && s.KeptOff != nil {
		rd.off = s.KeptOff(ctx)
	}
	if now {
		rd.seals = s.seals(ctx)
	}
	defer func() { // the counter's GitHub repository, from the records too
		if rd.cnt != nil {
			c := s.withRepo(*rd.cnt, rd.repo)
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
		if s.RecordRows != nil && !s.Long { // read from the view as asked, the entities on a miss
			// the rows are read with read1's ctx: a reading lives within
			// one command
			rd.kept = &keptRows{ctx: ctx, s: s, notice: notice, sum: rd.sum, of: map[string][]bsync.Record{}}
			return rd
		}
		if recs, ok := s.wholeRows(ctx, rd.sum); ok { // a long-lived process: once per sum
			s.Records.keep(rd.sum, recs)
			rd.recs = recs
			return rd
		}
		rd.recs, err = s.entities(ctx, notice, rd.sum)
	}
	if err != nil && notice != nil {
		notice("the sync records: %v; the issues show without their forges", err)
	}
	return rd
}

// entities are the records read from every sync entity, kept in memory
// and in the view when none was broken.
func (s *Service) entities(ctx context.Context, notice Notice, sum string) (map[string][]bsync.Record, error) {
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
				s.keepRows(ctx, sum, recs)
			}
		}
	}
	return recs, err
}

// of are an issue's records; texts says Seen and Posted are wanted too,
// else they may be left out.
func (rd reading) of(id string, texts bool) []bsync.Record {
	if rd.bare {
		return nil
	}
	if rd.kept == nil {
		return rd.recs[id]
	}
	return rd.kept.records(id, texts)
}

// links are every issue's records, Seen and Posted maybe left out: read
// once before many of.
func (rd reading) links() map[string][]bsync.Record {
	if rd.kept == nil {
		return rd.recs
	}
	return rd.kept.links()
}

// repo is the one GitHub repository the records link to, or "".
func (rd reading) repo() string {
	if rd.kept == nil {
		return oneRepo(rd.recs)
	}
	return rd.kept.repo()
}

// keptRows reads the records kept in the view (RecordRows) as they are
// asked for: one issue's for a thread, every issue's links for a list.
// The first miss (none kept, another sum's, an error) reads the sync
// entities whole, and keeps them again.
type keptRows struct {
	ctx    context.Context
	s      *Service
	notice Notice
	sum    string

	mu    sync.Mutex
	whole map[string][]bsync.Record // read from the entities, after a miss
	all   map[string][]bsync.Record // every issue's links, without texts
	of    map[string][]bsync.Record // issues read with their texts
	read  bool                      // whole was tried
}

// recordsVersion is the rows': change it with Record or the records' fold.
const recordsVersion = 1

// ponytail: all or nothing: any one read's error reads every entity
// again and rewrites every row; repair by issue if misses show in the
// measures.
func (k *keptRows) miss() map[string][]bsync.Record {
	if !k.read {
		k.read = true
		var err error
		if k.whole, err = k.s.entities(k.ctx, k.notice, k.sum); err != nil && k.notice != nil {
			k.notice("the sync records: %v; the issues show without their forges", err)
		}
	}
	return k.whole
}

func (k *keptRows) records(id string, texts bool) []bsync.Record {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.read {
		return k.whole[id]
	}
	if k.all != nil && !texts {
		return k.all[id]
	}
	if recs, ok := k.of[id]; ok {
		return recs
	}
	rows, ok := k.s.RecordRows.RecordsOf(k.ctx, recordsVersion, k.sum, id)
	if !ok {
		return k.miss()[id]
	}
	var recs []bsync.Record
	for _, r := range rows {
		rec, ok := withTexts(r)
		if !ok {
			return k.miss()[id]
		}
		recs = append(recs, rec)
	}
	k.of[id] = recs
	return recs
}

// wholeRows are every record kept in the view at sum, texts included;
// false on a miss, or with no RecordRows.
func (s *Service) wholeRows(ctx context.Context, sum string) (map[string][]bsync.Record, bool) {
	if s.RecordRows == nil {
		return nil, false
	}
	rows, ok := s.RecordRows.RecordsAll(ctx, recordsVersion, sum)
	if !ok {
		return nil, false
	}
	recs := map[string][]bsync.Record{}
	for _, r := range rows {
		rec, ok := withTexts(r)
		if !ok {
			return nil, false
		}
		recs[r.Issue] = append(recs[r.Issue], rec)
	}
	return recs, true
}

// withTexts is a row as a record, its texts decoded.
func withTexts(r kernel.RecordRow) (bsync.Record, bool) {
	rec := record(r)
	var t recordTexts
	if json.Unmarshal(r.Texts, &t) != nil {
		return rec, false
	}
	rec.Seen, rec.Posted = t.Seen, t.Posted
	return rec, true
}

func (k *keptRows) links() map[string][]bsync.Record {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.read {
		return k.whole
	}
	if k.all != nil {
		return k.all
	}
	rows, ok := k.s.RecordRows.RecordLinks(k.ctx, recordsVersion, k.sum)
	if !ok {
		return k.miss()
	}
	k.all = map[string][]bsync.Record{}
	for _, r := range rows {
		k.all[r.Issue] = append(k.all[r.Issue], record(r))
	}
	return k.all
}

func (k *keptRows) repo() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.read {
		return oneRepo(k.whole)
	}
	repo, ok := k.s.RecordRows.RecordRepo(k.ctx, recordsVersion, k.sum)
	if !ok {
		return oneRepo(k.miss())
	}
	return repo
}

func record(r kernel.RecordRow) bsync.Record {
	return bsync.Record{LinkData: bsync.LinkData{Issue: r.Issue, ForgeID: r.ForgeID, Number: r.Number, URL: r.URL}, Forge: kernel.ID(r.Forge)}
}

// recordTexts are a record's texts, as a row keeps them.
type recordTexts struct {
	Seen   map[string]string
	Posted map[string]string
}

// keepRows replaces the view's records with recs, at sum. A failed write
// keeps nothing: the next process reads the entities again. Once kept,
// an older binary's records.json goes: nothing reads it.
func (s *Service) keepRows(ctx context.Context, sum string, recs map[string][]bsync.Record) {
	if s.RecordRows == nil {
		return
	}
	var rows []kernel.RecordRow
	for _, id := range slices.Sorted(maps.Keys(recs)) {
		for _, r := range recs[id] {
			texts, err := json.Marshal(recordTexts{Seen: r.Seen, Posted: r.Posted})
			if err != nil {
				return
			}
			rows = append(rows, kernel.RecordRow{Issue: id, Forge: string(r.Forge), ForgeID: r.ForgeID, Number: r.Number, URL: r.URL, Texts: texts})
		}
	}
	if s.RecordRows.PutRecords(ctx, recordsVersion, sum, oneRepo(recs), rows) == nil && s.Folder != "" && !s.ReadOnly {
		_ = os.Remove(filepath.Join(s.Folder, "v2", "records.json")) // missing is fine
	}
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
	posted := r.Posted
	if again := st.Again(); len(again) > 0 { // posted under another clone's id of the comment
		posted = maps.Clone(posted)
		for id, first := range again {
			if fc := posted[string(id)]; fc != "" && posted[string(first)] == "" {
				posted[string(first)] = fc
			}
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
			fc := posted[e.ID]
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

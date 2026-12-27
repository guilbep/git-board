package issuesync

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guilbep/git-board/forge"
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// plan is what reconciling an issue with its forge issue writes: the
// issue's pulled operations, in one pack; then the sync entity's, for what
// agrees, was pulled or was found; then the pushes, in sync.md's order.
type plan struct {
	ops, sops            []kernel.Op
	text, comments, rest []func(*pushing) error
	came                 int // the changes ops bring in (Options.CameIn)
	waits                int // the writes Options.May held
}

func (pl *plan) pushes() []func(*pushing) error { return slices.Concat(pl.text, pl.comments, pl.rest) }

// pushing is one issue's push under way. gone stops it: the forge issue is
// deleted, or confidential.
type pushing struct {
	p           *project
	is          *Issue
	fi          forge.Issue
	gone, wrote bool
}

var errNoAccount = errors.New("no account there")

// verdict is what the four cases say for one field.
type verdict int

const (
	agreed verdict = iota
	pullIt
	pushIt
)

// decide compares git-board's value g and the forge's f with last seen s.
// took says git-board took its value from this forge: it counts as last
// seen. Both changed, the later wins, the forge's at the same second.
func decide(g, f, s string, took bool, gt, ft int64) verdict {
	if took {
		s = g
	}
	switch {
	case g == f:
		return agreed
	case f == s:
		return pushIt
	case g == s:
		return pullIt
	case gt > ft:
		return pushIt
	default:
		return pullIt
	}
}

// movedOn says that a value here that the forge does not show was there
// already, once it was made here (at): shows says it of a last seen value of
// the field. The forge changed since, and its value is the later one. Only
// the records of clones that synced apart can hide that: one pulled the
// forge's change, and the order of the two logs puts the other's older
// change after it. Sent again, it would undo the forge's.
func (r *run) movedOn(p *project, issue, field string, at int64, shows func(seen string) bool) bool {
	return p.st.forked && slices.ContainsFunc(p.st.wasSeen(issue, field), func(w wasSeen) bool { return w.at >= at && shows(w.value) })
}

// changedAt is the forge's time of a field's last change.
func changedAt(fi forge.Issue, field string) int64 {
	if t := fi.Changed[field]; t != 0 {
		return t
	}
	return fi.Updated
}

// wrapLike gives a text the header and marker last seen had, the marker
// carrying keys, if sync posted it, or the fork's start, if the fork did:
// the fork's copies end without spaces or blank lines, so a text in its
// form does too. at is when the text was made: another text than seen has
// takes a stamp of its own, on a copy that has its key.
func wrapLike(seen, body, keys string, at int64, posted bool) string {
	w := bsync.Unwrap(seen)
	switch {
	case w.Forked():
		body = strings.TrimRight(body, " \t\r\n")
	case !posted || w.Marker == "":
		return body
	default:
		of, st := markerKey(w.Keys, "of"), markerKey(w.Keys, "at")
		if of != "" && body != w.Body {
			st = stampOf(w.ID, body, at)
		}
		w.Mark(joined(keys, of, st)) // a copy posted without them stays so
	}
	w.Body = body
	return w.String()
}

// replyTo is the comment a comment replies to, as Options.ReplyTo says.
func (r *run) replyTo(meta map[string]string) string {
	if r.opt.ReplyTo == nil {
		return ""
	}
	return r.opt.ReplyTo(meta)
}

// post posts a comment: on a forge with threads, a reply to the forge
// comment to, when there is one and it is still there.
func (r *run) post(fw forge.Forge, ref forge.Ref, to, body string) (forge.Comment, error) {
	if rp, ok := fw.(forge.Replier); ok && to != "" {
		if fc, err := rp.Reply(r.ctx, ref, to, body); !errors.Is(err, forge.ErrNotFound) {
			return fc, err
		}
	}
	return fw.CreateComment(r.ctx, ref, body)
}

// carry is what a comment's marker carries, as Options.Carry says.
func (r *run) carry(meta map[string]string) string {
	if r.opt.Carry == nil {
		return ""
	}
	return r.opt.Carry(meta)
}

// plain is a text as git-board keeps it: without the fork's start.
func plain(text string) string {
	if w := bsync.Unwrap(text); w.Forked() {
		return w.Body
	}
	return text
}

// forkText is what of a text in the fork's form compares: its body,
// without the space at its end, which the fork trimmed and a forge's edit
// may add.
func forkText(text string) string { return strings.TrimRight(plain(text), " \t\r\n") }

// textField is one text field to compare: cur is git-board's value, g it
// in the forge's form, f the forge's; ch git-board's last change, ft the
// forge's; guard the origins that keep it from a push besides ch's. pullOp
// is the issue's operation taking v, write the forge's.
type textField struct {
	name, cur, g, f string
	posted          bool // sync posted it, with its marker
	ch              Change
	ft              int64
	guard           []*kernel.Origin
	pullOp          func(v string) kernel.Op
	restore         func(f string) []kernel.Op // a pull's ops besides the text's; nil for none
	write           func(fw forge.Forge, v string) error
	says            Write // the push, described
}

// plan compares is with fi, as sync.md's four cases say. who gives the
// persons of fi's authors; it is nil for a virtual fi, which finds nothing.
func (r *run) plan(p *project, is *Issue, fi forge.Issue, who map[string]string, pull, push bool) (*plan, error) {
	pl := &plan{}
	key, now := p.key, r.now
	seen := p.st.seen[is.ID]
	a := who[fi.Author.ID]
	ev := "issue:" + fi.ID
	rec := func(field, value string) kernel.Op { return seenOp(is.Author, time.Now().Unix(), is.ID, field, value) }
	refused := func(field, value string) bool { return p.st.refused[[3]string{is.ID, field, value}] }

	// text compares one text field. A pull that would change nothing
	// writes nothing.
	text := func(bucket *[]func(*pushing) error, t textField) {
		gv, fv, sv := t.g, t.f, seen[t.name]
		if sv != fv && withoutCopyKeys(sv) == withoutCopyKeys(fv) { // an older git-board took the keys out: no edit
			sv, t.g = fv, wrapLike(fv, bsync.Unwrap(t.g).Body, bsync.Unwrap(withoutCopyKeys(t.g)).Keys, t.ch.Time, t.posted)
			gv = t.g
		}
		if gv != fv && withoutCopyKeys(gv) == withoutCopyKeys(fv) { // the text is there, whenever it was made
			gv, t.g = fv, fv
		}
		if bsync.Unwrap(sv).Forked() {
			gv, fv, sv = forkText(gv), forkText(fv), forkText(sv)
		}
		took := origin(t.ch) == key
		if !took && gv != fv && r.movedOn(p, is.ID, t.name, t.ch.Time, func(v string) bool { return v == t.g }) {
			took = true
		}
		v := decide(gv, fv, sv, took, t.ch.Time, t.ft)
		if v == pullIt && p.way == bsync.Push { // a backup takes nothing: its own edit is put back
			v, p.putBack[is.ID] = pushIt, true
		}
		over := v == pushIt && fv != sv // the push writes over the forge's own edit
		if over && p.older[is.ID] == nil {
			p.older[is.ID] = map[string]bool{}
		}
		if over {
			p.older[is.ID][t.name] = true
		} else {
			delete(p.older[is.ID], t.name)
		}
		switch v {
		case agreed:
			if seen[t.name] != t.f {
				pl.sops = append(pl.sops, seenOp(is.Author, now, is.ID, t.name, t.f))
			}
		case pullIt:
			if !pull {
				return
			}
			v := t.f
			if w := bsync.Unwrap(t.f); t.posted && w.Marker != "" || w.Forked() {
				v = w.Body
			}
			if v != t.cur {
				pl.came++
			}
			if v != t.cur || origin(t.ch) != key {
				pl.ops = append(pl.ops, t.pullOp(v))
			}
			if t.restore != nil {
				pl.ops = append(pl.ops, t.restore(t.f)...)
			}
			if seen[t.name] != t.f {
				pl.sops = append(pl.sops, seenOp(is.Author, now, is.ID, t.name, t.f))
			}
		case pushIt:
			if !push || r.blocked(p, is.ID, append(t.guard, t.ch.Origin)...) || refused(t.name, t.g) {
				return
			}
			if !r.may(t.says) {
				pl.hold(p, is, over)
				return
			}
			*bucket = append(*bucket, func(x *pushing) error {
				return r.send(x, t.ch.Author, t.name, []string{t.g}, []Write{t.says}, func(fw forge.Forge) ([]kernel.Op, error) {
					err := t.write(fw, t.g)
					if err == nil {
						delete(p.older[is.ID], t.name)
					}
					return []kernel.Op{rec(t.name, t.g)}, err
				})
			})
		}
	}

	// An issue linked here whose create isn't from here was created here
	// by sync, with its marker.
	posted := is.Origin == nil || is.Origin.Forge != key
	ch := is.Changes
	text(&pl.text, textField{name: "title", cur: is.Title, g: r.form(p, is.Title, origin(ch["title"]), true), f: fi.Title,
		ch: ch["title"], ft: changedAt(fi, "title"),
		pullOp: func(v string) kernel.Op { return from(SetTitle(a, v), key, ev, changedAt(fi, "title")) },
		write:  func(fw forge.Forge, v string) error { return fw.SetTitle(r.ctx, fi.Ref(), v) },
		says:   writeOf(p, is, WriteChange, "title", fi.Title, is.Title)})
	titled := len(pl.text)
	text(&pl.text, textField{name: "body", cur: is.Body, g: wrapLike(seen["body"], r.form(p, is.Body, origin(ch["body"]), false), "", 0, posted), f: fi.Body,
		posted: posted, ch: ch["body"], ft: changedAt(fi, "body"),
		pullOp: func(v string) kernel.Op { return from(EditText(a, is.BodyOp, v), key, ev, changedAt(fi, "body")) },
		write:  func(fw forge.Forge, v string) error { return fw.SetBody(r.ctx, fi.Ref(), v) },
		says:   writeOf(p, is, WriteChange, "body", bare(fi.Body), is.Body)})
	if len(pl.text) > titled && r.opt.Published != nil { // the body is pushed
		r.planPublished(pl, p, is, fi, bsync.Unwrap(fi.Body).Body)
	}
	text(&pl.rest, textField{name: "status", cur: string(is.Status), g: string(is.Status), f: fi.Status,
		ch: ch["status"], ft: changedAt(fi, "status"),
		pullOp: func(v string) kernel.Op {
			return from(SetStatus(a, Status(v)), key, ev, changedAt(fi, "status"))
		},
		write: func(fw forge.Forge, v string) error { return fw.SetStatus(r.ctx, fi.Ref(), v) },
		says:  writeOf(p, is, WriteChange, "status", fi.Status, string(is.Status))})

	pullAdd, pullRemove := r.planLabels(pl, p, is, fi, pull, push)
	if len(pullAdd)+len(pullRemove) > 0 {
		pl.came++
	}
	if r.pullsAssignees(p) {
		aAdd, aRemove := r.planAssignees(pl, p, is, fi, pull, push)
		if len(aAdd)+len(aRemove) > 0 {
			pl.came++
		}
		pullAdd, pullRemove = append(pullAdd, aAdd...), append(pullRemove, aRemove...)
	}
	if len(pullAdd) > 0 || len(pullRemove) > 0 {
		pl.ops = append(pl.ops, from(ChangeLabels(a, pullAdd, pullRemove), key, ev, changedAt(fi, "labels")))
	}

	// Comments: each forge comment is a git-board comment it was pulled
	// into, or one sync posted, found by its record or its marker; else it
	// is new.
	matched := map[string]bool{}
	comment := func(id string) *Comment {
		i := slices.IndexFunc(is.Comments, func(c Comment) bool { return c.ID == id })
		if i < 0 {
			return nil
		}
		return &is.Comments[i]
	}
	pulledFrom := kernel.Origin{Forge: key}
	for _, fc := range fi.Comments {
		field := "comment:" + fc.ID
		var c *Comment
		sent := false
		// a comment deleted here stays so: not pulled again, nor edited
		// (docs/adr/0019). The forge keeps its copy.
		pulledFrom.Event = field
		if slices.ContainsFunc(is.Removed, func(c Comment) bool { return c.Origin != nil && *c.Origin == pulledFrom }) {
			continue
		}
		if w := bsync.Unwrap(fc.Body); w.Kind == "comment" && is.IsRemoved(w.ID) && r.isSync(p, fc.Author) {
			continue
		}
		if cid, ok := p.st.postedBy[fc.ID]; ok {
			if c, sent = comment(is.commentID(cid)), true; c == nil {
				continue
			}
			if p.st.postedAs(is, c.ID) != fc.ID {
				// two clones each posted their copy: one is kept in step, and
				// the other stays as it is, for a person to delete
				matched[c.ID] = true
				if who != nil && pull {
					r.warn(fmt.Sprintf("%s has a comment twice on issue #%s, written by two clones that had not exchanged the board: %s. The sync leaves the second as it is", key, fi.Number, firstWords(c.Body)))
				}
				continue
			}
		} else if i := slices.IndexFunc(is.Comments, func(c Comment) bool {
			return c.Origin != nil && *c.Origin == kernel.Origin{Forge: key, Event: field}
		}); i >= 0 {
			c = &is.Comments[i]
		} else if w := bsync.Unwrap(fc.Body); who != nil && w.Kind == "comment" && r.isSync(p, fc.Author) {
			// posted, then stopped before its record
			c = comment(is.commentID(w.ID))
			_, stamped := stampTime(w)
			same := c != nil && fc.Edited == 0 && !stamped // what is there is what was sent, or was here
			if c == nil {
				c = r.twin(p, is, w, matched)
			}
			same = same || c != nil && r.form(p, c.Body, origin(ch["comment:"+c.ID]), false) == w.Body
			switch {
			case c == nil && (r.opt.ForgeOnly || fc.Time < r.opt.AdoptBefore):
				// its id never arrives: a forge-only copy has nowhere to
				// fetch it from, nor a board that started over after it
				// was posted, so the text is pulled as new (ADR 0002)
			case c == nil || matched[c.ID] || p.st.postedAs(is, c.ID) != "":
				continue
			default:
				sent = true
				pl.sops = append(pl.sops, postedOp(is.Author, now, is.ID, c.ID, fc.ID))
				if same {
					pl.sops = append(pl.sops, seenOp(is.Author, now, is.ID, field, fc.Body))
					seen = withSeen(seen, field, fc.Body)
				}
			}
		} else if w.Kind == "version" && r.isSync(p, fc.Author) {
			// a published version's note: sync's own, never a comment
			if p.st.posted[[2]string{is.ID, w.ID}] == "" {
				pl.sops = append(pl.sops, postedOp(is.Author, now, is.ID, w.ID, fc.ID), seenOp(is.Author, now, is.ID, field, fc.Body))
			}
			continue
		} else if who != nil {
			// a mirror the fork posted: git-board's copy of the original is
			// the forge's, recorded as posted. The original's text wins: last
			// seen is the forge's when it is the fork's copy, else git-board's.
			var copied bool
			if c, copied = r.mirrored(p, is, fc, matched); c != nil {
				v := fc.Body
				if !copied {
					v = r.form(p, c.Body, origin(ch["comment:"+c.ID]), false)
				}
				pl.sops = append(pl.sops, postedOp(is.Author, now, is.ID, c.ID, fc.ID), seenOp(is.Author, now, is.ID, field, v))
				seen = withSeen(seen, field, v)
			}
		}
		if c == nil {
			if pull {
				pl.came++
				pl.ops = append(pl.ops, from(NewComment(who[fc.Author.ID], plain(fc.Body)), key, field, fc.Time))
				pl.sops = append(pl.sops, seenOp(is.Author, now, is.ID, field, fc.Body))
				pl.sops = append(pl.sops, editedSeen(is.Author, now, is.ID, fc)...)
			}
			continue
		}
		matched[c.ID] = true
		cch := ch["comment:"+c.ID]
		cch.Time = r.madeAt(is, *c)
		like := seen[field]
		ft, written := fc.Time, sent && fc.Edited == 0 // written: sync wrote the text there
		if fc.Edited != 0 {
			ft = fc.Edited
		}
		// the time of a text that sync wrote is the text's own, not the one it
		// was sent at: sent late, it would win over a later one. A copy without
		// the key, seen here for the first time, was written by an older
		// git-board, which says no time: it counts as old. Once seen, another
		// text there can be a person's, and has the forge's time
		if w := bsync.Unwrap(fc.Body); sent && w.Marker != "" {
			if at, ok := stampTime(w); ok {
				ft, written = min(ft, at), true
			} else if like == "" && markerKey(w.Keys, "of") == "" && copyOf(*c) != "" {
				ft, written = fc.Time, true
			}
		}
		if sent && like == "" {
			// the other clone's copy, whose text isn't the one here: what the
			// two agreed on is in its records. A later text here goes out, and
			// an edit made there comes in; a text that sync wrote there comes
			// with those records, or from the forge it is of
			like = fc.Body
			if written && cch.Time <= ft {
				continue
			}
		}
		cid, fcID, ca := c.ID, fc.ID, who[fc.Author.ID]
		meta := c.Meta
		text(&pl.comments, textField{name: field, cur: c.Body, g: wrapLike(like, r.form(p, c.Body, origin(cch), false), r.carry(meta), cch.Time, sent), f: fc.Body,
			posted: sent, ch: cch, ft: ft, guard: []*kernel.Origin{c.Origin},
			pullOp: func(v string) kernel.Op { return from(EditText(ca, cid, v), key, field, ft) },
			restore: func(f string) []kernel.Op {
				if !sent || r.opt.Restore == nil {
					return nil
				}
				w := bsync.Unwrap(f)
				if m := r.opt.Restore(w.Keys, w.Marker != "", meta); len(m) > 0 {
					return []kernel.Op{from(SetMeta(ca, cid, m), key, field, ft)}
				}
				return nil
			},
			write: func(fw forge.Forge, v string) error { return fw.EditComment(r.ctx, fi.Ref(), fcID, v) },
			says:  writeOf(p, is, WriteEdit, "", bare(fc.Body), c.Body).about(*c)})
	}
	if push {
		waits := map[string]bool{} // the comments held
		for _, c := range is.Comments {
			if matched[c.ID] || p.st.postedAs(is, c.ID) != "" || (c.Origin != nil && c.Origin.Forge == key) ||
				(r.opt.Local != nil && r.opt.Local(c.Meta)) {
				continue
			}
			cch := ch["comment:"+c.ID]
			if r.blocked(p, is.ID, c.Origin, cch.Origin) {
				continue
			}
			body, field, cid := r.asPosted(p, is, c).String(), "comment:"+c.ID, c.ID
			if refused(field, body) {
				continue
			}
			// a reply waits with the comment it answers: sent before it, it
			// would be out of its thread for good
			says := writeOf(p, is, WriteComment, "", "", c.Body).about(c)
			if !r.may(says) || waits[r.replyTo(c.Meta)] {
				waits[c.ID] = true
				pl.hold(p, is, false)
				continue
			}
			pl.comments = append(pl.comments, func(x *pushing) error {
				if there, err := r.postedMeanwhile(x.p, is, cid); err != nil || there {
					return err
				}
				return r.send(x, c.Author, field, []string{body}, []Write{says}, func(fw forge.Forge) ([]kernel.Op, error) {
					fc, err := r.post(fw, fi.Ref(), x.p.st.postedAs(is, is.commentID(r.replyTo(c.Meta))), body)
					return []kernel.Op{postedOp(is.Author, time.Now().Unix(), is.ID, cid, fc.ID), rec("comment:"+fc.ID, body)}, err
				})
			})
		}
	}
	return pl, nil
}

// postedMeanwhile says that another clone's records, that came in since the
// run started, have the comment on p: under its id, or under that of the
// other clone's copy, which came in with them.
func (r *run) postedMeanwhile(p *project, is *Issue, comment string) (bool, error) {
	if err := p.st.refresh(r.ctx, r.s, p.key); err != nil || !p.st.moved {
		return false, err
	}
	now, err := LoadIssue(r.s, is.ID)
	if err != nil {
		return false, err
	}
	return p.st.postedAs(now, now.commentID(comment)) != "", nil
}

// asPosted is a comment as sync posts it on p.
func (r *run) asPosted(p *project, is *Issue, c Comment) bsync.Wrapped {
	w := bsync.Wrapped{Body: r.form(p, c.Body, origin(is.Changes["comment:"+c.ID]), false), Kind: "comment", ID: c.ID}
	if r.opt.Quote != nil {
		w.Quote = r.opt.Quote(is.ID, c)
	}
	keys := r.carry(c.Meta)
	if of := copyOf(c); of != "" {
		keys = joined(keys, of, stampOf(w.ID, w.Body, r.madeAt(is, c)))
	}
	w.Mark(keys)
	if _, direct := r.writer(p, c.Author); !direct {
		w.Header = r.header(c.Author, c.Time, c.Origin, is.ID)
	}
	return w
}

// twin is the comment of is, pulled from another forge, that a clone posted
// on p from its own copy, which isn't here yet: w's marker says of which
// comment (copyOf). Never by its words, which another comment can have.
func (r *run) twin(p *project, is *Issue, w bsync.Wrapped, matched map[string]bool) *Comment {
	of := markerKey(w.Keys, "of")
	for i := range is.Comments {
		c := &is.Comments[i]
		if of != "" && copyOf(*c) == of && c.Origin.Forge != p.key && !matched[c.ID] && p.st.postedAs(is, c.ID) == "" {
			return c
		}
	}
	return nil
}

// copyOf is the marker's key that says which forge comment a comment was
// pulled from, "" for one written in git-board: the same in every clone, and
// whatever its text becomes. It is a hash of the comment's id on its forge
// and of the second it was made, and of nothing that names the forge, the
// project or a person: everyone who reads the copy can read it. Two forges
// can give one number to two comments, not in the same second of one issue.
func copyOf(c Comment) string {
	if c.Origin == nil || !strings.HasPrefix(c.Origin.Event, "comment:") {
		return ""
	}
	h := sha256.Sum256([]byte(c.Origin.Event + " " + strconv.FormatInt(c.Time, 10)))
	return "of=" + hex.EncodeToString(h[:8])
}

// stampOf is the marker's key that says when the text of a copy was made, and
// which text: sync writes it with each text it sends. Unlike the forge's own
// time of the edit, it is not later for a text that was sent late. A text
// with another hash was changed by a person since. id is the comment's in the
// marker: a stamp is no other comment's.
func stampOf(id, text string, at int64) string {
	return fmt.Sprintf("at=%d.%s", at, textHash(id, text, at))
}

// textHash is of a text as each forge gives it back: a forge can drop the
// spaces at the end of a line, or of the text.
func textHash(id, text string, at int64) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	h := sha256.Sum256(fmt.Appendf(nil, "%s %d %s", id, at, strings.Join(lines, "\n")))
	return hex.EncodeToString(h[:4])
}

// stampTime is when the text of a copy was made, as its stamp says. false:
// it has none, or a person changed the text since.
func stampTime(w bsync.Wrapped) (int64, bool) {
	v, sum, _ := strings.Cut(strings.TrimPrefix(markerKey(w.Keys, "at"), "at="), ".")
	at, err := strconv.ParseInt(v, 10, 64)
	return at, err == nil && sum == textHash(w.ID, w.Body, at)
}

// editedSeen records when a comment pulled as new was last edited on its
// forge: its operation has the time it was made. A stamp, so that it is of
// this text alone.
func editedSeen(author string, now int64, issue string, fc forge.Comment) []kernel.Op {
	if fc.Edited == 0 {
		return nil
	}
	return []kernel.Op{seenOp(author, now, issue, "edited:"+fc.ID, stampOf(fc.ID, plain(fc.Body), fc.Edited))}
}

// madeAt is when a comment's text here was made.
func (r *run) madeAt(is *Issue, c Comment) int64 {
	at := is.Changes["comment:"+c.ID].Time
	if c.Origin == nil || c.Edited != 0 {
		return at
	}
	id := strings.TrimPrefix(c.Origin.Event, "comment:")
	if t, ok := stampTime(bsync.Wrapped{ID: id, Body: c.Body, Keys: r.stateOf(c.Origin.Forge).seen[is.ID]["edited:"+id]}); ok {
		return max(at, t)
	}
	return at
}

// markerKey is the key of that name among a marker's, with its value.
func markerKey(keys, name string) string {
	for _, k := range strings.Fields(keys) {
		if strings.HasPrefix(k, name+"=") {
			return k
		}
	}
	return ""
}

// joined are a marker's keys.
func joined(keys ...string) string {
	return strings.Join(slices.DeleteFunc(keys, func(k string) bool { return k == "" }), " ")
}

// withoutCopyKeys is a text sync posted, without the keys of a copy in its
// marker: as an older git-board writes it.
func withoutCopyKeys(text string) string {
	w := bsync.Unwrap(text)
	if markerKey(w.Keys, "of") == "" {
		return text
	}
	w.Mark(strings.Join(slices.DeleteFunc(strings.Fields(w.Keys), func(k string) bool {
		return strings.HasPrefix(k, "of=") || strings.HasPrefix(k, "at=")
	}), " "))
	return w.String()
}

// firstWords is the start of a text, on one line, in quotes.
func firstWords(text string) string {
	words := strings.Join(strings.Fields(text), " ")
	if r := []rune(words); len(r) > 60 {
		words = string(r[:60]) + "…"
	}
	return fmt.Sprintf("%q", words)
}

// hold counts a write of is that Options.May held: it is not sent, and not
// recorded, so the next run plans it again. over says it writes over an edit
// the forge made, which only the listing shows (project.relist).
func (pl *plan) hold(p *project, is *Issue, over bool) {
	pl.waits++
	if over {
		p.relist[is.ID] = true
	}
}

// planPublished plans the note of the version the body push publishes,
// as Options.Published says, unless posted already: recorded, or found by
// its marker.
func (r *run) planPublished(pl *plan, p *project, is *Issue, fi forge.Issue, before string) {
	id, note := r.opt.Published(is.ID, before, is.Body)
	if id == "" || p.st.posted[[2]string{is.ID, id}] != "" || slices.ContainsFunc(fi.Comments, func(fc forge.Comment) bool {
		w := bsync.Unwrap(fc.Body)
		return w.Kind == "version" && w.ID == id && r.isSync(p, fc.Author)
	}) {
		return
	}
	w := bsync.Wrapped{Body: note, Kind: "version", ID: id}
	w.Mark("")
	body, author := w.String(), is.Changes["body"].Author
	pl.text = append(pl.text, func(x *pushing) error {
		return r.send(x, author, "version:"+id, []string{body}, []Write{writeOf(p, is, WriteNote, "", "", note)}, func(fw forge.Forge) ([]kernel.Op, error) {
			fc, err := fw.CreateComment(r.ctx, fi.Ref(), body)
			return []kernel.Op{postedOp(is.Author, time.Now().Unix(), is.ID, id, fc.ID), seenOp(is.Author, time.Now().Unix(), is.ID, "comment:"+fc.ID, body)}, err
		})
	})
}

// mirrored is the comment of is that fc mirrors, or that mirrors fc, as the
// fork posted them on two projects: neither from p nor sent there. fc is a
// copy when in the fork's form from sync's accounts (copied); the comment
// is one when its text was, on the forge it came from. A copy's header
// names its original exactly; failing that, the two have the same text.
func (r *run) mirrored(p *project, is *Issue, fc forge.Comment, matched map[string]bool) (c *Comment, copied bool) {
	w := bsync.Unwrap(fc.Body)
	copied = w.Forked() && r.isSync(p, fc.Author)
	host, orig := bsync.CommentLinked(w.Link)
	var byText *Comment
	for i := range is.Comments {
		c := &is.Comments[i]
		if matched[c.ID] || p.st.postedAs(is, c.ID) != "" || c.Origin != nil && c.Origin.Forge == p.key ||
			r.opt.Local != nil && r.opt.Local(c.Meta) {
			continue
		}
		cw, from := r.pulledFrom(is.ID, c)
		cHost, cOrig := bsync.CommentLinked(cw.Link)
		switch {
		case copied && orig != "" && from != nil && from.f.Server() == host && c.Origin.Event == "comment:"+orig:
			return c, true // fc is c's copy
		case !copied && cOrig != "" && cHost == p.f.Server() && cOrig == fc.ID:
			return c, false // c is fc's copy
		case byText == nil && (copied || cw.Forked()) && bsync.SameText(fc.Body, c.Body):
			byText = c
		}
	}
	return byText, copied && byText != nil
}

// pulledFrom is a comment's text as last seen on the run's project it was
// pulled from, and that project; nil for a comment from none.
func (r *run) pulledFrom(issueID string, c *Comment) (bsync.Wrapped, *project) {
	if c.Origin == nil {
		return bsync.Wrapped{}, nil
	}
	fid, ok := strings.CutPrefix(c.Origin.Event, "comment:")
	if !ok {
		return bsync.Wrapped{}, nil
	}
	w := bsync.Unwrap(r.stateOf(c.Origin.Forge).seen[issueID]["comment:"+fid])
	for _, q := range r.projects {
		if q.key == c.Origin.Forge {
			return w, q
		}
	}
	return w, nil
}

func withSeen(seen map[string]string, field, v string) map[string]string {
	out := map[string]string{field: v}
	for k, x := range seen {
		if k != field {
			out[k] = x
		}
	}
	return out
}

// set compares a set per item, as labels and assignees are: each item's g,
// f and s. took says git-board took the item from this forge.
type item struct {
	g, f, s, took bool
	back          bool // the push puts back a backup's own edit (sets)
	ch            Change
}

// sets runs the four cases on each item, in order. It returns the items to
// pull and to push, and last seen once the pulls and the agreed are in.
// backup turns each pull into a push of git-board's side (a forge whose
// way is push), and putBack says one was.
func sets(items map[string]*item, pull, push, backup bool) (pulled, pushed []string, base []string, putBack bool) {
	for _, k := range slices.Sorted(maps.Keys(items)) {
		it := items[k]
		s := it.s
		if it.took {
			s = it.g
		}
		keep := it.s
		switch {
		case it.g == it.f:
			if pull {
				keep = it.f
			}
		case it.f == s:
			if push {
				pushed = append(pushed, k)
			}
		default:
			switch {
			case backup && push:
				pushed, putBack, it.back = append(pushed, k), true, true
			case pull:
				pulled = append(pulled, k)
				keep = it.f
			}
		}
		if keep {
			base = append(base, k)
		}
	}
	return pulled, pushed, base, putBack
}

// itemsMovedOn is movedOn for each item of a set.
func (r *run) itemsMovedOn(p *project, is *Issue, field string, items map[string]*item) {
	for k, it := range items {
		if it.g != it.f && !it.took && r.movedOn(p, is.ID, field, it.ch.Time, func(v string) bool { return slices.Contains(split(v), k) == it.g }) {
			it.took = true
		}
	}
}

func sign(on bool) string {
	if on {
		return "+"
	}
	return "-"
}

// planLabels compares the labels, each on its own. It returns the labels
// the pull adds and removes.
func (r *run) planLabels(pl *plan, p *project, is *Issue, fi forge.Issue, pull, push bool) (add, remove []string) {
	seen := p.st.seen[is.ID]
	items := map[string]*item{}
	at := func(l string) *item {
		if items[l] == nil {
			ch := is.Changes["label:"+l]
			items[l] = &item{ch: ch, took: origin(ch) == p.key}
		}
		return items[l]
	}
	for _, l := range r.labelSet(p, is.Labels) {
		at(l).g = true
	}
	for _, l := range r.labelSet(p, fi.Labels) {
		at(l).f = true
	}
	// a label held since it was seen stays seen, out of the comparison: once
	// the hold is lifted, the side that changed it since wins
	// (TestHeldAfterSeen)
	var held []string
	for _, l := range split(seen["labels"]) {
		if r.held(p, l) {
			held = append(held, l)
		} else {
			at(l).s = true
		}
	}
	r.itemsMovedOn(p, is, "labels", items)
	pulled, pushed, base, back := sets(items, pull, push, p.way == bsync.Push)
	p.putBack[is.ID] = p.putBack[is.ID] || back
	base = slices.Sorted(slices.Values(append(base, held...)))
	for _, l := range pulled {
		if items[l].f {
			add = append(add, l)
		} else {
			remove = append(remove, l)
		}
	}
	baseV := strings.Join(base, "\n")
	if baseV != seen["labels"] {
		pl.sops = append(pl.sops, seenOp(is.Author, r.now, is.ID, "labels", baseV))
	}
	var pAdd, pRemove, values []string
	var says []Write
	var last Change
	for _, l := range pushed {
		it := items[l]
		if r.blocked(p, is.ID, it.ch.Origin) || p.st.refused[[3]string{is.ID, "labels", sign(it.g) + l}] {
			continue
		}
		w := itemWrite(p, is, "label", l, it.g)
		if !r.may(w) {
			pl.hold(p, is, it.back)
			continue
		}
		if it.g {
			pAdd = append(pAdd, l)
		} else {
			pRemove = append(pRemove, l)
		}
		values, says = append(values, sign(it.g)+l), append(says, w)
		if it.ch.Time >= last.Time {
			last = it.ch
		}
	}
	if len(values) == 0 {
		return add, remove
	}
	pl.rest = append(pl.rest, func(x *pushing) error {
		return r.send(x, last.Author, "labels", values, says, func(fw forge.Forge) ([]kernel.Op, error) {
			err := fw.ChangeLabels(r.ctx, fi.Ref(), pAdd, pRemove)
			var some *forge.Refused
			if err != nil && !errors.As(err, &some) {
				return nil, err
			}
			add, rm := pAdd, pRemove
			if some != nil { // the others landed: seen as such, the refused named as values
				out := func(l string) bool { return slices.Contains(some.Values, l) }
				add, rm = slices.DeleteFunc(slices.Clone(pAdd), out), slices.DeleteFunc(slices.Clone(pRemove), out)
				var refused []string
				for _, l := range some.Values {
					refused = append(refused, sign(slices.Contains(pAdd, l))+l)
				}
				err = &forge.Refused{Values: refused, Why: some.Why}
			}
			next := slices.DeleteFunc(slices.Concat(base, add), func(l string) bool { return slices.Contains(rm, l) })
			slices.Sort(next)
			return []kernel.Op{seenOp(is.Author, time.Now().Unix(), is.ID, "labels", strings.Join(slices.Compact(next), "\n"))}, err
		})
	})
	return add, remove
}

// assignee is the account a name in an assignee label names on p's server:
// by login, without case, else by a person's name.
func (r *run) assignee(p *project, name string) (forge.Account, bool) {
	server := p.f.Server()
	for _, byName := range []bool{false, true} {
		for _, id := range slices.Sorted(maps.Keys(r.au.persons)) {
			pe := r.au.persons[id]
			for _, a := range pe.Accounts {
				if a.Server == server && (!byName && strings.EqualFold(a.Login, name) || byName && pe.Name == name) {
					return forge.Account{ID: a.ID, Login: a.Login}, true
				}
			}
		}
	}
	return forge.Account{}, false
}

// planAssignees compares the assignees, each on its own, by forge user id.
// It returns the assignee labels the pull adds and removes.
func (r *run) planAssignees(pl *plan, p *project, is *Issue, fi forge.Issue, pull, push bool) (add, remove []string) {
	seen := p.st.seen[is.ID]
	items := map[string]*item{}
	accounts := map[string]forge.Account{}
	names := map[string][]string{} // id -> the labels naming it
	var unknown []string
	named := map[string]Change{} // id -> the label that last named it, present or not
	for k, ch := range is.Changes {
		if l, ok := strings.CutPrefix(k, "label:"); ok && isAssignee(l) {
			if acc, ok := r.assignee(p, l[len("assignee:"):]); ok && ch.Time >= named[acc.ID].Time {
				named[acc.ID] = ch
			}
		}
	}
	at := func(id string) *item {
		if items[id] == nil {
			items[id] = &item{ch: named[id], took: origin(named[id]) == p.key}
		}
		return items[id]
	}
	for _, l := range is.Labels {
		if !isAssignee(l) {
			continue
		}
		acc, ok := r.assignee(p, l[len("assignee:"):])
		if !ok {
			// a label naming the login of one of the forge's own
			// assignees holds it, person or not: never a removal there
			i := slices.IndexFunc(fi.Assignees, func(a forge.Account) bool {
				return strings.EqualFold(a.Login, l[len("assignee:"):])
			})
			if i < 0 {
				unknown = append(unknown, l[len("assignee:"):])
				continue
			}
			acc = fi.Assignees[i]
		}
		at(acc.ID).g = true
		accounts[acc.ID], names[acc.ID] = acc, append(names[acc.ID], l)
	}
	for _, as := range fi.Assignees {
		at(as.ID).f = true
		accounts[as.ID] = as
	}
	for _, id := range split(seen["assignees"]) {
		at(id).s = true
	}
	r.itemsMovedOn(p, is, "assignees", items)
	pulled, pushed, base, back := sets(items, pull, push, p.way == bsync.Push)
	p.putBack[is.ID] = p.putBack[is.ID] || back
	for _, id := range pulled {
		if items[id].f {
			add = append(add, "assignee:"+accounts[id].Login)
		} else {
			remove = append(remove, names[id]...)
		}
	}
	if baseV := strings.Join(base, "\n"); baseV != seen["assignees"] {
		pl.sops = append(pl.sops, seenOp(is.Author, r.now, is.ID, "assignees", baseV))
	}
	if !push {
		return add, remove
	}
	for _, name := range unknown {
		if !p.st.refused[[3]string{is.ID, "assignees", "+" + name}] {
			pl.rest = append(pl.rest, func(x *pushing) error {
				return r.refuse(p, is, "assignees", "+"+name, errNoAccount)
			})
		}
	}
	var want, sent, values []string // want: the forge's set, plus git-board's adds, less its removes
	var says []Write
	var last Change
	for _, as := range fi.Assignees {
		want = append(want, as.ID)
	}
	value := func(id string) string {
		if items[id].g {
			return "+" + names[id][0][len("assignee:"):]
		}
		return "-" + accounts[id].Login
	}
	for _, id := range pushed {
		it := items[id]
		v := value(id)
		if r.blocked(p, is.ID, it.ch.Origin) || p.st.refused[[3]string{is.ID, "assignees", v}] {
			continue
		}
		w := itemWrite(p, is, "assignee", v[1:], it.g)
		if !r.may(w) {
			pl.hold(p, is, it.back)
			continue
		}
		want = slices.DeleteFunc(want, func(x string) bool { return x == id })
		if it.g {
			want = append(want, id)
		}
		sent, values, says = append(sent, id), append(values, v), append(says, w)
		if it.ch.Time >= last.Time {
			last = it.ch
		}
	}
	if len(sent) == 0 {
		return add, remove
	}
	slices.Sort(want)
	pl.rest = append(pl.rest, func(x *pushing) error {
		var users []forge.Account
		for _, id := range want {
			users = append(users, accounts[id])
		}
		var kept []string
		landed := false
		err := r.send(x, last.Author, "assignees", values, nil, func(fw forge.Forge) ([]kernel.Op, error) {
			got, err := fw.SetAssignees(r.ctx, fi.Ref(), users)
			if err != nil {
				return nil, err
			}
			landed, kept = true, split(ids(got))
			next := slices.DeleteFunc(slices.Clone(base), func(id string) bool { return slices.Contains(sent, id) })
			for _, id := range sent {
				if slices.Contains(kept, id) {
					next = append(next, id)
				}
			}
			slices.Sort(next)
			return []kernel.Op{seenOp(is.Author, time.Now().Unix(), is.ID, "assignees", strings.Join(next, "\n"))}, nil
		})
		if err != nil || !landed {
			return err
		}
		for i, id := range sent {
			if items[id].g == slices.Contains(kept, id) {
				r.wrote(says[i])
			} else {
				if err := r.refuse(p, is, "assignees", value(id), errors.New("the forge didn't keep it")); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return add, remove
}

// send makes one write as person, then records it. A refusal is recorded
// and warned once, of the values a *forge.Refused names or else of all; an issue gone or confidential stops the issue's push.
// says describes the write of each value, told once it landed; nil tells
// none, the caller does.
// "Not found" counts as gone only when the posting account gets it too,
// and as refused only when that account reads the issue.
func (r *run) send(x *pushing, person, field string, values []string, says []Write, write func(forge.Forge) ([]kernel.Op, error)) error {
	if x.gone {
		return nil
	}
	fw, _ := r.writer(x.p, person)
	record, err := write(fw)
	var some *forge.Refused
	switch {
	case err == nil:
		x.wrote = true
		r.wrote(says...)
		return x.p.st.write(r.ctx, r.s, x.p.key, record)
	case errors.As(err, &some): // those values alone; the others landed
		x.wrote = true
		for i, w := range says {
			if !slices.Contains(some.Values, values[i]) {
				r.wrote(w)
			}
		}
		if err := x.p.st.write(r.ctx, r.s, x.p.key, record); err != nil {
			return err
		}
		for _, v := range some.Values {
			if err := r.refuse(x.p, x.is, field, v, errors.New(some.Why)); err != nil {
				return err
			}
		}
		return nil
	case errors.Is(err, forge.ErrConfidential):
		x.gone = true
		return nil
	case errors.Is(err, forge.ErrNotFound):
		_, e := x.p.f.Issue(r.ctx, x.fi.Ref())
		if errors.Is(e, forge.ErrNotFound) || errors.Is(e, forge.ErrConfidential) {
			x.gone = true
			return nil
		}
		if e != nil {
			return e // the posting account's read failed: nothing is known yet
		}
		fallthrough
	case errors.Is(err, forge.ErrRefused):
		for _, v := range values {
			if err := r.refuse(x.p, x.is, field, v, err); err != nil {
				return err
			}
		}
		return nil
	default:
		return err
	}
}

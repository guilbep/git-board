package issuesync

import (
	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The kinds of write a push makes on a forge (Write.What).
const (
	WriteCreate  = "create"  // a new forge issue
	WriteChange  = "change"  // a field of a linked issue: Field says which
	WriteComment = "comment" // a comment posted, or a reply in a thread
	WriteEdit    = "edit"    // a posted comment's text or marker
	WriteNote    = "note"    // the note after a new body (Options.Published)
	WriteClose   = "close"   // the copy of an issue deleted here, closed with a note
)

// Write is one write of a push, as Options.May and Options.Wrote hear it.
// New is the board's own text, before the forge's form is given to it (its
// header, its marker, its references): that form can differ between two
// runs that send the same thing. Old is what the forge has, or had when it
// was last seen, without header and marker. A label or an assignee is one
// Write: added, it is New; removed, Old.
type Write struct {
	Forge  string         // the project's key
	Issue  string         // the issue's id
	Title  string         // the issue's title
	Origin *kernel.Origin // where the issue was pulled from, nil for one made here
	What   string
	Field  string // of a change: title, body, status, label or assignee
	Old    string
	New    string

	Comment       string            // the comment's id, "" for none
	CommentOrigin *kernel.Origin    // where the comment was pulled from
	Meta          map[string]string // the comment's metadata
}

// writeOf is a write about is on p.
func writeOf(p *project, is *Issue, what, field, before, after string) Write {
	return Write{Forge: p.key, Issue: is.ID, Title: is.Title, Origin: is.Origin, What: what, Field: field, Old: before, New: after}
}

// about is w, about the comment c.
func (w Write) about(c Comment) Write {
	w.Comment, w.CommentOrigin, w.Meta = c.ID, c.Origin, c.Meta
	return w
}

// itemWrite is a label or an assignee added, or removed.
func itemWrite(p *project, is *Issue, field, name string, on bool) Write {
	if on {
		return writeOf(p, is, WriteChange, field, "", name)
	}
	return writeOf(p, is, WriteChange, field, name, "")
}

// bare is a forge's text without the header and the marker sync gave it.
func bare(text string) string { return bsync.Unwrap(text).Body }

// may says the run may send w (Options.May).
func (r *run) may(w Write) bool { return r.opt.May == nil || r.opt.May(w) }

// wrote tells the writes that landed (Options.Wrote).
func (r *run) wrote(ws ...Write) {
	if r.opt.Wrote == nil {
		return
	}
	for _, w := range ws {
		r.opt.Wrote(w)
	}
}

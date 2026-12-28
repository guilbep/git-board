package view

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/kernel"
)

// words are every word of the texts, each once: a search for one that no
// text has is answered without the file.
//
// They are of the file as it was when they were read, so they answer a
// query that is Still alone.

// lacks says that no text has a word that starts as one of text's does.
// false: some may, or the words are not known.
func (v *View) lacks(text string) bool {
	v.wordsMu.Lock()
	all := v.words
	v.wordsMu.Unlock()
	if all == "" {
		return false
	}
	for _, r := range text { // the tokenizer's own folding is not done again here
		if r >= 0x80 {
			return false
		}
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if !strings.Contains(all, "\n"+w) {
			return true
		}
	}
	return false
}

// learn reads the words, once until a write.
func (v *View) learn(ctx context.Context) error {
	v.wordsMu.Lock()
	defer v.wordsMu.Unlock()
	if v.words != "" {
		return nil
	}
	c, err := v.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := c.ExecContext(ctx, "CREATE VIRTUAL TABLE IF NOT EXISTS temp.words USING fts5vocab (main, texts, row)"); err != nil {
		return err
	}
	rows, err := c.QueryContext(ctx, "SELECT term FROM temp.words")
	if err != nil {
		return err
	}
	defer rows.Close()
	var b strings.Builder
	b.WriteByte('\n')
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return err
		}
		b.WriteString(w)
		b.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		return err
	}
	ids := map[string]map[int64]kernel.ID{}
	all, err := c.QueryContext(ctx, "SELECT kind, n, id FROM rows WHERE hidden = 0")
	if err != nil {
		return err
	}
	defer all.Close()
	for all.Next() {
		var kind string
		var n int64
		var id kernel.ID
		if err := all.Scan(&kind, &n, &id); err != nil {
			return err
		}
		if ids[kind] == nil {
			ids[kind] = map[int64]kernel.ID{}
		}
		ids[kind][n] = id
	}
	if err := all.Err(); err != nil {
		return err
	}
	v.words, v.ids = b.String(), ids
	return nil
}

// known answers a query of a text alone by the ids it remembers: the rows'
// numbers come in one value, twelve times faster than an id for each. false:
// it is not such a query.
func (v *View) known(ctx context.Context, kind string, q kernel.Query) ([]kernel.Row, bool, error) {
	if !q.IDs || len(q.All)+len(q.Any)+len(q.Not) > 0 {
		return nil, false, nil
	}
	v.wordsMu.Lock()
	ids := v.ids
	v.wordsMu.Unlock()
	if ids == nil { // a write came in between
		return nil, false, nil
	}
	m, ok, err := v.match(ctx, kind, q.Text, q.In)
	if err != nil || !ok || m == "" {
		return nil, false, err
	}
	var found sql.NullString
	if err := v.db.QueryRowContext(ctx, "SELECT group_concat(rowid) FROM texts WHERE texts MATCH ?", m).Scan(&found); err != nil {
		return nil, false, err
	}
	var out []kernel.Row
	for s := range strings.SplitSeq(found.String, ",") {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			if id, ok := ids[kind][n]; ok {
				out = append(out, kernel.Row{ID: id})
			}
		}
	}
	return out, true, nil
}

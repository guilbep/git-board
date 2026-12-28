package view

import (
	"context"
	"strings"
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
	v.words = b.String()
	return nil
}

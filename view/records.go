package view

import (
	"context"
	"database/sql"

	"github.com/guilbep/git-board/kernel"
)

// The forges' sync records, kept beside the rows (issues.kernel.RecordRows): a
// cold process reads one issue's, or every issue's links, not a whole
// file. Disposable as the rest: a missing table, another version's or
// another sum's is a miss, and the caller reads the sync entities again.
// ponytail: the tables are made by the first write, not by schema and
// its version, so an existing view keeps its rows (no rebuild) and an
// older binary still opens the file; move them into schema at the view's
// next version.
const recordsSchema = `
CREATE TABLE IF NOT EXISTS rec_meta (one INTEGER PRIMARY KEY CHECK (one = 1), version INTEGER NOT NULL, sum TEXT NOT NULL, repo TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS rec_links (issue TEXT NOT NULL, ord INTEGER NOT NULL, forge TEXT NOT NULL, forge_id TEXT NOT NULL,
	number TEXT NOT NULL, url TEXT NOT NULL, PRIMARY KEY (issue, ord)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rec_texts (issue TEXT NOT NULL, ord INTEGER NOT NULL, texts BLOB NOT NULL, PRIMARY KEY (issue, ord)) WITHOUT ROWID;
`

var _ kernel.Records = (*View)(nil)

// PutRecords replaces every record with rows, at version and sum, in one
// transaction; repo is what the caller derived from all of them.
func (v *View) PutRecords(ctx context.Context, version int, sum, repo string, rows []kernel.RecordRow) (err error) {
	tx, err := v.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, recordsSchema+"DELETE FROM rec_meta; DELETE FROM rec_links; DELETE FROM rec_texts;"); err != nil {
		return err
	}
	link, err := tx.PrepareContext(ctx, "INSERT INTO rec_links VALUES (?, ?, ?, ?, ?, ?)")
	if err != nil {
		return err
	}
	defer link.Close()
	text, err := tx.PrepareContext(ctx, "INSERT INTO rec_texts VALUES (?, ?, ?)")
	if err != nil {
		return err
	}
	defer text.Close()
	ord, last := 0, ""
	for _, r := range rows { // grouped by issue, each in its order
		if r.Issue != last {
			ord, last = 0, r.Issue
		}
		if _, err = link.ExecContext(ctx, r.Issue, ord, r.Forge, r.ForgeID, r.Number, r.URL); err != nil {
			return err
		}
		if _, err = text.ExecContext(ctx, r.Issue, ord, r.Texts); err != nil {
			return err
		}
		ord++
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO rec_meta VALUES (1, ?, ?, ?)", version, sum, repo); err != nil {
		return err
	}
	return tx.Commit()
}

// records runs read in one read snapshot after checking the kept
// version and sum; ok false is a miss, any error included.
func (v *View) records(ctx context.Context, version int, sum string, read func(tx *sql.Tx, repo string) error) bool {
	tx, err := v.ro.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false
	}
	defer tx.Rollback()
	var have int
	var was, repo string
	if tx.QueryRowContext(ctx, "SELECT version, sum, repo FROM rec_meta").Scan(&have, &was, &repo) != nil || have != version || was != sum {
		return false
	}
	return read(tx, repo) == nil
}

// RecordRepo is the repo kept with the records at version and sum.
func (v *View) RecordRepo(ctx context.Context, version int, sum string) (repo string, ok bool) {
	ok = v.records(ctx, version, sum, func(_ *sql.Tx, r string) error { repo = r; return nil })
	return repo, ok
}

// RecordLinks are every record's link fields, without texts, by issue
// and order.
func (v *View) RecordLinks(ctx context.Context, version int, sum string) (out []kernel.RecordRow, ok bool) {
	ok = v.records(ctx, version, sum, func(tx *sql.Tx, _ string) error {
		rows, err := tx.QueryContext(ctx, "SELECT issue, forge, forge_id, number, url FROM rec_links ORDER BY issue, ord")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r kernel.RecordRow
			if err := rows.Scan(&r.Issue, &r.Forge, &r.ForgeID, &r.Number, &r.URL); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, ok
}

// RecordsOf are one issue's records, texts included, in order.
func (v *View) RecordsOf(ctx context.Context, version int, sum, issue string) ([]kernel.RecordRow, bool) {
	return v.withTexts(ctx, version, sum, "WHERE issue = ?", issue)
}

// RecordsAll are every record, texts included, by issue and order.
func (v *View) RecordsAll(ctx context.Context, version int, sum string) ([]kernel.RecordRow, bool) {
	return v.withTexts(ctx, version, sum, "")
}

func (v *View) withTexts(ctx context.Context, version int, sum, where string, args ...any) (out []kernel.RecordRow, ok bool) {
	ok = v.records(ctx, version, sum, func(tx *sql.Tx, _ string) error {
		rows, err := tx.QueryContext(ctx, "SELECT issue, l.forge, l.forge_id, l.number, l.url, t.texts FROM rec_links l JOIN rec_texts t USING (issue, ord) "+where+" ORDER BY issue, ord", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r kernel.RecordRow
			if err := rows.Scan(&r.Issue, &r.Forge, &r.ForgeID, &r.Number, &r.URL, &r.Texts); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, ok
}

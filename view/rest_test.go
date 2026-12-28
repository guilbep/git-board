package view

import (
	"context"
	"testing"

	"github.com/guilbep/git-board/kernel"
)

// A view at rest keeps no rows in memory, and lists the same from its file:
// a thousand boards at rest held 170 MB that nobody read again.
func TestRestForgetsRows(t *testing.T) {
	t.Parallel()
	v, err := Open(t.Context(), t.TempDir()+"/view.db")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	at := kernel.Mark{Rev: 7}
	tables := 0
	list := func() []row {
		t.Helper()
		rows, err := v.files.all(t.Context(), "issue", at, func(context.Context, string) (kernel.Mark, []row, error) {
			tables++
			return at, []row{{id: "a", version: "1", row: []byte("one")}, {id: "b", version: "2", row: []byte("two")}}, nil
		})
		if err != nil || len(rows) != 2 || string(rows[1].row) != "two" {
			t.Fatalf("%+v, %v", rows, err)
		}
		return rows
	}
	list()
	v.Rest()
	if len(v.files.rows) != 0 || len(v.files.at) != 0 {
		t.Errorf("at rest it keeps %d kinds", len(v.files.rows))
	}
	list()
	if tables != 1 {
		t.Errorf("the table was read %d times: the file has the rows", tables)
	}
}

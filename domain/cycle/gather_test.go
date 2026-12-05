package cycle

import (
	"testing"

	"github.com/guilbep/git-board/domain/issues"
)

func TestMatchTest(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"internal/x/y_test.go": true, "web/src/a.test.ts": true, "tests/unit/t.py": true,
		"test_x.py": true, "src/tests.ts": false, "web/src/a.ts": false,
	} {
		matched := false
		for _, pat := range (Config{}).Stages(nil).TestFiles {
			matched = matched || matchTest(pat, path)
		}
		if matched != want {
			t.Errorf("%s: matched %v, want %v", path, matched, want)
		}
	}
}

// fakeRepo is git with each ref's changed files.
type fakeRepo map[string][]string

func (r fakeRepo) ChangedFiles(_, ref string) ([]string, error) { return r[ref], nil }
func (fakeRepo) FirstCommitAdding(_, _, _ string) string        { return "" }
func (fakeRepo) GrepFiles(_, _, _ string) ([]string, error)     { return nil, nil }
func (fakeRepo) ReadFile(_, _ string) ([]byte, error)           { return nil, nil }
func (fakeRepo) Author(string) (string, error)                  { return "", nil }

// A diff that touches structural-files flags a class below structural:
// a note naming the class and the first paths, never a gate.
func TestStructuralFilesNote(t *testing.T) {
	t.Parallel()
	many := []string{"db/migrations/1.sql", "db/migrations/2.sql", "auth/login.go", "db/migrations/3.sql", "db/migrations/4.sql", "web/a.ts"}
	for _, tc := range []struct {
		name, risk, status string
		patterns, files    []string
		want               string
	}{
		{"low and a match", "low", "in-progress", []string{"db/migrations/**"}, []string{"db/migrations/1.sql", "web/a.ts"},
			"declared low, but the diff touches structural files: db/migrations/1.sql"},
		{"capped", "low", "in-progress", []string{"db/migrations/**", "auth/*.go"}, many,
			"declared low, but the diff touches structural files: db/migrations/1.sql, db/migrations/2.sql, auth/login.go and 2 more"},
		{"after another note", "normal", "in-progress", []string{"db/migrations/**"}, []string{"db/migrations/1.sql"},
			"plan not approved; declared normal, but the diff touches structural files: db/migrations/1.sql"},
		{"structural", "structural", "in-progress", []string{"db/migrations/**"}, many, "plan not approved"},
		{"no risk set", "", "in-progress", []string{"db/migrations/**"}, many, "risk not set"},
		{"no list", "low", "in-progress", nil, many, ""},
		{"no match", "low", "in-progress", []string{"infra/**"}, many, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stages := Config{StructuralFiles: tc.patterns, TestFiles: []string{"*.nothing"}}.Stages(co2Options)
			th := issues.Thread{Issue: issues.Issue{ID: "abcdef1234", Labels: []string{"status:" + tc.status, "risk:" + tc.risk}}}
			in, err := Gather(th, Sources{Stages: stages, Base: "dev", Branches: []Branch{{Name: "fix/x", Remote: "origin", Ahead: 1}}, Repo: fakeRepo{"origin/fix/x": tc.files}})
			if err != nil {
				t.Fatal(err)
			}
			c := Compute(in)
			if c.Note != tc.want {
				t.Errorf("note %q, want %q", c.Note, tc.want)
			}
			if c.Step != 4 {
				t.Errorf("step %d: the flag holds nothing back", c.Step)
			}
		})
	}
}

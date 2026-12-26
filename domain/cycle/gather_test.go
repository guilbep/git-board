package cycle

import (
	"regexp"
	"slices"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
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
func (fakeRepo) Agent(string) *Agent                            { return nil }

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

// A send back by who may sign off drops the evidence from before it, a
// sign-off of an earlier status too. By someone else it drops nothing.
func TestGatherSentBack(t *testing.T) {
	t.Parallel()
	ann, bob := people.Who{Login: "ann"}, people.Who{Login: "bob"}
	say := func(p people.Who, k, v string) issues.Event {
		return issues.Event{Kind: "comment", Author: p, Meta: map[string]string{k: v}}
	}
	stages := Config{Signoffs: map[string]string{"tests-metier": "pm"}}.Stages(co2Options)
	for by, want := range map[people.Who]int{bob: 1, ann: 2} {
		th := issues.Thread{Issue: issues.Issue{ID: "abcdef1234", Labels: []string{"status:in-progress", "pm:bob"}}, Events: []issues.Event{
			{Kind: "created"}, say(ann, "signoff:status", "qa"), say(ann, "verify:run", "1"), say(ann, "verify:criterion", "0"),
			say(by, "verify:return", "tests-metier"),
			say(ann, "signoff:status", "qa"), say(ann, "verify:run", "1"), say(ann, "verify:criterion", "0")}}
		in, err := Gather(th, Sources{Stages: stages, Base: "dev", Repo: fakeRepo{}})
		if err != nil {
			t.Fatal(err)
		}
		if len(in.Signoffs) != want || len(in.Runs) != want || len(in.Checks) != want {
			t.Errorf("by %s: %d sign-offs, %d runs, %d checks, want %d of each", by.Login, len(in.Signoffs), len(in.Runs), len(in.Checks), want)
		}
	}
}

// planRepo is a repository whose base has these files under plans/, each
// with its issue.
type planRepo struct {
	fakeRepo
	names, issue []string
}

func (r planRepo) GrepFiles(_, _, re string) (out []string, _ error) {
	m := regexp.MustCompile(re)
	for i, name := range r.names {
		if m.MatchString("issue: " + r.issue[i]) {
			out = append(out, name)
		}
	}
	return out, nil
}

func (r planRepo) ReadFile(_, name string) ([]byte, error) {
	return []byte("---\nissue: " + r.issue[slices.Index(r.names, name)] + "\n---\n"), nil
}

// A plan names its issue by the project's number, its id or its address. A
// bare number is never a forge's: GB-300's plan is not the one of #300.
func TestPlanNamesItsIssue(t *testing.T) {
	t.Parallel()
	th := issues.Thread{Address: "github.com/o/r#300", Issue: issues.Issue{ID: "abcdef1234", Number: "GB-251", Counted: true,
		Forges: []issues.Forge{{Number: "300", URL: "https://github.com/o/r/issues/300"}, {Number: "9", URL: "https://gitlab.epfl.ch/a/b/-/issues/9"}}}}
	for _, c := range []struct {
		files []string
		want  string
	}{
		{[]string{`"#251"`}, "0"}, {[]string{"GB-251"}, "0"}, {[]string{"abcdef12"}, "0"},
		{[]string{`"#300"`}, ""}, {[]string{"github.com/O/R#300"}, "0"}, {[]string{"'gitlab.epfl.ch/a/b#9'"}, "0"},
		{[]string{"300"}, ""}, {[]string{`"#3001"`}, ""}, {[]string{"github.com/o/r#3001"}, ""}, {[]string{"githubxcom/o/r#300"}, ""}, {[]string{"github.com/x/r#300"}, ""},
		// its address before the sync gave it a number there
		{[]string{"github.com/o/r#GB-251"}, "0"}, {[]string{"gitlab.epfl.ch/a/b#abcdef1"}, "0"}, {[]string{"github.com/o/r#abcdef12"}, "0"},
		{[]string{"github.com/o/r#GB-2511"}, ""}, {[]string{"github.com/x/r#GB-251"}, ""},
	} {
		names := []string{"0", "1", "2"}[:len(c.files)]
		in, err := Gather(th, Sources{Base: "dev", Repo: planRepo{names: names, issue: c.files}})
		got := ""
		if in.Plan != nil {
			got = in.Plan.Path
		}
		if err != nil || got != c.want {
			t.Errorf("%v: plan %q, %v; want %q", c.files, got, err, c.want)
		}
	}
}

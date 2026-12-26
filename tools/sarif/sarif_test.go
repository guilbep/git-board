package sarif

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

func sample(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".sarif"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// What each scanner writes: semgrep, gosec and trivy as they wrote it for
// a tiny repository, cut by hand; codeql after its documentation; and one
// written by hand.
func TestSamples(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]Run{
		"semgrep": {Tool: "Semgrep OSS", Results: []Result{
			{Rule: "shell-true", About: "Semgrep Finding: shell-true", Severity: "high", Message: `The command "echo " + name goes to a shell`, Files: []string{"app.py"}, Line: 3, End: 3},
			{Rule: "shell-true", About: "Semgrep Finding: shell-true", Severity: "high", Message: `The command "echo " + name goes to a shell`, Files: []string{"app.py"}, Line: 4, End: 4, Skip: Suppressed, InCode: true},
			{Rule: "md5", About: "Semgrep Finding: md5", Severity: "medium", Message: "md5 is weak", Files: []string{"main.go"}, Line: 13, End: 13}}},
		"gosec": {Tool: "gosec", Results: []Result{
			{Rule: "G703", About: "Path traversal via taint analysis", Severity: "high", Message: "Path traversal via taint analysis: os.WriteFile", Files: []string{"main.go"}, Line: 14, End: 14},
			{Rule: "G104", About: "Errors unhandled", Severity: "medium", Message: "Errors unhandled", Files: []string{"main.go"}, Line: 14, End: 14}}},
		"trivy": {Tool: "Trivy", Results: []Result{
			{Rule: "CVE-2020-14040", About: "golang.org/x/text: possibility to trigger an infinite loop in encoding/unicode could lead to crash", Severity: "high",
				Message: "Package: golang.org/x/text\nInstalled Version: v0.3.0\nVulnerability CVE-2020-14040\nSeverity: HIGH\nFixed Version: 0.3.3\nLink: [CVE-2020-14040](https://avd.aquasec.com/nvd/cve-2020-14040)",
				Files:   []string{"/src/tiny/go.mod", "go.mod"}, Line: 1, End: 1},
			{Rule: "DS-0026", About: "No HEALTHCHECK defined", Severity: "low", Message: "Artifact: Dockerfile\nType: dockerfile\nVulnerability DS-0026\nSeverity: LOW", Files: []string{"/src/tiny/Dockerfile", "Dockerfile"}, Line: 1, End: 1}}},
		"codeql": {Tool: "CodeQL", Commits: []string{"0123456789abcdef0123456789abcdef01234567"}, Results: []Result{
			{Rule: "go/command-injection", About: "Command built from user-controlled sources", Severity: "high", Message: "This command depends on a user-provided value.",
				Files: []string{"cmd/my%20tool/main.go", "cmd/my tool/main.go"}, Line: 12, End: 12, Prints: map[string]string{"partial primaryLocationLineHash": "39fa2ee980eb94b0:1"}}}},
		"hand": {Tool: "agent review", Results: []Result{
			{Severity: "medium", Message: "The token is written to the log.", Files: []string{"log.go"}, Line: 7, End: 7},
			{Rule: "no-limit", Severity: "medium", Message: "A request has no size limit."}}},
	} {
		got, err := Read(bytes.NewReader(sample(t, name)))
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", name, err, got, want)
		}
	}
}

// one is the only result of a run with these parts.
func one(t *testing.T, run string) (Run, Result) {
	t.Helper()
	got, err := Read(strings.NewReader("\ufeff" + `{"version":"2.1.0","runs":[{` + run + `}]}` + "\n"))
	if err != nil {
		t.Fatalf("%s: %v", run, err)
	}
	if len(got[0].Results) == 0 {
		return got[0], Result{}
	}
	return got[0], got[0].Results[0]
}

func TestTolerated(t *testing.T) {
	t.Parallel()
	const driver = `"tool":{"driver":{"name":"T","globalMessageStrings":{"g":{"text":"Global {0}"}},"rules":[{"id":"r","defaultConfiguration":{"level":"note"},"messageStrings":{"m":{"text":"{{Use}} {1} of {0}, {7}"}}}]}},`
	for result, want := range map[string]Result{
		`{}`: {Severity: "medium", Message: "The scanner gives no message."},
		`{"ruleId":"r","message":{"id":"m","arguments":["a","b"]}}`:                                               {Rule: "r", Severity: "low", Message: "{Use} b of a, {7}"},
		`{"ruleId":"r","message":{"id":"g","arguments":["a"]}}`:                                                   {Rule: "r", Severity: "low", Message: "Global a"},
		`{"ruleIndex":0,"message":{"text":"x"}}`:                                                                  {Rule: "r", Severity: "low", Message: "x"},
		`{"rule":{"index":0},"message":{"text":"x"}}`:                                                             {Rule: "r", Severity: "low", Message: "x"},
		`{"ruleId":"r/part","message":{"text":"x"}}`:                                                              {Rule: "r/part", Severity: "low", Message: "x"},
		`{"ruleId":"other","ruleIndex":0,"message":{"text":"x"}}`:                                                 {Rule: "other", Severity: "medium", Message: "x"},
		`{"ruleId":"r","ruleIndex":99,"message":{"text":"x"}}`:                                                    {Rule: "r", Severity: "low", Message: "x"},
		`{"ruleIndex":-1,"message":{"text":"x"}}`:                                                                 {Severity: "medium", Message: "x"},
		`{"level":"HUGE","message":{"text":"x"}}`:                                                                 {Severity: "medium", Message: "x"},
		`{"level":"note","message":{"text":"x"},"properties":{"security-severity":"9.1"}}`:                        {Severity: "high", Message: "x"},
		`{"level":"note","message":{"text":"x"},"properties":{"security-severity":7}}`:                            {Severity: "high", Message: "x"},
		`{"level":"error","message":{"text":"x"},"properties":{"security-severity":4.0}}`:                         {Severity: "medium", Message: "x"},
		`{"level":"error","message":{"text":"x"},"properties":{"security-severity":"3.9"}}`:                       {Severity: "low", Message: "x"},
		`{"level":"error","message":{"text":"x"},"properties":{"security-severity":"NaN"}}`:                       {Severity: "high", Message: "x"},
		`{"level":"error","message":{"text":"x"},"properties":{"security-severity":"bad"}}`:                       {Severity: "high", Message: "x"},
		`{"level":"none","message":{"text":"x"}}`:                                                                 {Severity: "low", Message: "x", Skip: NoProblem},
		`{"kind":"informational","message":{"text":"x"}}`:                                                         {Severity: "medium", Message: "x", Skip: NoProblem},
		`{"kind":"pass","level":"error","message":{"text":"x"}}`:                                                  {Severity: "high", Message: "x", Skip: Passed},
		`{"kind":"notApplicable","message":{"text":"x"}}`:                                                         {Severity: "medium", Message: "x", Skip: Passed},
		`{"level":"none","message":{"text":"x"},"suppressions":[{}]}`:                                             {Severity: "low", Message: "x", Skip: Suppressed},
		`{"kind":"open","message":{"text":"x"}}`:                                                                  {Severity: "medium", Message: "x"},
		`{"message":{"text":"x"},"suppressions":[{"kind":"external","status":"underReview"}]}`:                    {Severity: "medium", Message: "x"},
		`{"message":{"text":"x"},"suppressions":[{"kind":"inSource","status":"rejected"},{"status":"accepted"}]}`: {Severity: "medium", Message: "x", Skip: Suppressed},
		`{"message":{"text":"x"},"locations":[{"physicalLocation":{"region":{"startLine":3}}}]}`:                  {Severity: "medium", Message: "x"},
		`{"message":{"text":"x"},"fingerprints":{"a":"0000000000000000000","c":"12:34","b":"0123456789abcdef"}}`:  {Severity: "medium", Message: "x", Prints: map[string]string{"b": "0123456789abcdef"}},
		`{"message":{"text":"x"},"fingerprints":{"a":"a b c d e f g h i j k"},"partialFingerprints":{}}`:          {Severity: "medium", Message: "x"},
	} {
		if _, got := one(t, driver+`"results":[`+result+`]`); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", result, got, want)
		}
	}
	// a fingerprint that two results share tells neither
	r, _ := one(t, driver+`"results":[{"fingerprints":{"a":"0123456789abcdef"}},{"fingerprints":{"a":"0123456789abcdef"}},{"baselineState":"absent"}]`)
	if len(r.Results) != 2 || r.Results[0].Prints != nil || r.Results[1].Prints != nil {
		t.Errorf("shared fingerprints, and one that is absent: %+v", r.Results)
	}
	for run, want := range map[string]bool{
		`"results":[]`:    false,
		`"results":null`:  true,
		`"columnKind":""`: true,
		`"results":[],"invocations":[{"executionSuccessful":false}]`: true,
		`"results":[],"invocations":[{}]`:                            false,
	} {
		if r, _ := one(t, driver+run); r.Unfinished != want {
			t.Errorf("%s: unfinished %v", run, r.Unfinished)
		}
	}
}

func TestFiles(t *testing.T) {
	t.Parallel()
	for place, want := range map[string][]string{
		`{"uri":"a b.go"}`:                    {"a b.go"},
		`{"uri":"a%20b%zz.go"}`:               {"a%20b%zz.go"},
		`{"uri":"file:///r/a%20b.go"}`:        {"/r/a%20b.go", "/r/a b.go"},
		`{"uri":"file://host/r/a.go"}`:        {"/r/a.go"},
		`{"uri":"../../etc/passwd"}`:          {"../../etc/passwd"},
		`{"uri":"a.go","uriBaseId":"SUB"}`:    {"/r/sub/a.go", "a.go"},
		`{"uri":"a.go","uriBaseId":"LOOP"}`:   {"l/a.go", "a.go"},
		`{"uri":"/r/a.go","uriBaseId":"SUB"}`: {"/r/a.go"},
		`{"index":0}`:                         {"kept.go"},
		`{"index":5}`:                         nil,
		`{"index":-1}`:                        nil,
	} {
		_, got := one(t, `"tool":{"driver":{"name":"T"}},"artifacts":[{"location":{"uri":"kept.go"}}],
			"originalUriBaseIds":{"ROOT":{"uri":"file:///r/"},"SUB":{"uri":"sub","uriBaseId":"ROOT"},"LOOP":{"uri":"l","uriBaseId":"LOOP"}},
			"results":[{"locations":[{"physicalLocation":{"artifactLocation":`+place+`,"region":{"startLine":9,"endLine":2}}}]}]`)
		line := 9
		if want == nil {
			line = 0
		}
		if !reflect.DeepEqual(got.Files, want) || got.Line != line || got.End != line {
			t.Errorf("%s: %+v, want %q", place, got, want)
		}
	}
}

// A refused file is told its place and never its words: secret is in each.
func TestRefused(t *testing.T) {
	t.Parallel()
	const secret = "zqsecretqz"
	run := func(s string) string {
		return `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},` + s + `}]}`
	}
	for file, want := range map[string]string{
		"":                         "not JSON at byte 0",
		secret:                     "not JSON at byte",
		`{"` + secret + `": 1`:     "not JSON at byte",
		`{"` + secret + `": 1} {}`: "no version",

		run(`"results":[]`) + ` {"` + secret + `":1}`: "more than one JSON value",

		`"` + secret + `"`:                                                          "no SARIF file",
		`["` + secret + `"]`:                                                        "no SARIF file",
		`{"version":"` + secret + `","runs":[]}`:                                    "another version",
		`{"version":"2.0.0","runs":[{}]}`:                                           "another version",
		`{"version":"2.1.0"}`:                                                       "no runs",
		`{"version":"2.1.0","runs":[]}`:                                             "no runs",
		`{"version":"2.1.0","runs":[{"x":"` + secret + `"}]}`:                       "runs[0] has no tool.driver.name",
		run(`"results":[{"message":"` + secret + `"}]`):                             "runs[0].results[0].message has the wrong type",
		run(`"results":[{"ruleId":12345678}]`):                                      "runs[0].results[0].ruleId has the wrong type",
		run(`"results":[{"fingerprints":{"` + secret + `":{"` + secret + `":1}}}]`): "fingerprints has the wrong type",
		run(`"results":[{"fingerprints":{"12345678":{}}}]`):                         "runs[0].results[0].fingerprints has the wrong type",
		run(`"results":"` + secret + `"`):                                           "results has the wrong type",
	} {
		_, err := Read(strings.NewReader(file))
		if file == `{"`+secret+`": 1} {}` { // the second value is found first
			want = "more than one JSON value"
		}
		// Go 1.27 names the place in a list (runs[0].results[0].ruleId), and Go
		// 1.26, which go.mod asks for, does not (runs.results.ruleId)
		if err == nil || !strings.Contains(err.Error(), want) && !strings.Contains(err.Error(), strings.ReplaceAll(want, "[0]", "")) {
			t.Errorf("%s: %v, want %q", file, err, want)
			continue
		}
		if s := err.Error(); strings.Contains(s, secret) || strings.Contains(s, "12345678") {
			t.Errorf("%s: the error has the file's words: %v", file, err)
		}
	}
	big := bytes.Repeat([]byte(" "), Max+1)
	if _, err := Read(bytes.NewReader(big)); !errors.Is(err, ErrTooBig) {
		t.Errorf("too big: %v", err)
	}
	if _, err := Read(bytes.NewReader(big[:Max])); errors.Is(err, ErrTooBig) {
		t.Errorf("as big as it may be: %v", err)
	}
}

// A small file can't ask for much memory, or time: what each of these
// takes is counted, and those with too many parts are refused. Not
// parallel, as it counts what the whole process takes.
func TestSmallFileTakesLittle(t *testing.T) {
	many := func(one string, n int) string { return strings.TrimSuffix(strings.Repeat(one+",", n), ",") }
	run := func(s string) string {
		return `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"}},` + s + `}]}`
	}
	long := strings.Repeat("a", 60_000)
	for name, file := range map[string]string{
		"a long argument, many times": run(`"results":[{"message":{"text":"` + strings.Repeat("{0}", 20_000) + `","arguments":["` + long + `"]}}]`),
		"a rule's long text, many times": `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T","rules":[{"id":"` + long + `","shortDescription":{"text":"` + long + `"},"messageStrings":{"m":{"text":"` + long + `"}}}]}},` +
			`"results":[` + many(`{"ruleIndex":0,"message":{"id":"m"}}`, 2000) + `]}]}`,
		"a base in itself":          run(`"originalUriBaseIds":{"B":{"uri":"` + long[:4000] + `","uriBaseId":"B"}},"results":[` + many(`{"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a","uriBaseId":"B"}}}]}`, 1000) + `]`),
		"one long file, many times": run(`"artifacts":[{"location":{"uri":"` + long + `"}}],"results":[` + many(`{"locations":[{"physicalLocation":{"artifactLocation":{"index":0}}}]}`, 2000) + `]`),
		"many tools and results":    `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"},"extensions":[` + many(`{"name":"e"}`, 1000) + `]},"results":[` + many(`{"ruleId":"x/y/z","rule":{"toolComponent":{"name":"none"}}}`, 20_000) + `]}]}`,
		"many fingerprints":         run(`"results":[{"fingerprints":{` + many(`"a":"0123456789abcdef"`, 1000) + `}}]`),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		got, err := Read(strings.NewReader(file))
		runtime.ReadMemStats(&after)
		if took := (after.TotalAlloc - before.TotalAlloc) >> 20; err != nil || took > 200 {
			t.Errorf("%s: %d MB for %d KB, %v", name, took, len(file)>>10, err)
			continue
		}
		for _, x := range got[0].Results {
			if len(x.Message) > maxText || len(x.Rule) > maxName+10 || len(x.About) > maxName {
				t.Errorf("%s: a text of %d, a rule of %d, about it %d", name, len(x.Message), len(x.Rule), len(x.About))
				break
			}
		}
	}
	for name, file := range map[string]string{
		"tools":   `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"},"extensions":[` + many(`{}`, 1001) + `]},"results":[]}]}`,
		"commits": run(`"results":[],"versionControlProvenance":[` + many(`{"revisionId":"a"}`, 1001) + `]`),
		"runs":    `{"version":"2.1.0","runs":[` + many(`{"tool":{"driver":{"name":"T"}}}`, 1001) + `]}`,
		"parts":   run(`"results":[` + many(`{}`, maxParts) + `]`),
		"nulls":   run(`"results":[` + many(`null`, maxParts) + `]`),
	} {
		if _, err := Read(strings.NewReader(file)); err == nil {
			t.Errorf("too many %s are read", name)
		}
	}
	// two names that differ after the cut stay two
	if a, b := named(long+"a"), named(long+"b"); a == b || len(a) > maxName+10 {
		t.Error("two long names are one")
	}
	if got := (message{Text: "{0}é{0}", Arguments: []string{strings.Repeat("é", maxText)}}).say(); len(got) > maxText || !utf8.ValidString(got) {
		t.Errorf("a cut character: %d bytes", len(got))
	}
}

// Results that share one long text share the work on it: about 20
// allocations each, and 2,000 when each reads the text again (20,000 such
// results took 15 s). Counted, not timed, so a slow machine says the same;
// AllocsPerRun counts the whole process, so this test is not parallel.
func TestManyResultsOfOneLongText(t *testing.T) {
	const pairs = 1000
	text := strings.Repeat("a [b](1) {{ {0} ", 1000)
	one := `{"ruleId":"r","message":{"id":"m","arguments":["x"]}},{"ruleId":"r","message":{"id":"m"}},`
	file := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T","rules":[{"id":"r","messageStrings":{"m":{"text":"` + text + `"}}}]}},"results":[` +
		strings.TrimSuffix(strings.Repeat(one, pairs), ",") + `]}]}`
	var got []Run
	var err error
	allocs := testing.AllocsPerRun(1, func() { got, err = Read(strings.NewReader(file)) })
	if err != nil {
		t.Fatal(err)
	}
	if each := allocs / (2 * pairs); each > 200 {
		t.Errorf("%.0f allocations for each result", each)
	}
	for i, want := range []string{"a b { x a b { x", "a b {{ {0} a b {{ {0}"} {
		if m := got[0].Results[i].Message; !strings.HasPrefix(m, want) {
			t.Errorf("result %d: %.60q", i, m)
		}
	}
}

// The words of a message: what is filled, and what a link leaves.
func TestSay(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"{0} and {1} and {2}":     "x and y and {2}",
		"{{0}} {{{0}}} { } {a} {": "{0} {x} { } {a} {",
		"{99999999999999999999}":  "{99999999999999999999}",
		"[a](1) [b](22)":          "a b",
		"[a](x) [b] (1) [c]()":    "[a](x) [b] (1) [c]()",
		`[a \[b\] c](1)`:          `a \[b\] c`,
		"[a [b](1)":               "[a b",
		"[a](1":                   "[a](1",
		"[](3)é":                  "é",
		`[a\`:                     `[a\`,
	} {
		if got := (message{Text: text, Arguments: []string{"x", "y"}}).say(); got != want {
			t.Errorf("%q says %q, want %q", text, got, want)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, name := range []string{"semgrep", "gosec", "trivy", "codeql", "hand"} {
		f.Add(sample(f, name))
	}
	f.Add([]byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"T"},"extensions":[{}]},"results":[{"ruleId":"/","rule":{"index":0,"toolComponent":{"index":9}},"locations":[{}],"level":"none"}]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		runs, err := Read(bytes.NewReader(data))
		if err != nil {
			return
		}
		for _, r := range runs {
			for _, x := range r.Results {
				if x.Message == "" || x.Severity != "high" && x.Severity != "medium" && x.Severity != "low" || x.Line < 0 || x.End < x.Line {
					t.Errorf("%+v", x)
				}
			}
		}
	})
}

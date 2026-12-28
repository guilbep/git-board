// Package sarif reads what a security scanner writes: a SARIF 2.1 file,
// the results and what git-board needs of each (ADR 0001, section 12). It knows
// no git and no board. An error names a place in the file, never what is
// there: a finding's text goes into no error, log or trace.
package sarif

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Max is how large a file may be.
const Max = 10 << 20

// ErrTooBig is a file larger than Max.
var ErrTooBig = fmt.Errorf("the scan has more than %d MB: scan with fewer rules, or fewer folders", Max>>20)

// What a file can hold at most. It is small, and says how much memory it
// takes: a few bytes can name a long text many times.
const (
	maxParts  = 400_000 // its objects
	maxListed = 1000    // the runs, and a run's tools and commits
	maxText   = 16 << 10
	maxName   = 1000
	maxFile   = 4096
	maxPrints = 10 // of one result
)

// Why a result is no finding (Result.Skip).
const (
	Suppressed = "suppressed" // the scanner found it, and was told to ignore it
	NoProblem  = "no problem" // it found it, and calls it no problem
	Passed     = "passed"     // it looked, and found nothing
)

// Run is one scan of one tool.
type Run struct {
	Tool       string   // its name: "Semgrep OSS"
	Commits    []string // the commits it says it scanned
	Unfinished bool     // it has no results at all, or says that it failed
	Results    []Result
}

// Result is one thing a tool reports.
type Result struct {
	Rule     string // its id; "" for none
	About    string // the rule's short description
	Severity string // high, medium or low
	Message  string
	// Files are the names the file may have, the likeliest first: an
	// absolute one without file://, a relative one. None for no file.
	Files     []string
	Line, End int // the lines, from 1; 0 for none
	// Prints are its fingerprints that can tell it from the others.
	Prints map[string]string
	Skip   string // Suppressed, NoProblem, Passed, or "" for a finding
	InCode bool   // suppressed by a comment in the code
}

type message struct {
	Text      string   `json:"text"`
	ID        string   `json:"id"`
	Arguments []string `json:"arguments"`
}

type texts map[string]message

type rule struct {
	ID         string  `json:"id"`
	Short      message `json:"shortDescription"`
	Messages   texts   `json:"messageStrings"`
	Config     config  `json:"defaultConfiguration"`
	Properties props   `json:"properties"`
}

type config struct {
	Level string `json:"level"`
}

type props struct {
	Severity score `json:"security-severity"`
}

// score is a number, that tools write as a number or as a text; nil for
// none, or for a word.
type score struct{ of *float64 }

func (s *score) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) != nil {
		text = string(data)
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		s.of = &f
	}
	return nil
}

type tool struct {
	Name     string `json:"name"`
	Rules    []rule `json:"rules"`
	Messages texts  `json:"globalMessageStrings"`
}

type place struct {
	URI   string `json:"uri"`
	Base  string `json:"uriBaseId"`
	Index *int   `json:"index"`
}

type result struct {
	RuleID    string `json:"ruleId"`
	RuleIndex *int   `json:"ruleIndex"`
	Rule      struct {
		ID    string `json:"id"`
		Index *int   `json:"index"`
		Tool  struct {
			Name  string `json:"name"`
			Index *int   `json:"index"`
		} `json:"toolComponent"`
	} `json:"rule"`
	Message   message `json:"message"`
	Locations []struct {
		Physical struct {
			File   place `json:"artifactLocation"`
			Region struct {
				Start int `json:"startLine"`
				End   int `json:"endLine"`
			} `json:"region"`
		} `json:"physicalLocation"`
	} `json:"locations"`
	Prints       map[string]string `json:"fingerprints"`
	Partial      map[string]string `json:"partialFingerprints"`
	Kind         string            `json:"kind"`
	Level        string            `json:"level"`
	Baseline     string            `json:"baselineState"`
	Suppressions []suppression     `json:"suppressions"`
	Properties   props             `json:"properties"`
}

type suppression struct {
	Kind   string `json:"kind"`
	Status string `json:"status"` // none is accepted
}

func (s suppression) holds() bool { return s.Status != "rejected" && s.Status != "underReview" }

type run struct {
	Tool struct {
		Driver     *tool  `json:"driver"`
		Extensions []tool `json:"extensions"`
	} `json:"tool"`
	Results     *[]result `json:"results"`
	Invocations []struct {
		OK *bool `json:"executionSuccessful"`
	} `json:"invocations"`
	Bases     map[string]place `json:"originalUriBaseIds"`
	Artifacts []struct {
		File place `json:"location"`
	} `json:"artifacts"`
	Versions []struct {
		Commit string `json:"revisionId"`
	} `json:"versionControlProvenance"`
}

// Read reads a file's scans. A problem of the file is said with its place
// and what to repair.
func Read(r io.Reader) ([]Run, error) {
	data, err := io.ReadAll(io.LimitReader(r, Max+1))
	if err != nil {
		return nil, err
	}
	if len(data) > Max {
		return nil, ErrTooBig
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if bytes.Count(data, []byte("{"))+bytes.Count(data, []byte("null")) > maxParts {
		return nil, errors.New("the scan has too many parts: scan with fewer rules, or fewer folders")
	}
	var log struct {
		Version *string `json:"version"`
		Runs    *[]run  `json:"runs"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := d.Decode(&log); err != nil {
		return nil, broken(err, d.InputOffset())
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the scan holds more than one JSON value: give one SARIF file at a time")
	}
	switch {
	case log.Version == nil:
		return nil, errors.New("this is no SARIF file: it has no version. Ask the scanner for SARIF 2.1.0")
	case *log.Version != "2.1" && !strings.HasPrefix(*log.Version, "2.1."):
		return nil, errors.New("this SARIF file has another version: ask the scanner for SARIF 2.1.0")
	case log.Runs == nil || len(*log.Runs) == 0:
		return nil, errors.New("this SARIF file has no runs: the scanner wrote no scan")
	}
	out := make([]Run, len(*log.Runs))
	for i, r := range *log.Runs {
		if len(*log.Runs) > maxListed || len(r.Tool.Extensions) > maxListed || len(r.Versions) > maxListed {
			return nil, fmt.Errorf("the scan has more than %d runs, or one of its runs as many tool.extensions or versionControlProvenance: give one scan at a time", maxListed)
		}
		if r.Tool.Driver == nil || strings.TrimSpace(r.Tool.Driver.Name) == "" {
			return nil, fmt.Errorf("runs[%d] has no tool.driver.name: write the scanner's name there", i)
		}
		out[i] = r.read()
	}
	return out, nil
}

// fields are the names an error may say: all others are the file's own.
var fields = strings.Fields(`version runs tool driver extensions name rules id shortDescription text arguments messageStrings
	defaultConfiguration level globalMessageStrings results ruleId ruleIndex rule index toolComponent message locations physicalLocation
	artifactLocation uri uriBaseId region startLine endLine fingerprints partialFingerprints kind baselineState suppressions status
	properties invocations executionSuccessful originalUriBaseIds artifacts location versionControlProvenance revisionId`)

// keyed are the fields whose keys the file chooses.
var keyed = []string{"fingerprints", "partialFingerprints", "messageStrings", "globalMessageStrings", "originalUriBaseIds"}

// broken says where the file does not read, without a word of it.
func broken(err error, read int64) error {
	var typ *json.UnmarshalTypeError
	if !errors.As(err, &typ) {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			read = syntax.Offset
		}
		return fmt.Errorf("the scan is not JSON at byte %d: give the file as the scanner wrote it", read)
	}
	at := ""
	for f := range strings.SplitSeq(typ.Field, ".") {
		if n, err := strconv.Atoi(f); err == nil {
			at += fmt.Sprintf("[%d]", n)
		} else if slices.Contains(fields, f) {
			at = strings.TrimPrefix(at+"."+f, ".")
		} else {
			break
		}
		if slices.Contains(keyed, f) { // what follows is a key of the file's own
			break
		}
	}
	if at == "" {
		return errors.New("this is no SARIF file: a JSON object with version and runs is asked for")
	}
	return fmt.Errorf("%s has the wrong type at byte %d of the scan: SARIF 2.1.0 asks for another", at, typ.Offset)
}

func (r run) read() Run {
	out := Run{Tool: named(r.Tool.Driver.Name), Unfinished: r.Results == nil}
	for _, v := range r.Versions {
		if v.Commit != "" && !slices.Contains(out.Commits, v.Commit) {
			out.Commits = append(out.Commits, v.Commit)
		}
	}
	for _, v := range r.Invocations {
		out.Unfinished = out.Unfinished || v.OK != nil && !*v.OK
	}
	if r.Results == nil {
		return out
	}
	tools := append([]tool{*r.Tool.Driver}, r.Tool.Extensions...)
	at := ruleIndex{byID: map[ruleKey]*rule{}, in: map[string]int{}, tool: map[string]int{}}
	for i, t := range tools {
		if _, ok := at.tool[t.Name]; !ok {
			at.tool[t.Name] = i
		}
		for j := range t.Rules {
			ru := &t.Rules[j]
			ru.ID, ru.Short.Text = named(ru.ID), clip(ru.Short.Text, maxName)
			if k := (ruleKey{i, ru.ID}); at.byID[k] == nil {
				at.byID[k] = ru
			}
			if _, ok := at.in[ru.ID]; !ok {
				at.in[ru.ID] = i
			}
		}
	}
	seen := map[string]int{} // a fingerprint on several results tells none of them
	for _, x := range *r.Results {
		for k, v := range x.prints() {
			seen[k+"\x00"+v]++
		}
	}
	done := map[string]string{}
	for _, x := range *r.Results {
		if x.Baseline == "absent" { // of an older scan
			continue
		}
		x.RuleID, x.Rule.ID = named(x.RuleID), named(x.Rule.ID)
		about, from := x.rule(tools, at)
		o := Result{Rule: first(x.RuleID, x.Rule.ID, about.ID), About: about.Short.Text}
		o.Severity, o.Skip = x.severity(about)
		o.InCode = o.Skip == Suppressed && slices.ContainsFunc(x.Suppressions, func(s suppression) bool { return s.holds() && s.Kind == "inSource" })
		o.Message = first(x.Message.saying(done, about.Messages, from.Messages), o.About, "The scanner gives no message.")
		if len(x.Locations) > 0 {
			at := x.Locations[0].Physical
			o.Files = r.files(at.File)
			if len(o.Files) > 0 && at.Region.Start > 0 {
				o.Line, o.End = at.Region.Start, max(at.Region.Start, at.Region.End)
			}
		}
		mine := x.prints()
		for _, k := range slices.Sorted(maps.Keys(mine)) {
			if seen[k+"\x00"+mine[k]] == 1 && len(o.Prints) < maxPrints {
				if o.Prints == nil {
					o.Prints = map[string]string{}
				}
				o.Prints[k] = mine[k]
			}
		}
		out.Results = append(out.Results, o)
	}
	return out
}

// ruleIndex finds a rule, however many tools and results there are.
type ruleIndex struct {
	byID map[ruleKey]*rule
	in   map[string]int // a rule's id -> the first part that has it
	tool map[string]int // a part's name -> the first of that name
}

type ruleKey struct {
	tool int
	id   string
}

// rule is the rule a result names, and the part of the tool that has it;
// empty ones for a rule the file does not describe.
func (x result) rule(tools []tool, at ruleIndex) (rule, tool) {
	id, index := first(x.RuleID, x.Rule.ID), x.RuleIndex
	if index == nil {
		index = x.Rule.Index
	}
	in := -1 // the part it names
	if i := x.Rule.Tool.Index; i != nil && *i >= 0 && *i+1 < len(tools) {
		in = *i + 1
	} else if n := x.Rule.Tool.Name; n != "" {
		if i, ok := at.tool[n]; ok {
			in = i
		}
	}
	if index != nil && *index >= 0 {
		if t := tools[max(in, 0)]; *index < len(t.Rules) {
			// CA1000/1 is a part of the rule CA1000. An index that leads to
			// another rule than the id is wrong: the id stands
			if ru := t.Rules[*index]; id == "" || id == ru.ID || strings.HasPrefix(id, ru.ID+"/") {
				return ru, t
			}
		}
	}
	for id != "" {
		i, ok := at.in[id]
		if in >= 0 {
			i, ok = in, true
		}
		if ru := at.byID[ruleKey{i, id}]; ok && ru != nil {
			return *ru, tools[i]
		}
		id = id[:max(strings.LastIndex(id, "/"), 0)]
	}
	return rule{}, tool{}
}

// severity is the result's: its score's, as GitHub reads it, else its
// level's, its rule's when it has none. skip says why it is no finding.
func (x result) severity(of rule) (severity, skip string) {
	levels := map[string]string{"error": "high", "warning": "medium", "note": "low", "none": "low"}
	level := x.Level
	if levels[level] == "" {
		level = of.Config.Level
	}
	severity = first(levels[level], "medium") // the standard's own default is warning
	s := x.Properties.Severity.of
	if s == nil {
		s = of.Properties.Severity.of
	}
	switch {
	case s == nil:
	case *s >= 7:
		severity = "high"
	case *s >= 4:
		severity = "medium"
	default:
		severity = "low"
	}
	switch {
	case x.Kind == "pass" || x.Kind == "notApplicable":
		skip = Passed
	case slices.ContainsFunc(x.Suppressions, suppression.holds):
		skip = Suppressed
	case x.Kind == "informational" || level == "none":
		skip = NoProblem
	}
	return severity, skip
}

// say is a message's text: its own, or the one its id names in the rule or
// the tool, its {0} filled and a link to a place of the result, [text](1),
// as its text.
func (m message) say(in ...texts) string { return m.saying(nil, in...) }

// saying is say, with the texts done before that nothing fills: many
// results of a rule have the same one.
func (m message) saying(done map[string]string, in ...texts) string {
	text := m.Text
	for _, t := range in {
		if text == "" && m.ID != "" {
			text = t[m.ID].Text
		}
	}
	text = clip(text, maxText)
	if len(m.Arguments) > 0 {
		return strings.TrimSpace(unlink(fill(text, m.Arguments)))
	}
	out, ok := done[text]
	if !ok {
		if out = strings.TrimSpace(unlink(text)); done != nil {
			done[text] = out
		}
	}
	return out
}

// fill is a text with its {0}, {1}... filled, {{ and }} as one, no longer
// than maxText. By hand, as unlink is: a file can have a long text for each
// of many results, and a regular expression takes a millisecond for one.
func fill(text string, args []string) string {
	var b strings.Builder
	for b.Len() < maxText {
		i := strings.IndexAny(text, "{}")
		if i < 0 {
			break
		}
		b.WriteString(text[:i])
		text = text[i:]
		n := 1 // how much of the text is read
		p := text[:1]
		if strings.HasPrefix(text, "{{") || strings.HasPrefix(text, "}}") {
			n = 2
		} else if d := digits(text[1:]); text[0] == '{' && d > 0 && strings.HasPrefix(text[1+d:], "}") {
			n = d + 2
			if p = text[:n]; d < 10 {
				if k, _ := strconv.Atoi(text[1 : 1+d]); k < len(args) {
					p = args[k]
				}
			}
		}
		b.WriteString(clip(p, maxText-min(b.Len(), maxText))) // a short text can ask for a long one many times
		text = text[n:]
	}
	if b.Len() < maxText {
		b.WriteString(text)
	}
	return clip(b.String(), maxText)
}

// unlink is a text with each [text](1) as its text.
func unlink(text string) string {
	if !strings.Contains(text, "](") {
		return text
	}
	var b strings.Builder
	from, open := 0, -1 // what is written, and the last [ that can begin a link
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '[':
			open = i
		case '\\':
			if open >= 0 {
				i++ // \] ends no link
			}
		case ']':
			if d := digits(strings.TrimPrefix(text[i+1:], "(")); open >= 0 && d > 0 && text[i+1] == '(' && strings.HasPrefix(text[i+2+d:], ")") {
				b.WriteString(text[from:open])
				b.WriteString(text[open+1 : i])
				i += d + 2
				from = i + 1
			}
			open = -1
		}
	}
	b.WriteString(text[from:])
	return b.String()
}

// digits is how many digits a text begins with.
func digits(s string) int { return len(s) - len(strings.TrimLeft(s, "0123456789")) }

// clip is no more than n bytes of a text, whole characters.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// named is a name without spaces around it. A very long one is cut, and
// two of them stay apart.
func named(s string) string {
	if s = strings.TrimSpace(s); len(s) > maxName {
		h := sha256.Sum256([]byte(s))
		s = clip(s, maxName-20) + "…" + hex.EncodeToString(h[:8])
	}
	return s
}

// prints are the result's fingerprints that may be real ones: some tools
// write a sentence for them, or a column's number.
func (x result) prints() map[string]string {
	out := map[string]string{}
	for kind, m := range map[string]map[string]string{"": x.Prints, "partial ": x.Partial} {
		for k, v := range m {
			if len(v) >= 16 && !strings.ContainsAny(v, " \t\r\n") && strings.Trim(v, v[:1]) != "" {
				out[kind+k] = v
			}
		}
	}
	return out
}

// files are the names a place may mean.
func (r run) files(p place) []string {
	if p.URI == "" && p.Index != nil && *p.Index >= 0 && *p.Index < len(r.Artifacts) {
		p = r.Artifacts[*p.Index].File
	}
	if p.URI == "" || len(p.URI) > maxFile { // no file has such a name
		return nil
	}
	var out []string
	add := func(uri string) {
		if rest, ok := strings.CutPrefix(uri, "file://"); ok {
			uri = "/" + strings.TrimLeft(rest[max(strings.Index(rest, "/"), 0):], "/")
		}
		// as it is, and decoded: some tools write a space, others %20
		for _, name := range []string{uri, unescape(uri)} {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	if !strings.HasPrefix(p.URI, "/") && !strings.Contains(p.URI, "://") {
		uri, base := p.URI, p.Base
		seen := map[string]bool{}
		for { // a base can be in another one, or in itself
			b, ok := r.Bases[base]
			if !ok || b.URI == "" || seen[base] || len(b.URI)+len(uri) > maxFile {
				break
			}
			seen[base] = true
			uri, base = strings.TrimSuffix(b.URI, "/")+"/"+uri, b.Base
		}
		if uri != p.URI {
			add(uri)
		}
	}
	add(p.URI)
	return out
}

func unescape(uri string) string {
	if s, err := url.PathUnescape(uri); err == nil {
		return s
	}
	return uri
}

func first(of ...string) string {
	for _, s := range of {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

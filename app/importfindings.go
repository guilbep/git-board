package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/tools/sarif"
	"github.com/guilbep/git-board/tools/ship"
)

// The import of a scanner's findings (docs/plans/251-import-findings-from-sarif.md):
// it does what typing each would do, in the same place, and publishes
// none. A finding that exists is never closed, opened or changed. What the
// file says goes into no error, log or trace: they have counts and ids.

// maxImport is how many new findings one import adds: nobody reads more.
const maxImport = 100

// Imported is what an import did.
type Imported struct {
	New   int `json:"new"`
	Known int `json:"known"`
	Left  int `json:"left_out"`
	// Says are its answer's lines, the terminal's and the page's.
	Says []string `json:"says"`
}

// scanned is a result of the scan in this repository.
type scanned struct {
	sarif.Result
	tool   string
	path   string   // its file's name here; "" for none
	prints []string // its line's text first, then its fingerprints
	starts []string // for a suppressed one, what its line's text starts with, the longest first
	known  *cycle.Finding
}

// repeated is a finding marked fixed that the scan has again, and in which
// way (cycle.Reported and the others).
type repeated struct {
	cycle.Finding
	way string
}

// ReadScan reads a scan's text for CycleAct.Scan, no more than an import
// takes.
func ReadScan(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, sarif.Max+1))
	if err == nil && len(data) > sarif.Max {
		err = usagef("%v", sarif.ErrTooBig)
	}
	return string(data), err
}

// importFindings adds the findings of the scan a.Scan that are new, and
// records which of those an agent marked fixed it still reports.
func (b *Board) importFindings(ctx context.Context, cur CycleView, a CycleAct) (*Imported, *KeptHere, error) {
	ev := cur.Evidence
	if err := securityHere(ctx, ev); err != nil {
		return nil, nil, err
	}
	if b.Issues.Me == "" {
		return nil, nil, people.ErrNoMe
	}
	if a.Scan == "" {
		return nil, nil, usagef("give the scan's file, in the SARIF format")
	}
	runs, err := sarif.Read(strings.NewReader(a.Scan))
	if err != nil {
		return nil, nil, usagef("%v", err)
	}
	from, commit, err := b.scannedRange(ctx, ev, a.Commit, runs)
	if err != nil {
		return nil, nil, err
	}
	results, err := b.placeResults(ctx, commit, runs)
	if err != nil {
		return nil, nil, err
	}
	touched, err := b.Code().Touched(ctx, from, commit)
	if err != nil {
		return nil, nil, err
	}
	var findings []cycle.Finding
	if ev.Security != nil {
		findings = ev.Security.Findings
	}
	matchKnown(results, findings)

	var fresh []*scanned
	var again []repeated // marked fixed, and reported again by a scan that is not older
	left := map[string]int{}
	out := &Imported{}
	older := map[string]bool{}
	for i := range results {
		x := &results[i]
		why := ""
		switch {
		case x.Skip == sarif.Suppressed && x.known != nil && x.known.State == "fixed" && x.known.SettledAgent != nil && !b.olderScan(ctx, older, commit, ev.Head, x.known.SettledCommit):
			// to tell the scanner to ignore it is no fix
			out.Known++
			again = append(again, repeated{*x.known, map[bool]string{true: cycle.IgnoredInCode, false: cycle.Ignored}[x.InCode]})
			continue
		case x.Skip != "":
			why = x.Skip
		case x.known != nil:
			out.Known++
			if x.known.State == "fixed" && !b.olderScan(ctx, older, commit, ev.Head, x.known.SettledCommit) {
				again = append(again, repeated{*x.known, cycle.Reported})
			}
			continue
		case a.All:
		case len(x.Files) == 0:
			why = "no file"
		case x.path == "":
			why = "elsewhere"
		default:
			t, ok := touched[x.path]
			// a tool that checks a whole file, as a lock file, points at its
			// first line
			if !ok || x.Line > 1 && !t.Has(x.Line, x.End) {
				why = "unchanged"
			}
		}
		if why != "" {
			left[why]++
			out.Left++
			continue
		}
		fresh = append(fresh, x)
	}
	if len(fresh) > maxImport {
		return nil, nil, usagef("%s: one import takes %d. Scan with fewer rules", ofRules(fresh), maxImport)
	}
	out.New = len(fresh)

	now := time.Now().UTC().Truncate(time.Second)
	var here, board []findingEntry
	entry := func(id, body string, meta map[string]string) findingEntry {
		meta["cycle:step"], meta["security:commit"] = cycle.Security, commit
		a.named(meta)
		return findingEntry{ID: id, Author: b.Issues.Me, Time: now, Body: body, Meta: meta}
	}
	var kept *KeptHere
	if len(fresh) > 0 {
		to := &board
		if why := b.whyNotPrivate(ctx); len(why) > 0 {
			to, kept = &here, b.keptHere(cur.ID, why)
		}
		slices.SortStableFunc(fresh, func(x, y *scanned) int {
			return slices.Index(cycle.Severities, x.Severity) - slices.Index(cycle.Severities, y.Severity)
		})
		ids := map[string]bool{}
		for _, f := range findings {
			ids[f.ID] = true
		}
		for _, x := range fresh {
			// the place in the count of those with the same line's text:
			// two imports at once give the same id to the same result
			id := ""
			for n := 0; id == "" || ids[id]; n++ {
				id = hashed(cur.ID, x.prints[0], strconv.Itoa(n))[:40] + ":0"
			}
			ids[id] = true
			*to = append(*to, entry(id, cycle.FindingText(x.Severity, x.path, x.Line, cycle.Quoted(x.text())), x.meta()))
		}
	}
	for _, f := range again {
		// one that waits for a person already is not recorded twice
		if f.SettledAgent == nil || f.Still != "" {
			continue
		}
		e := entry(hashed(cur.ID, f.ID, commit, f.SettledAt.String())[:40]+":0",
			"**Security finding, still reported"+at(commit)+":**\n\n"+cycle.Quoted(firstLine(f.Text)+"\n\nAn agent marked this fixed, and "+f.Tool+cycle.StillWords(f.way)),
			map[string]string{"security:of": f.ID, "security:still": f.way, "security:tool": f.Tool})
		if f.Here { // it goes where its finding is
			here = append(here, e)
		} else {
			board = append(board, e)
		}
	}
	if len(here) > 0 {
		if err := b.hereFindings().Add(ctx, cur.ID, here...); err != nil {
			return nil, nil, err
		}
	}
	if len(board) > 0 {
		past := make([]issues.Past, len(board))
		for i, e := range board {
			e.Meta["security:id"] = e.ID
			past[i] = issues.Past{Author: e.Author, At: e.Time, Body: e.Body, Meta: e.Meta}
		}
		if err := b.Issues.AddPast(ctx, cur.ID, past, func(p issues.Past, c issues.Comment) bool {
			return c.Origin == nil && c.Meta["security:id"] == p.Meta["security:id"] && c.Meta["security:severity"] == p.Meta["security:severity"] && c.Body == p.Body
		}); err != nil {
			return nil, nil, err
		}
	}
	out.Says = says(runs, results, findings, fresh, again, left, out)
	return out, kept, nil
}

// scannedRange is where the issue's branch left its base, and the commit
// scanned: the one given, else the one the file names, else the branch's
// head. One that the branch does not have is refused: its lines are others.
func (b *Board) scannedRange(ctx context.Context, ev cycle.Input, given string, runs []sarif.Run) (from, commit string, err error) {
	if ev.Head == "" || ev.Base == "" {
		return "", "", usagef("no branch names this issue yet, so nothing says which lines are its own")
	}
	want, bad := given, usagef("the commit %q is not on the issue's branch", given)
	if given == "" {
		want = ev.Head
		var named []string
		for _, r := range runs {
			named = append(named, r.Commits...)
		}
		slices.Sort(named)
		if named = slices.Compact(named); len(named) > 0 {
			// what the file says is not repeated
			want, bad = named[0], usagef("the scan names a commit that is not on the issue's branch: say which one was scanned with --commit")
			if len(named) > 1 || !sha.MatchString(want) {
				return "", "", bad
			}
		}
	}
	if commit, err = ship.Git(ctx, b.Dir, "rev-parse", "--verify", "-q", "--end-of-options", want+"^{commit}"); err != nil {
		return "", "", bad
	}
	if on, err := ship.IsAncestor(ctx, b.Dir, commit, ev.Head); err != nil || !on {
		return "", "", bad
	}
	in := ev
	in.Head = commit
	if from, err = b.forkOf(ctx, in); err != nil {
		return "", "", fmt.Errorf("%s and %s: %w", in.Base, in.Branch, err)
	}
	if from == commit && commit != ev.Head { // the base's own
		return "", "", bad
	}
	return from, commit, nil
}

// placeResults are the scan's results, each with its file's name in this
// repository at the commit and what tells it from the others.
func (b *Board) placeResults(ctx context.Context, commit string, runs []sarif.Run) ([]scanned, error) {
	names, err := b.Code().Files(ctx, commit)
	if err != nil {
		return nil, err
	}
	there := make(map[string]bool, len(names))
	for _, n := range names {
		if !strings.ContainsFunc(n, unicode.IsControl) { // such a name could write lines of its own
			there[n] = true
		}
	}
	roots, err := b.roots(ctx)
	if err != nil {
		return nil, err
	}
	var out []scanned
	read := map[string]bool{}
	for _, r := range runs {
		for _, x := range r.Results {
			s := scanned{Result: x, tool: r.Tool, path: hereName(x.Files, roots, there)}
			if s.path != "" && !read[s.path] {
				read[s.path] = true
			}
			out = append(out, s)
		}
	}
	paths := make([]string, 0, len(read))
	for p := range read {
		paths = append(paths, p)
	}
	texts, err := b.Code().ReadFiles(ctx, commit, paths)
	if err != nil {
		return nil, err
	}
	lines := make(map[string][]string, len(texts))
	for p, t := range texts {
		lines[p] = strings.Split(strings.TrimSuffix(string(t), "\n"), "\n")
	}
	for i := range out {
		x := &out[i]
		file, kind, text := x.path, "text", ""
		if x.path == "" {
			x.Line, x.End = 0, 0
			if len(x.Files) > 0 {
				file = x.Files[0]
			}
		} else if ls := lines[x.path]; x.Line > len(ls) { // the file is another one than was scanned
			x.Line, x.End = 0, 0
		} else if x.Line > 0 {
			text = strings.Join(strings.Fields(ls[x.Line-1]), "")
		}
		if text == "" {
			kind, text = "message", x.Message
		}
		x.prints = []string{hashed(kind, x.tool, x.Rule, file, text)[:32]}
		if line := []rune(text); kind == "text" && x.Skip == sarif.Suppressed {
			// the comment that tells the scanner to ignore it is often at the
			// line's end, and the finding is of the line without it
			for n := min(len(line), 500) - 1; n > 0; n-- {
				x.starts = append(x.starts, hashed(kind, x.tool, x.Rule, file, string(line[:n]))[:32])
			}
		}
		for name, v := range x.Prints {
			x.prints = append(x.prints, hashed("print", x.tool, x.Rule, file, name, v)[:32])
		}
		slices.Sort(x.prints[1:])
	}
	return out, nil
}

// roots are the folders of this clone's worktrees, the longest first: one
// can be inside another.
func (b *Board) roots(ctx context.Context) ([]string, error) {
	out, err := gitRunIn(ctx, b.Dir, "", "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	roots := []string{b.Dir}
	for l := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			roots = append(roots, p)
		}
	}
	for i, r := range roots {
		roots[i] = strings.Trim(strings.ReplaceAll(r, "\\", "/"), "/")
	}
	slices.SortFunc(roots, func(x, y string) int { return len(y) - len(x) })
	return roots, nil
}

// hereName is the first of a file's names that git lists, "" for none. It
// is only compared: no file is opened, so ../.. leads nowhere.
func hereName(names, roots []string, there map[string]bool) string {
	for _, n := range names {
		for _, n := range []string{n, strings.ReplaceAll(n, "\\", "/")} { // as Windows writes it
			if n = path.Clean(n); there[n] {
				return n
			}
			for _, r := range roots {
				if in, ok := strings.CutPrefix(strings.TrimLeft(n, "/"), r+"/"); ok && there[in] {
					return in
				}
			}
		}
	}
	return ""
}

// matchKnown gives each result the finding that is the same: a fingerprint
// says so, else the text of its line. A finding is one result's only, so
// equal lines are matched by their count. The suppressed ones come last, and
// theirs can be a line that only starts as the finding's does.
func matchKnown(results []scanned, findings []cycle.Finding) {
	by := map[string][]int{} // the findings with a print
	for i, f := range findings {
		for _, p := range f.Prints {
			by[p] = append(by[p], i)
		}
	}
	// of several, one that is open explains the result best; then one that
	// an agent marked fixed, as it may not be
	rank := func(f cycle.Finding) int {
		switch {
		case f.State == "open":
			return 0
		case f.State == "fixed" && f.SettledAgent != nil:
			return 1
		case f.State == "accepted":
			return 2
		}
		return 3
	}
	taken := make([]bool, len(findings))
	match := func(x *scanned, prints []string) {
		best := -1
		for _, p := range prints {
			for _, j := range by[p] {
				if !taken[j] && (best < 0 || rank(findings[j]) < rank(findings[best])) {
					best = j
				}
			}
		}
		if best >= 0 {
			taken[best], x.known = true, &findings[best]
		}
	}
	for _, skipped := range []bool{false, true} {
		for _, prints := range []func(x *scanned) []string{
			func(x *scanned) []string { return x.prints[1:] },
			func(x *scanned) []string { return x.prints[:1] },
			func(x *scanned) []string { return x.starts },
		} {
			for i := range results {
				if x := &results[i]; x.known == nil && (x.Skip != "") == skipped {
					match(x, prints(x))
				}
			}
		}
	}
}

// olderScan says that the scan's commit is before the one the finding was
// fixed at: it proves nothing. Only a commit of the branch counts, as an
// answer can name any.
func (b *Board) olderScan(ctx context.Context, known map[string]bool, commit, head, fixed string) bool {
	if fixed == "" || fixed == commit {
		return false
	}
	is, ok := known[fixed]
	if !ok {
		before, err := ship.IsAncestor(ctx, b.Dir, commit, fixed)
		on, herr := ship.IsAncestor(ctx, b.Dir, fixed, head)
		is = err == nil && herr == nil && before && on
		known[fixed] = is
	}
	return is
}

// text is the finding's text: the message, then who says so.
func (x *scanned) text() string {
	from := plainName(x.tool)
	if x.Rule != "" {
		from += ", rule " + plainName(x.Rule)
	}
	if about := plainName(x.About); about != "" && about != PlainLine(x.Message) {
		from += ": " + about
	}
	if x.path == "" && len(x.Files) > 0 {
		from = "In " + plainName(x.Files[0]) + ", which is not in this repository.\n\n" + from
	}
	return cut(plainLines(x.Message), 4000-len([]rune(from))-2) + "\n\n" + from
}

func (x *scanned) meta() map[string]string {
	meta := map[string]string{"security:severity": x.Severity, "security:tool": plainName(x.tool), "security:prints": strings.Join(x.prints, " ")}
	if x.Rule != "" {
		meta["security:rule"] = plainName(x.Rule)
	}
	if x.path != "" {
		meta["security:path"] = x.path
	}
	if x.Line > 0 {
		meta["security:line"] = strconv.Itoa(x.Line)
	}
	return meta
}

// says is the import's answer: the counts, then what needs a person.
func says(runs []sarif.Run, results []scanned, findings []cycle.Finding, fresh []*scanned, again []repeated, left map[string]int, n *Imported) []string {
	var out []string
	in, lost := false, ""
	for _, x := range results {
		in = in || x.path != ""
		if lost == "" && x.path == "" && len(x.Files) > 0 {
			lost = plainName(x.Files[0])
		}
	}
	if !in && lost != "" {
		out = append(out, "No file of this scan is in this repository, as "+lost+". A scan made in a container has other folders.")
	}
	head := "No new finding"
	if n.New > 0 {
		var of []string
		for _, s := range cycle.Severities {
			if k := bySeverity(fresh, s); k > 0 {
				of = append(of, fmt.Sprintf("%d %s", k, s))
			}
		}
		head = count(n.New, "new finding", "new findings") + " (" + strings.Join(of, ", ") + ")"
	}
	if n.Known > 0 {
		head += fmt.Sprintf(", %d already known", n.Known)
	}
	if n.Left > 0 {
		head += fmt.Sprintf(", %d left out", n.Left)
	}
	out = append(out, head+".")
	if k := bySeverity(fresh, "high"); k == 1 {
		out = append(out, "The high one holds the merge until it is fixed or accepted.")
	} else if k > 1 {
		out = append(out, "The high ones hold the merge until they are fixed or accepted.")
	}
	var why []string
	for _, w := range []struct {
		key, says string
		all       bool
	}{
		{"unchanged", "on lines this issue did not change", true},
		{sarif.Suppressed, "suppressed in the file", false},
		{sarif.NoProblem, "not a problem, as the scanner says", false},
		{"elsewhere", "not in this repository", true},
		{"no file", "with no file", true},
	} {
		if k := left[w.key]; k > 0 {
			s := fmt.Sprintf("%d %s", k, w.says)
			if w.all {
				s += map[bool]string{true: " (--all takes it)", false: " (--all takes them)"}[k == 1]
			}
			why = append(why, s)
		}
	}
	if len(why) > 0 {
		out = append(out, "Left out: "+strings.Join(why, ", ")+".")
	}
	for _, f := range again {
		at := ""
		if f.Path != "" {
			at = " " + f.Path
			if l := cmp.Or(f.HeadLine, f.Line); l > 0 {
				at += fmt.Sprintf(":%d", l)
			}
		}
		id, place, _ := strings.Cut(f.ID, ":")
		ref := id[:min(7, len(id))] + ":" + place + at
		out = append(out, map[string]string{
			cycle.Reported:      "Marked fixed, and the scan still reports it: " + ref,
			cycle.IgnoredInCode: "Marked fixed, and the scan still finds it: " + ref + ". The code tells the scanner to ignore it.",
			cycle.Ignored:       "Marked fixed, and the scan still finds it: " + ref + ". The scanner was told to ignore it.",
		}[f.way])
		if f.SettledAgent != nil && f.Severity == "high" {
			out = append(out, "An agent marked it fixed: it holds the merge until a person confirms.")
		}
	}
	// open ones of these tools that no result is: another set of rules may
	// have run, so they stay
	var tools []string
	for _, r := range runs {
		if r.Unfinished {
			out = append(out, "This scan did not finish: it may miss problems.")
		}
		if t := plainName(r.Tool); !slices.Contains(tools, t) {
			tools = append(tools, t)
		}
	}
	seen := map[string]bool{}
	for _, x := range results {
		if x.known != nil {
			seen[x.known.ID] = true
		}
	}
	for _, t := range tools {
		k := 0
		for _, f := range findings {
			if f.Tool == t && f.State == "open" && !seen[f.ID] {
				k++
			}
		}
		if k > 0 {
			out = append(out, "Not in this scan, left as "+map[bool]string{true: "it is", false: "they are"}[k == 1]+": "+count(k, "finding", "findings")+" of "+t+".")
		}
	}
	return out
}

func bySeverity(xs []*scanned, severity string) (n int) {
	for _, x := range xs {
		if x.Severity == severity {
			n++
		}
	}
	return n
}

// ofRules are the counts of too many findings, by rule, without the rules'
// names: this goes into an error.
func ofRules(xs []*scanned) string {
	by := map[string]int{}
	for _, x := range xs {
		by[x.tool+"\x00"+x.Rule]++
	}
	var ns []int
	for _, n := range by {
		ns = append(ns, n)
	}
	slices.SortFunc(ns, func(a, b int) int { return b - a })
	words := make([]string, 0, 6)
	for i, n := range ns {
		if i == 5 {
			words = append(words, "…")
			break
		}
		words = append(words, strconv.Itoa(n))
	}
	return fmt.Sprintf("%d new findings, of %s (%s)", len(xs), count(len(ns), "rule", "rules"), strings.Join(words, ", "))
}

// hashed names its parts, each apart from the others.
func hashed(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d %s", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// plainName is a name of a file that others wrote, on one line, no longer
// than 200 characters.
func plainName(s string) string { return cut(PlainLine(s), 200) }

// plainLines is PlainLine for a text of several lines.
func plainLines(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	ls := strings.Split(s, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimRight(plainText(l), " ")
	}
	return strings.Trim(strings.Join(ls, "\n"), "\n")
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

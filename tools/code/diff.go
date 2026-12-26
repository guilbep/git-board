package code

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A branch's changes for the cycle's Review: the files and one file's
// diff, read with git (version 1's store/diff.go, on Repo). go-git has no
// rename detection, numstat or attributes.

// diffArgs are what every diff here runs with: no colour, no external
// diff or textconv the user set, renames found.
var diffArgs = []string{"diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M"}

// rev refuses a revision git would read as an option.
func rev(revs ...string) error {
	for _, r := range revs {
		if r == "" || strings.HasPrefix(r, "-") {
			return fmt.Errorf("not a revision: %q", r)
		}
	}
	return nil
}

// MergeBase is where two revisions' histories meet.
func (r Repo) MergeBase(ctx context.Context, x, y string) (string, error) {
	if err := rev(x, y); err != nil {
		return "", err
	}
	out, err := r.git(ctx, "merge-base", x, y)
	return strings.TrimSpace(string(out)), err
}

// FileStat is one file a diff changes.
type FileStat struct {
	Path      string `json:"path"`
	From      string `json:"from,omitempty"` // renamed from
	Status    string `json:"status"`         // added, changed, deleted, renamed
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	Binary    bool   `json:"binary,omitempty"`
	Generated bool   `json:"generated,omitempty"` // linguist-generated in .gitattributes at to
	Large     bool   `json:"large,omitempty"`     // more than LargeLines lines changed
	Blob      string `json:"blob"`                // the file's blob at to: what a viewed mark remembers
}

// LargeLines is where a file's changes count as large: version 1's 3,000
// lines added and removed. A large file loads only when asked.
const LargeLines = 3000

var statuses = map[byte]string{'A': "added", 'M': "changed", 'D': "deleted", 'R': "renamed", 'C': "added", 'T': "changed"}

// DiffStat lists the files changed from one commit to another, renames
// found, and which of them .gitattributes at to marks linguist-generated:
// two gits.
func (r Repo) DiffStat(ctx context.Context, from, to string) ([]FileStat, error) {
	if err := rev(from, to); err != nil {
		return nil, err
	}
	out, err := r.git(ctx, append(diffArgs, "--raw", "--no-abbrev", "--numstat", "-z", from, to, "--")...)
	if err != nil {
		return nil, err
	}
	// -z: the --raw entries (":modes blobs status\0path\0[path\0]"), then
	// the --numstat ones ("added\tdeleted\tpath\0", or for a rename
	// "added\tdeleted\t\0from\0to\0"); a binary file's counts are "-"
	tok := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	blobs, status := map[string]string{}, map[string]string{}
	files := []FileStat{}
	for i := 0; i < len(tok); i++ {
		t := tok[i]
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, ":") {
			f := strings.Fields(t)
			if len(f) < 5 || i+1 >= len(tok) {
				return nil, fmt.Errorf("git diff --raw: %q", t)
			}
			path := tok[i+1]
			i++
			if f[4][0] == 'R' || f[4][0] == 'C' {
				path = tok[i+1]
				i++
			}
			blobs[path], status[path] = f[3], statuses[f[4][0]]
			continue
		}
		counts := strings.SplitN(t, "\t", 3)
		if len(counts) != 3 {
			return nil, fmt.Errorf("git diff --numstat: %q", t)
		}
		f := FileStat{Path: counts[2]}
		if f.Path == "" && i+2 < len(tok) {
			f.From, f.Path = tok[i+1], tok[i+2]
			i += 2
		}
		if counts[0] == "-" {
			f.Binary = true
		} else {
			f.Added, _ = strconv.Atoi(counts[0])
			f.Deleted, _ = strconv.Atoi(counts[1])
		}
		f.Blob, f.Status = blobs[f.Path], status[f.Path]
		if f.Status == "deleted" {
			f.Blob = ""
		}
		f.Large = f.Added+f.Deleted > LargeLines
		files = append(files, f)
	}
	if len(files) == 0 {
		return files, nil
	}
	args := []string{"check-attr", "--source=" + to, "-z", "linguist-generated", "--"}
	for _, f := range files {
		args = append(args, f.Path)
	}
	attrs, err := r.git(ctx, args...)
	if err != nil {
		return files, nil // no attributes read: none generated
	}
	// "path\0attribute\0value\0" for each path, in order
	at := strings.Split(string(attrs), "\x00")
	generated := map[string]bool{}
	for i := 0; i+2 < len(at); i += 3 {
		generated[at[i]] = at[i+2] == "set" || at[i+2] == "true"
	}
	for i := range files {
		files[i].Generated = generated[files[i].Path]
	}
	return files, nil
}

// Touched is a file that a range of commits added, changed or renamed: its
// lines that are new at the end of the range, as first and last ones. None
// for one that only lost lines, or its name; all of them for one that changed
// while git tells no line of it, or that is too large to ask (MaxText).
type Touched [][2]int

// Has says that the range wrote one of the lines from first to last.
func (t Touched) Has(first, last int) bool {
	return slices.ContainsFunc(t, func(l [2]int) bool { return first <= l[1] && last >= l[0] })
}

// Touched are the files at to that the commits since from changed, by
// path, with their lines: three gits for all of them. A deleted file has none.
func (r Repo) Touched(ctx context.Context, from, to string) (map[string]Touched, error) {
	if err := rev(from, to); err != nil {
		return nil, err
	}
	// each option is said, whatever the person's settings of git are
	out, err := r.git(ctx, append(diffArgs, "--raw", "--no-abbrev", "-z", "--no-relative", from, to, "--")...)
	if err != nil {
		return nil, err
	}
	// the --raw entries, as DiffStat reads them
	var blobs, names []string // a blob of the diff, and the file that has it
	files, changed, rest := map[string]Touched{}, map[string]bool{}, string(out)
	for strings.HasPrefix(rest, ":") {
		head, more, _ := strings.Cut(rest, "\x00")
		path, more, _ := strings.Cut(more, "\x00")
		f := strings.Fields(head)
		if len(f) < 5 {
			return nil, fmt.Errorf("git diff --raw: an entry of %d fields", len(f))
		}
		blobs, names = append(blobs, f[2]), append(names, path)
		if f[4][0] == 'R' || f[4][0] == 'C' {
			path, more, _ = strings.Cut(more, "\x00")
		}
		blobs, names = append(blobs, f[3]), append(names, path)
		if f[4][0] != 'D' {
			files[path], changed[path] = nil, f[2] != f[3]
		}
		rest = more
	}
	// a file of 150 MB would have a diff as large. It is left out, by both
	// its names: a file of its other name is then known to have changed
	sizes, err := r.sizes(ctx, blobs)
	if err != nil {
		return nil, err
	}
	args := append(slices.Clone(diffArgs), "--patch", "-U0", "--inter-hunk-context=0", "--submodule=short",
		"--text", "--no-relative", // a file that .gitattributes keeps out of diffs has lines too
		"--src-prefix=a/", "--dst-prefix=b/", from, to, "--", ":(top)")
	for i, n := range sizes {
		if n > MaxText {
			args = append(args, ":(top,exclude,literal)"+names[i])
		}
	}
	if out, err = r.git(ctx, args...); err != nil {
		return nil, err
	}
	path, lost, kept, line := "", 0, 0, 0 // a hunk's lines still to come, which may look like a header, and the next one's number
	known := map[string]bool{}            // the files git told the changes of
	for l := range strings.SplitSeq(string(out), "\n") {
		switch {
		case strings.HasPrefix(l, "\\"): // "\ No newline at end of file"
		case lost+kept > 0:
			if !strings.HasPrefix(l, "+") {
				lost--
			}
			if strings.HasPrefix(l, "-") {
				continue
			}
			if kept--; strings.HasPrefix(l, "+") {
				if t := files[path]; len(t) > 0 && t[len(t)-1][1] == line-1 {
					t[len(t)-1][1] = line
				} else {
					files[path] = append(t, [2]int{line, line})
				}
			}
			line++
		case strings.HasPrefix(l, "diff --git "):
			path = ""
		case strings.HasPrefix(l, "+++ "):
			path = strings.TrimSuffix(l[4:], "\t") // git ends a name that has a space with a tab
			if strings.HasPrefix(path, `"`) {
				if path, err = strconv.Unquote(path); err != nil {
					return nil, fmt.Errorf("git diff: a name that does not read: %w", err)
				}
			}
			path = strings.TrimPrefix(path, "b/")
		case strings.HasPrefix(l, "@@ "):
			f := strings.Fields(l)
			if len(f) < 3 || !hunkSide(f[1], "-", new(int), &lost) || !hunkSide(f[2], "+", &line, &kept) {
				return nil, errors.New("git diff: a hunk that does not read")
			}
			known[path] = true
		}
	}
	delete(files, "/dev/null") // a deleted file's new name
	for p := range files {
		if changed[p] && !known[p] {
			files[p] = Touched{{1, math.MaxInt}}
		}
	}
	return files, nil
}

// MaxText is how large a file is read as text, line by line: no one wrote
// a larger one by hand.
const MaxText = 5 << 20

// Sizes are how many bytes files have at a commit, by path; one that is
// not there is left out.
func (r Repo) Sizes(ctx context.Context, commit string, paths []string) (map[string]int64, error) {
	if err := rev(commit); err != nil {
		return nil, err
	}
	objects := make([]string, len(paths))
	for i, p := range paths {
		if strings.Contains(p, "\n") { // git asks for a name on a line
			return nil, errors.New("a file's name with a line break is not read")
		}
		objects[i] = commit + ":" + p
	}
	sizes, err := r.sizes(ctx, objects)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for i, n := range sizes {
		if n >= 0 {
			out[paths[i]] = n
		}
	}
	return out, nil
}

// sizes are how many bytes objects have, in their order, -1 for one that
// is no blob here.
func (r Repo) sizes(ctx context.Context, objects []string) ([]int64, error) {
	if len(objects) == 0 {
		return nil, nil
	}
	got, err := r.gitIn(ctx, strings.NewReader(strings.Join(objects, "\n")+"\n"), "cat-file", "--batch-check=%(objecttype) %(objectsize)")
	if err != nil {
		return nil, err
	}
	answers := lines(got)
	if len(answers) != len(objects) {
		return nil, errors.New("git cat-file: an answer that does not read")
	}
	out := make([]int64, len(objects))
	for i, a := range answers {
		out[i] = -1
		if n, ok := strings.CutPrefix(a, "blob "); ok {
			if size, err := strconv.ParseInt(n, 10, 64); err == nil {
				out[i] = size
			}
		}
	}
	return out, nil
}

// hunkSide reads a side of a hunk's header: "+12,3", or "+12" for one line.
func hunkSide(s, sign string, first, n *int) bool {
	s, ok := strings.CutPrefix(s, sign)
	at, many, more := strings.Cut(s, ",")
	*n = 1
	var err, nerr error
	*first, err = strconv.Atoi(at)
	if more {
		*n, nerr = strconv.Atoi(many)
	}
	return ok && err == nil && nerr == nil
}

// Line is one line of a hunk: kept (" "), removed ("-") or added ("+"),
// with its number on each side it is on.
type Line struct {
	Op   string `json:"op"`
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
	Text string `json:"text"`
}

// Hunk is a hunk of a diff: its header (@@ -1,3 +1,4 @@ …) and lines.
type Hunk struct {
	Header string `json:"header"`
	Lines  []Line `json:"lines"`
}

// DiffFile is the diff of one file from one commit to another as hunks,
// cut after limit lines of git's output (0: whole), and whether it was
// cut. paths are the file and, renamed, what it was.
// ponytail: git's whole output is read before the cut, a stream that
// stops at limit when files of a million lines show up.
func (r Repo) DiffFile(ctx context.Context, from, to string, limit int, paths ...string) ([]Hunk, bool, error) {
	if err := rev(from, to); err != nil {
		return nil, false, err
	}
	args := append(diffArgs, from, to, "--")
	for _, p := range paths {
		args = append(args, ":(literal)"+p) // a name, never a pattern
	}
	out, err := r.git(ctx, args...)
	if err != nil {
		return nil, false, err
	}
	all := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	cut := limit > 0 && len(all) > limit
	if cut {
		all = all[:limit]
	}
	return Hunks(all), cut, nil
}

// Hunks reads a file's unified diff: each hunk's lines numbered on their
// side(s). The file header before the first hunk and "\ No newline at
// end of file" are left out.
func Hunks(diff []string) []Hunk {
	hunks := []Hunk{}
	var old, neu int
	for _, l := range diff {
		if h, ok := strings.CutPrefix(l, "@@ -"); ok {
			f := strings.Fields(h) // "a,b +c,d @@ …"
			if len(f) >= 2 {
				old, _ = strconv.Atoi(strings.Split(f[0], ",")[0])
				neu, _ = strconv.Atoi(strings.Split(strings.TrimPrefix(f[1], "+"), ",")[0])
				hunks = append(hunks, Hunk{Header: l, Lines: []Line{}})
				continue
			}
		}
		if len(hunks) == 0 || l == "" || l[0] == '\\' {
			continue
		}
		h := &hunks[len(hunks)-1]
		switch l[0] {
		case '-':
			h.Lines = append(h.Lines, Line{Op: "-", Old: old, Text: l[1:]})
			old++
		case '+':
			h.Lines = append(h.Lines, Line{Op: "+", New: neu, Text: l[1:]})
			neu++
		default:
			h.Lines = append(h.Lines, Line{Op: " ", Old: old, New: neu, Text: l[1:]})
			old, neu = old+1, neu+1
		}
	}
	return hunks
}

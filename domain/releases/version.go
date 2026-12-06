package releases

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Version is a SemVer version. RC 0 means a final release. Pre is the
// label of a pre-release that isn't an rc, "sync" in 1.4.20-sync.8: such a
// tag is listed, never cut, and RC holds its number.
type Version struct {
	Major int    `json:"major"`
	Minor int    `json:"minor"`
	Patch int    `json:"patch"`
	RC    int    `json:"rc"`
	Pre   string `json:"pre,omitempty"`
}

var tagPattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([a-z][a-z0-9]*)\.([1-9]\d*))?$`)

// ParseTag reads "v1.4.20", "v1.4.20-rc.2" or another label with a
// number, "v1.4.20-sync.8". Anything else reports false.
func ParseTag(tag string) (Version, bool) {
	m := tagPattern.FindStringSubmatch(tag)
	if m == nil {
		return Version{}, false
	}
	var v Version
	if m[4] != "rc" {
		v.Pre = m[4]
	}
	nums := []*int{&v.Major, &v.Minor, &v.Patch, &v.RC}
	for i, s := range append(m[1:4], m[5]) {
		if s == "" {
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return Version{}, false
		}
		*nums[i] = n
	}
	return v, true
}

// Tag returns the git tag form, "v1.4.20-rc.2".
func (v Version) Tag() string { return "v" + v.String() }

// String returns the version without the "v", "1.4.20-rc.2".
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.RC > 0 {
		s += fmt.Sprintf("-%s.%d", v.label(), v.RC)
	}
	return s
}

// label is the pre-release's label: Pre, else "rc".
func (v Version) label() string {
	if v.Pre == "" {
		return "rc"
	}
	return v.Pre
}

// Final returns the final release of this version (RC 0).
func (v Version) Final() Version {
	v.RC, v.Pre = 0, ""
	return v
}

// Less reports SemVer precedence: 1.4.20-rc.2 < 1.4.20-sync.1 < 1.4.20 <
// 1.4.21-rc.1. Two labels compare by byte order, then by number.
func (v Version) Less(w Version) bool {
	if v.Major != w.Major {
		return v.Major < w.Major
	}
	if v.Minor != w.Minor {
		return v.Minor < w.Minor
	}
	if v.Patch != w.Patch {
		return v.Patch < w.Patch
	}
	// A final sorts after any candidate of the same numbers.
	if v.RC == 0 || w.RC == 0 {
		return v.RC != 0 && w.RC == 0
	}
	if v.label() != w.label() {
		return v.label() < w.label()
	}
	return v.RC < w.RC
}

// Bump returns the next final version after last. A breaking change bumps
// the major, a "feat" bumps the minor, anything else bumps the patch.
func Bump(last Version, kinds []string, breaking bool) Version {
	next := last.Final()
	switch {
	case breaking:
		return Version{Major: last.Major + 1}
	case slices.Contains(kinds, "feat"):
		return Version{Major: last.Major, Minor: last.Minor + 1}
	default:
		next.Patch++
		return next
	}
}

// NextRC returns the next candidate of final: one more than the highest RC
// already taken for the same Major.Minor.Patch, or 1. A tag with another
// label (Pre) isn't an rc and doesn't count.
func NextRC(final Version, taken []Version) Version {
	base := final.Final()
	next := Version{Major: base.Major, Minor: base.Minor, Patch: base.Patch, RC: 1}
	for _, t := range taken {
		if t.Major == base.Major && t.Minor == base.Minor && t.Patch == base.Patch && t.Pre == "" && t.RC >= next.RC {
			next.RC = t.RC + 1
		}
	}
	return next
}

// DevVersion names a build past lastFinal: the next patch, with the count of
// commits since and the short sha, "1.4.20-dev.7.g8c41d2e".
func DevVersion(lastFinal Version, since int, sha string) string {
	if len(sha) > 7 {
		sha = sha[:7]
	}
	next := lastFinal.Final()
	next.Patch++
	return fmt.Sprintf("%s-dev.%d.g%s", next.String(), since, sha)
}

// Tag is a release tag.
type Tag struct {
	Name    string    `json:"name"`
	Commit  string    `json:"commit"`
	Message string    `json:"message"`
	Version Version   `json:"version"`
	Date    time.Time `json:"date"`
}

// Mark ends the subject of a tag a cut pushes: v1.4.20 (git-board).
const Mark = " (git-board)"

// Cut tells whether git-board cut the tag: its subject ends with Mark. An
// interrupted cut's tag has it too.
func (t Tag) Cut() bool { return strings.HasSuffix(t.Message, Mark) }

// Previous is the newest final older than t among tags, "" when none is.
func Previous(tags []Tag, t Tag) string {
	var prev *Tag
	for i, x := range tags {
		if x.Version.RC == 0 && x.Version.Less(t.Version) && (prev == nil || prev.Version.Less(x.Version)) {
			prev = &tags[i]
		}
	}
	if prev == nil {
		return ""
	}
	return prev.Name
}

// TagsAt returns the tags pointing at commit.
func TagsAt(tags []Tag, commit string) []Tag {
	var at []Tag
	for _, t := range tags {
		if t.Commit == commit {
			at = append(at, t)
		}
	}
	return at
}

// NextTag is what a cut of v pushes: its final, or its next candidate
// past the tags taken.
func NextTag(v Version, final bool, tags []Tag) Version {
	if final {
		return v.Final()
	}
	var taken []Version
	for _, t := range tags {
		taken = append(taken, t.Version)
	}
	return NextRC(v, taken)
}

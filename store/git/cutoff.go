package git

import (
	"os"
	"regexp"
	"strings"
	"time"
)

// A git that is killed while it moves a ref (a power cut, no memory left)
// leaves the ref's lock file, and git then refuses that ref for good: one
// such file stops every sync of the clone.

// heldRef is a lock that git found, on a ref that is the board's own:
// never a branch, a tag or the index, which are the person's.
var heldRef = regexp.MustCompile(`Unable to create '([^']*/refs/(?:board|board-remotes|notes/ci|notes/remotes/[^/']+/ci)/[^']+\.lock)': File exists`)

// cutOffAfter is how old a lock is when the git that made it is gone: a
// living one holds it for milliseconds.
const cutOffAfter = time.Minute

// ClearCutOff removes the board's locks that git's error names and that a
// killed git left. True: the command can be run again.
func ClearCutOff(err error) bool {
	if err == nil {
		return false
	}
	cleared := false
	for _, m := range heldRef.FindAllStringSubmatch(err.Error(), -1) {
		at, e := os.Lstat(m[1])
		if e != nil || strings.Contains(m[1], "..") || !at.Mode().IsRegular() || time.Since(at.ModTime()) < cutOffAfter {
			continue
		}
		cleared = os.Remove(m[1]) == nil || cleared
	}
	return cleared
}

// plainHeld is what git said, less its advice to remove such a lock by hand.
func plainHeld(said string) string {
	if !heldRef.MatchString(said) {
		return said
	}
	said, _, _ = strings.Cut(said, "\n\nAnother git process")
	return said + "\nanother git is at work on the board, or was cut off: try again in a minute"
}

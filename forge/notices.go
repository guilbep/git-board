package forge

import (
	"fmt"
	"time"
)

// Notice is an issue or a pull request in a forge's own list of what is new
// for the login (GitHub's notifications, GitLab's to-dos). Every text in it
// is another person's.
type Notice struct {
	ID      string // the list's own
	Path    string // the repository's, as the forge spells it
	Pull    bool   // a pull request, or a merge request; else an issue
	Number  int
	Title   string
	What    string // why it is in the list: "asks for your review"
	Who     string // who did it, "" where the forge does not say
	Updated time.Time
}

// Notices are what a list has, the newest first.
type Notices struct {
	Items []Notice
	Same  bool          // nothing new since Since was answered: Items is empty
	Since string        // to give back the next time, "" when the forge has none
	Wait  time.Duration // how long the forge asks not to be asked again
	Cut   bool          // there are more than MaxNotices pages of them
}

// MaxNotices is how many pages of such a list are read.
const MaxNotices = 10

// ErrNoList: the login is good, and the forge gives it no such list.
var ErrNoList = fmt.Errorf("the forge does not give its list of notifications to this login: %w", ErrRefused)

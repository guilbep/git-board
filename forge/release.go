package forge

import (
	"context"
	"time"
)

// Release is a forge's release of a tag: GitHub's releases, GitLab's.
type Release struct {
	ID         string   // the forge's; GitLab's is the tag
	Tag        string   // v1.4.20, pushed already
	Name       string   // its title, the tag by default
	Body       string   // its notes, Markdown
	Prerelease bool     // a candidate; GitLab has no such flag, and keeps none
	Assets     []string // the files attached, by name
	URL        string   // its page

	// Read from the forge, never written: who made the release there and
	// when, and its files with their addresses. A release made on the
	// forge's page is known by these (ADR 0024).
	Author string        // the forge account's login; "" when unknown
	Date   time.Time     // when it was published; zero when unknown
	Draft  bool          // not out yet: GitHub's draft; GitLab has none
	Files  []ReleaseFile // Assets, with their addresses
}

// ReleaseFile is a file attached to a forge's release.
type ReleaseFile struct {
	Name string // as Assets has it
	URL  string // where it downloads
	Size int64  // in bytes; 0 when the forge doesn't say
	API  string // where the forge's API serves it, with the token; "" when it doesn't
}

// MaxDownload caps a release file a forge serves: 2 GB, GitHub's limit.
const MaxDownload = 2 << 30

// Downloader is a forge that serves its releases' files: a cut of an
// existing tag reads each file the release had once, to record its sha256
// (ADR 0024). The sync never does.
type Downloader interface {
	Download(ctx context.Context, f ReleaseFile) ([]byte, error)
}

// Releaser is a forge that carries releases: the release mapper
// publishes ours there (domain/releases/releasesync). Both GitHub
// and GitLab are.
type Releaser interface {
	// Releases lists the project's releases, newest first.
	Releases(ctx context.Context) ([]Release, error)
	// CreateRelease makes the release of r.Tag, a tag the forge has.
	CreateRelease(ctx context.Context, r Release) (Release, error)
	// EditRelease sets the name, body and prerelease of the release id.
	EditRelease(ctx context.Context, id string, r Release) error
	// Attach uploads a file to the release id, as name.
	Attach(ctx context.Context, id, name string, data []byte) error
}

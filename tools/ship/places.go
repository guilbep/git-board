package ship

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
)

// Place is where a release's archives go besides the forge, a place the
// forge doesn't own (ADR 0024, section 6).
type Place interface {
	// Name is the place as a published line says it: "s3", "deliver".
	Name() string
	// Deliver makes sure the file, of sha256 sum, is at the place for tag,
	// dir being the clean checkout of the tag. It returns the file's
	// address and the sha256 of the file there: another when a file
	// already there differs, which is never replaced. Note says what a
	// person reads in the step, "" for nothing.
	Deliver(ctx context.Context, dir, tag, file, sum string) (url, there, note string, err error)
}

// deliver puts each archive at each place, a step per place, and says
// where they are as published lines: built when the file there is the
// one built.
func (r *Runner) deliver(ctx context.Context, dir, dist string, t releases.Tag, assets []releases.Asset) ([]releases.Published, error) {
	var out []releases.Published
	for _, p := range r.Places {
		err := r.do("deliver to "+p.Name(), func() (string, error) {
			var notes []string
			for _, a := range assets {
				url, there, note, err := p.Deliver(ctx, dir, t.Name, filepath.Join(dist, a.Name), a.SHA256)
				if err != nil {
					return strings.Join(notes, "; "), fmt.Errorf("%s: %w", a.Name, err)
				}
				if note != "" && !slices.Contains(notes, note) {
					notes = append(notes, note)
				}
				pub := releases.Published{Type: "archive", Name: a.Name, Place: p.Name(), URL: url, Built: there == a.SHA256}
				if there != "" {
					pub.Digest = "sha256:" + there
				}
				out = append(out, pub)
			}
			return strings.TrimSpace(fmt.Sprintf("%d archives %s", len(assets), strings.Join(notes, "; "))), nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// Command is the [release] deliver command as a Place.
type Command struct{ Run string }

func (Command) Name() string { return "deliver" }

// Deliver runs the command in dir with FILE, NAME, TAG and SHA256 set. Its
// last line of output is the file's address; the lines before it are its
// note, kept short. The file there is taken to be the one given.
func (c Command) Deliver(ctx context.Context, dir, tag, file, sum string) (string, string, string, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", c.Run)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FILE="+file, "NAME="+filepath.Base(file), "TAG="+tag, "SHA256="+sum)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", "", "", fmt.Errorf("%s: %w: %s", c.Run, err, tail(errOut.String()+out.String(), 5))
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	url := strings.TrimSpace(lines[len(lines)-1])
	if url == "" {
		return "", "", "", fmt.Errorf("%s printed no address for %s", c.Run, filepath.Base(file))
	}
	return url, sum, tail(errOut.String(), 3), nil
}

// tail is the last n non-empty lines of s, on one line.
func tail(s string, n int) string {
	var ls []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			ls = append(ls, l)
		}
	}
	return strings.Join(ls[max(0, len(ls)-n):], " / ")
}

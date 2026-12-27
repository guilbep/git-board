package home

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guilbep/git-board/app"
)

// Wanted is what getting all the code of an organization is, for a person to
// say yes to.
type Wanted struct {
	Place        string `json:"place"`
	Repositories int    `json:"repositories"` // whose code is not here
	Size         int64  `json:"size"`         // of those, in bytes on the forge
	Unsaid       int    `json:"unsaid"`       // of those, without a size
	Archived     int    `json:"archived"`     // left out
}

// Says is that in sentences.
func (w Wanted) Says() string {
	if w.Repositories == 0 {
		return "The code of each repository of " + w.Place + " is here." + w.apart()
	}
	size := "The forge does not say how much that is."
	if w.Size > 0 {
		size = "That is about " + sizeOf(w.Size) + " to fetch"
		if w.Unsaid > 0 {
			size += fmt.Sprintf(", and %s whose size the forge does not say", count(w.Unsaid, "repository", "repositories"))
		}
		size += "."
	}
	return fmt.Sprintf("This gets the code of %s. %s You can stop it: what is here by then stays, and a second time goes on from there.%s", count(w.Repositories, "repository", "repositories"), size, w.apart())
}

func (w Wanted) apart() string {
	if w.Archived == 0 {
		return ""
	}
	return fmt.Sprintf(" %s left out: get one by itself.", count(w.Archived, "archived one is", "archived ones are"))
}

// sizeOf is a size as a person reads it.
func sizeOf(bytes int64) string {
	for _, u := range []struct {
		of   int64
		name string
	}{{1 << 30, "GB"}, {1 << 20, "MB"}} {
		if bytes >= u.of {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(bytes)/float64(u.of)), ".0") + " " + u.name
		}
	}
	return "1 MB"
}

// ofPlace is the list of an organization of this folder.
func (h *Home) ofPlace(place string) (*listed, error) {
	_, all, err := h.organizations()
	if err != nil {
		return nil, err
	}
	for _, o := range all {
		if strings.EqualFold(o.Place, strings.TrimSuffix(strings.TrimPrefix(place, "https://"), "/")) {
			return h.list(o), nil
		}
	}
	return nil, &app.Error{Class: app.NotFound, Err: fmt.Errorf("%s is no organization of this folder", app.PlainLine(place))}
}

// lacks are the repositories of a list whose code can come here.
func (h *Home) lacks(ctx context.Context, l *listed) (out []*listedRepo, archived int, err error) {
	found, err := h.find(ctx, l)
	if err != nil {
		return nil, 0, err
	}
	here := clonesOf(found.Repos)
	for _, r := range l.Repos {
		if r.Gone || r.Refused != "" || r.Branch == "" || r.Made == "" && len(l.clones(r, here)) > 0 {
			continue
		}
		if r.Archived {
			archived++
			continue
		}
		out = append(out, r)
	}
	return out, archived, nil
}

// Wants says what GetAll of an organization does. It asks nothing of a forge.
func (h *Home) Wants(ctx context.Context, place string) (Wanted, error) {
	l, err := h.ofPlace(place)
	if err != nil {
		return Wanted{}, err
	}
	all, archived, err := h.lacks(ctx, l)
	w := Wanted{Place: l.Place, Repositories: len(all), Archived: archived}
	for _, r := range all {
		if w.Size += r.Size; r.Size == 0 {
			w.Unsaid++
		}
	}
	return w, err
}

// relist is how long a list of a forge's names is good for, while code comes.
const relist = 5 * time.Minute

// GetAll gets the code of each repository of an organization that has none
// here, one at a time. One that fails holds no other up, but the third in a
// row ends it: the disk or the forge is why.
func (h *Home) GetAll(ctx context.Context, place string, tell func(done, total int)) error {
	release, err := h.alone(ctx, "gets the code of "+app.PlainLine(place))
	if err != nil {
		return err
	}
	defer release()
	l, err := h.ofPlace(place)
	if err != nil {
		return err
	}
	in, org, end, err := h.again(ctx, l)
	if err != nil {
		return err
	}
	defer func() { end() }()
	read := time.Now()
	all, _, err := h.lacks(ctx, l)
	if err != nil {
		return err
	}
	failed, row := []string{}, 0
	for i, r := range all {
		tell(i, len(all))
		was := l.path(r)
		if time.Since(read) > relist {
			next, o, stop, err := h.again(ctx, l)
			if err != nil {
				return err
			}
			end()
			in, org, end, read = next, o, stop, time.Now()
		}
		_, err := h.getFrom(in, org, l, r, was)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if row++; err == nil {
			row = 0
			continue
		}
		if failed = append(failed, was+": "+app.PlainLine(app.NoCredentials(err.Error()))); row == 3 {
			break
		}
	}
	tell(len(all), len(all))
	if len(failed) == 0 {
		return nil
	}
	return errors.New(count(len(failed), "repository did", "repositories did") + " not come. " + strings.Join(failed[:min(3, len(failed))], ". "))
}

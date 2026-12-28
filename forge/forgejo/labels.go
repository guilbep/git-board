package forgejo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guilbep/git-board/forge"
)

// The labels go by their ids. The forge leaves out a name that it does not
// know without a word, and it makes a second label of a name that it has.

type label struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

func (l label) key() int64 { return l.ID }

var _ forge.Labeler = (*Forge)(nil)

func (f *Forge) ownLabels(ctx context.Context) ([]label, error) {
	return pages[label](ctx, f, f.p.api+"/labels", nil, 0)
}

// labelIDs are the ids of the labels that an issue can have, by name in lower
// case: the repository's, and its organization's. Read once.
func (f *Forge) labelIDs(ctx context.Context) (map[string]int64, error) {
	f.p.mu.Lock()
	defer f.p.mu.Unlock()
	if f.p.labels != nil {
		return f.p.labels, nil
	}
	owner, _, _ := strings.Cut(f.p.path, "/")
	theirs, err := pages[label](ctx, f, f.p.root+"/orgs/"+url.PathEscape(owner)+"/labels", nil, 0)
	if err != nil && !errors.Is(err, forge.ErrNotFound) && !errors.Is(err, forge.ErrRefused) && !errors.Is(err, errScope) { // a person's repository, or not theirs to read
		return nil, err
	}
	own, err := f.ownLabels(ctx)
	if err != nil {
		return nil, err
	}
	f.p.labels = map[string]int64{}
	for _, l := range slices.Concat(theirs, own) {
		f.p.labels[strings.ToLower(l.Name)] = l.ID
	}
	return f.p.labels, nil
}

// labelID is a label's id, made when it is not there. It is 0 for one that the
// account may not make.
func (f *Forge) labelID(ctx context.Context, name string) (int64, error) {
	ids, err := f.labelIDs(ctx)
	if err != nil {
		return 0, err
	}
	f.p.mu.Lock()
	defer f.p.mu.Unlock()
	key := strings.ToLower(name)
	if id := ids[key]; id != 0 {
		return id, nil
	}
	var l label
	err = f.call(ctx, http.MethodPost, f.p.api+"/labels", nil, map[string]string{"name": name, "color": grey}, &l)
	if errors.Is(err, forge.ErrRefused) {
		return 0, nil
	}
	if err == nil {
		ids[key] = l.ID
	}
	return l.ID, err
}

// ChangeLabels adds the labels in one write, those that the repository lacks
// made first, then removes the others one by one.
func (f *Forge) ChangeLabels(ctx context.Context, r forge.Ref, add, remove []string) error {
	n, err := number(r)
	if err != nil {
		return err
	}
	at := f.p.api + "/issues/" + n + "/labels"
	var refused []string
	var ids []int64
	for _, name := range add {
		id, err := f.labelID(ctx, name)
		if err != nil {
			return err
		}
		if id == 0 {
			refused = append(refused, name)
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) > 0 {
		var got []label
		if err := f.call(ctx, http.MethodPost, at, nil, map[string]any{"labels": ids}, &got); err != nil {
			return err
		}
		for _, name := range add {
			if !slices.Contains(refused, name) && !slices.ContainsFunc(got, func(l label) bool { return strings.EqualFold(l.Name, name) }) {
				refused = append(refused, name)
			}
		}
	}
	if len(remove) > 0 {
		known, err := f.labelIDs(ctx)
		if err != nil {
			return err
		}
		for _, name := range remove {
			f.p.mu.Lock()
			id := known[strings.ToLower(name)]
			f.p.mu.Unlock()
			if id == 0 {
				continue // no such label: the issue does not have it
			}
			err := f.call(ctx, http.MethodDelete, at+"/"+strconv.FormatInt(id, 10), nil, nil, nil)
			switch {
			case errors.Is(err, forge.ErrNotFound):
			case errors.Is(err, forge.ErrRefused):
				refused = append(refused, name)
			case err != nil:
				return err
			}
		}
	}
	if len(refused) > 0 {
		return &forge.Refused{Values: refused, Why: "forgejo: #" + n + " left them out"}
	}
	return nil
}

// Labels lists the repository's own labels.
func (f *Forge) Labels(ctx context.Context) ([]forge.Label, error) {
	ls, err := f.ownLabels(ctx)
	out := make([]forge.Label, len(ls))
	for i, l := range ls {
		out[i] = forge.Label{Name: l.Name, Color: strings.TrimPrefix(l.Color, "#"), Description: l.Description}
	}
	return out, err
}

// SetLabel creates the label, or with update edits the one of its name.
func (f *Forge) SetLabel(ctx context.Context, l forge.Label, update bool) error {
	have, err := f.ownLabels(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(have, func(h label) bool { return strings.EqualFold(h.Name, l.Name) })
	in := map[string]string{"description": l.Description}
	if l.Color != "" {
		in["color"] = "#" + l.Color
	}
	switch {
	case update && i < 0:
		return fmt.Errorf("forgejo: label %s: %w", l.Name, forge.ErrNotFound)
	case update:
		return f.call(ctx, http.MethodPatch, f.p.api+"/labels/"+strconv.FormatInt(have[i].ID, 10), nil, in, nil)
	case i >= 0:
		return fmt.Errorf("forgejo: the label %s is there already: %w", l.Name, forge.ErrRefused)
	}
	in["name"] = l.Name
	if l.Color == "" {
		in["color"] = grey
	}
	return f.call(ctx, http.MethodPost, f.p.api+"/labels", nil, in, nil)
}

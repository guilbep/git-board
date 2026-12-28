package mdfiles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/kernel"

	"github.com/guilbep/git-board/inside"
)

// git board export --md and import --md (v1's ExportMarkdown and
// ImportMarkdown): the Markdown folder's files, in a folder of one's
// choosing, written or read once.

// Export writes each issue as dir/NNN-slug.md, in the folder's format, and
// answers the files it wrote: none when nothing changed. flat tells a
// label is a flat kind; nil for none. A file of an exported issue under
// another name, after a title change, is removed, and a deleted issue's;
// any other file is left.
func Export(ctx context.Context, svc *issues.Service, dir string, flat func(label string) bool) ([]string, error) {
	return ExportWith(ctx, svc, dir, flat, nil)
}

// ExportWith is Export with edit, when not nil, changing each file's bytes
// before they are compared and written: export --md's attachments.
func ExportWith(ctx context.Context, svc *issues.Service, dir string, flat func(label string) bool, edit func([]byte) []byte) ([]string, error) {
	ctx = svc.Board.Snapshot(ctx)
	heads, _, err := svc.Heads(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]kernel.ID, len(heads))
	nameOf := map[string]string{}
	all, err := names(heads)
	if err != nil {
		return nil, err
	}
	for i, h := range heads {
		ids[i], nameOf[h.ID] = kernel.ID(h.ID), all[i]
	}
	ths, err := svc.Threads(ctx, ids)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	old, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	for _, p := range old {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if id := idIn(data); id != "" && nameOf[id] == filepath.Base(p) {
			continue // in its place
		}
		f, err := parse(data)
		if err != nil {
			continue // not ours
		}
		name, ok := nameOf[f.front.ID]
		deleted := false
		if !ok && isID(f.front.ID) {
			e, err := issues.Kind.Get(ctx, svc.Board, kernel.ID(f.front.ID))
			deleted = err == nil && e.State.Deleted
		}
		if ok && name != filepath.Base(p) || deleted {
			if err := os.Remove(p); err != nil {
				return nil, err
			}
		}
	}
	files, err := renderAll(ths, flat)
	if err != nil {
		return nil, err
	}
	var written []string
	for i, data := range files {
		name := all[i]
		if edit != nil {
			data = edit(data)
		}
		p := filepath.Join(dir, name)
		if cur, err := os.ReadFile(p); err == nil && bytes.Equal(cur, data) {
			continue
		}
		if err := inside.Write(dir, name, data); err != nil {
			return nil, err
		}
		written = append(written, name)
	}
	return written, nil
}

// renderAll is RenderFlat of each thread, on every core.
func renderAll(ths []issues.Thread, flat func(label string) bool) ([][]byte, error) {
	out, errs := make([][]byte, len(ths)), make([]error, len(ths))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(ths)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(ths); i = int(next.Add(1)) - 1 {
				out[i], errs[i] = RenderFlat(ths[i], flat)
			}
		})
	}
	wg.Wait()
	return out, errors.Join(errs...)
}

var idLine = regexp.MustCompile(`(?m)^id: "?([0-9a-f]{40})"?$`)

// idIn is the first id a file seems to give, without reading its YAML: to
// look its issue up, no more.
func idIn(data []byte) string {
	if m := idLine.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}

// asExported are the ids whose file is, to the byte, what an export would
// write now: such a file has nothing to import. All are read at once.
func asExported(ctx context.Context, svc *issues.Service, files map[string][]byte, flat func(label string) bool) (map[string]bool, error) {
	ctx = svc.Board.Snapshot(ctx)
	heads, _, err := svc.Heads(ctx)
	if err != nil {
		return nil, err
	}
	var ids []kernel.ID
	for _, h := range heads {
		if files[h.ID] != nil {
			ids = append(ids, kernel.ID(h.ID))
		}
	}
	ths, err := svc.Threads(ctx, ids)
	if err != nil {
		return nil, err
	}
	now, err := renderAll(ths, flat)
	if err != nil {
		return nil, err
	}
	same := map[string]bool{}
	for i, th := range ths {
		if bytes.Equal(now[i], files[th.ID]) {
			same[th.ID] = true
		}
	}
	return same, nil
}

// Report is what an import did, by file name.
type Report struct {
	Created, Updated, Conflicts, Skipped []string
	Unchanged                            int
}

// Import reads every dir/*.md, in the order of their names, into the
// board svc writes, as who writes: a file of an issue here gives it what
// differs, and any other a new issue, its new id written back into the
// file. A Markdown file that isn't an issue's is skipped. On a Markdown
// folder board, use the Folder's Import.
func Import(ctx context.Context, svc *issues.Service, dir string) (Report, error) {
	return ImportWith(ctx, svc, dir, nil, nil)
}

// ImportWith is Import with edit, when not nil, changing each file's bytes
// before they are read: export --md's attachments back to their address. flat
// is the export's.
func ImportWith(ctx context.Context, svc *issues.Service, dir string, flat func(label string) bool, edit func([]byte) []byte) (Report, error) {
	rep := Report{Created: []string{}, Updated: []string{}, Conflicts: []string{}, Skipped: []string{}}
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return rep, err
	}
	slices.Sort(paths)
	datas, byID := make([][]byte, len(paths)), map[string][]byte{}
	for i, p := range paths {
		if datas[i], err = os.ReadFile(p); err != nil {
			return rep, err
		}
		if edit != nil {
			datas[i] = edit(datas[i])
		}
		if id := idIn(datas[i]); id != "" {
			byID[id] = datas[i]
		}
	}
	same, err := asExported(ctx, svc, byID, flat)
	if err != nil {
		return rep, err
	}
	im := &importer{f: &Folder{Issues: svc}}
	for i, p := range paths {
		name, data := filepath.Base(p), datas[i]
		if id := idIn(data); same[id] && bytes.Equal(data, byID[id]) { // two files may name one issue
			rep.Unchanged++
			continue
		}
		f, err := parse(data)
		if err != nil {
			rep.Skipped = append(rep.Skipped, name+": "+err.Error())
			continue
		}
		var before kernel.Version
		here := false
		if isID(f.front.ID) {
			e, err := issues.Kind.Get(ctx, svc.Board, kernel.ID(f.front.ID))
			switch {
			case err == nil && e.State.Deleted:
				rep.Skipped = append(rep.Skipped, name+": its issue was deleted")
				continue
			case err == nil:
				before, here = e.Version, true
			case !errors.Is(err, kernel.ErrNotFound):
				return rep, err
			}
		}
		im.conflicts = nil
		id, rewrite, err := im.read(ctx, name, f)
		if err != nil {
			return rep, fmt.Errorf("%s: %w", name, err)
		}
		rep.Conflicts = append(rep.Conflicts, im.conflicts...)
		if !here {
			if err := inside.Write(filepath.Dir(p), filepath.Base(p), rewrite); err != nil {
				return rep, err
			}
			rep.Created = append(rep.Created, name)
			continue
		}
		e, err := issues.Kind.Get(ctx, svc.Board, id)
		switch {
		case err != nil:
			return rep, err
		case e.Version != before:
			rep.Updated = append(rep.Updated, name)
		case len(im.conflicts) == 0:
			rep.Unchanged++
		}
	}
	return rep, nil
}

// Import is Import on the folder's own files, under its lock, then
// rendered: the folder's next write reads them in anyway.
func (f *Folder) Import(ctx context.Context) (Report, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	unlock, err := f.lock(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("markdown: %w", err)
	}
	defer unlock()
	ctx = context.WithValue(ctx, within{f}, true)
	k := f.load()
	defer f.save(k)
	rep, err := Import(ctx, f.Issues, f.dir)
	if err != nil {
		return rep, err
	}
	if _, err := Export(ctx, f.Issues, f.dir, nil); err != nil {
		return rep, err
	}
	return rep, f.render(ctx, k)
}

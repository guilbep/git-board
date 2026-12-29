package git

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guilbep/git-board/store"
)

// packedRefs is packed-refs as it was read, by kind, kept while the file is
// the same: on a board of 10,000 issues it is 2 MB, and each request asks for
// the heads. The file is another one after each git pack-refs, and is known by
// its date, size and inode, as git knows it. A date that is new may be that of
// two (samePack), so such a file is read again each time.
type packedRefs struct {
	mu   sync.Mutex
	file fs.FileInfo // as last read; nil for one that may change unseen
	kept bool        // what is below is the file's: from its second read, as many a board is read once
	text string
	by   map[string][]store.Head // by kind, each by id
	has  map[string]bool         // whether it has a ref, by the ref's name
}

// read brings p to the file, and answers its text; none without a file. p.mu
// is held.
func (p *packedRefs) read(path string) (string, error) {
	if now, err := os.Stat(path); err == nil && p.kept && sameFile(p.file, now) {
		return p.text, nil
	}
	f, err := os.Open(path)
	if err != nil {
		p.drop()
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return "", err
	}
	defer f.Close()
	start := time.Now()
	now, err := f.Stat() // the file that is read, whatever took its name since
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(int(now.Size()) + 1)
	if _, err := io.Copy(&b, f); err != nil {
		return "", err
	}
	again := p.file != nil && sameFile(p.file, now)
	if p.drop(); start.Sub(now.ModTime()) > samePack {
		p.file = now
	}
	if again && p.file != nil {
		p.kept, p.text, p.by, p.has = true, b.String(), map[string][]store.Head{}, map[string]bool{}
	}
	return b.String(), nil
}

func (p *packedRefs) drop() { p.file, p.kept, p.text, p.by, p.has = nil, false, "", nil, nil }

func (p *packedRefs) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drop()
}

// heads are the kinds' heads in the file, each kind's by id. They are not the
// caller's to change.
func (p *packedRefs) heads(path string, kinds []string) ([][]store.Head, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	text, err := p.read(path)
	if err != nil {
		return nil, err
	}
	out := make([][]store.Head, len(kinds))
	for i, kind := range kinds {
		hs, ok := p.by[kind]
		if !ok {
			hs = packedOf(text, kind) // each id and version is a piece of the text
			if p.kept {
				p.by[kind] = hs
			}
		}
		out[i] = hs
	}
	return out, nil
}

// ref says whether the file has a ref.
func (p *packedRefs) ref(path, name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	text, err := p.read(path)
	if err != nil {
		return false
	}
	is, ok := p.has[name]
	if !ok {
		is = strings.Contains(text, " "+name+"\n")
		if p.kept {
			p.has[name] = is
		}
	}
	return is
}

func sameFile(a, b fs.FileInfo) bool {
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && os.SameFile(a, b)
}

// packedOf are the heads of one kind in the text of packed-refs, by id.
func packedOf(packed, kind string) []store.Head {
	sorted := strings.HasPrefix(packed, "# pack-refs with:") && strings.Contains(packed[:strings.IndexByte(packed+"\n", '\n')], " sorted")
	prefix := "refs/board/" + kind + "/"
	from := 0
	if sorted {
		from = seek(packed, prefix)
	}
	out := []store.Head{}
	for line := range lines(packed[from:]) {
		// "<hash> refs/board/<kind>/<id>"; a header or a peeled line doesn't parse
		if len(line) < 41 || line[40] != ' ' {
			continue
		}
		name := line[41:]
		if !strings.HasPrefix(name, prefix) {
			if sorted && name > prefix {
				break // past the kind's refs
			}
			continue
		}
		if id, v := name[len(prefix):], line[:40]; store.IsID(id) && isHash(v) {
			out = append(out, store.Head{Kind: kind, ID: id, Version: v})
		}
	}
	if !sorted {
		slices.SortFunc(out, func(a, b store.Head) int { return strings.Compare(a.ID, b.ID) })
	}
	return slices.Clip(out)
}

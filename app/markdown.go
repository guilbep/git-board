package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/guilbep/git-board/domain/issues/mdfiles"
	"github.com/guilbep/git-board/tools/uploads"
)

// git board export --md and import --md: the Markdown folder's files
// (mdfiles), in a folder of one's choosing.

// ImportReport is what an import did, by file name.
type ImportReport = mdfiles.Report

// flatKind says a label is a kind of its own, with no name before it.
func (b *Board) flatKind(l string) bool {
	s := b.Issues.Schema
	_, ok := s.Kinds[l]
	return ok && s.FlatKinds()
}

// ExportMarkdown writes every issue as dir/NNN-slug.md, flat kinds as the
// kind field, and answers the files it wrote.
func (b *Board) ExportMarkdown(ctx context.Context, dir string) ([]string, error) {
	return mdfiles.Export(ctx, b.Issues, dir, b.flatKind)
}

// ExportMarkdownFiles is ExportMarkdown for git board export --md: each
// file of the board's uploads that an issue links is downloaded to
// dir/attachments/<its key>, and the link points there. A file that is
// not downloaded goes to warn, and its link stays. The web app's zip
// keeps ExportMarkdown: it holds the issue files only.
func (b *Board) ExportMarkdownFiles(ctx context.Context, dir string, warn func(string)) ([]string, error) {
	public, prefix, ok := b.uploadsAt()
	if !ok {
		return mdfiles.Export(ctx, b.Issues, dir, b.flatKind)
	}
	own := regexp.MustCompile(`\]\((` + regexp.QuoteMeta(public+"/"+prefix+"/") + `[A-Za-z0-9._/-]+)\)`)
	client := &http.Client{Timeout: 2 * time.Minute}
	var got []string
	edit := func(data []byte) []byte {
		return own.ReplaceAllFunc(data, func(m []byte) []byte {
			url := string(own.FindSubmatch(m)[1])
			key := strings.TrimPrefix(url, public+"/")
			if path.Clean(key) != key || !filepath.IsLocal(key) {
				return m
			}
			rel := "attachments/" + key
			isNew, err := download(ctx, client, url, filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				warn(fmt.Sprintf("warning: %s not copied, its link stays: %v", url, err))
				return m
			}
			if isNew {
				got = append(got, rel)
			}
			return []byte("](" + rel + ")")
		})
	}
	written, err := mdfiles.ExportWith(ctx, b.Issues, dir, b.flatKind, edit)
	return append(written, got...), err
}

// download writes url's file to to, unless to is there: an upload's key
// is never used again, so the file there is the one. isNew says it wrote.
func download(ctx context.Context, client *http.Client, url, to string) (isNew bool, err error) {
	if _, err := os.Stat(to); err == nil {
		return false, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	res, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, errors.New(res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, uploads.MaxBytes+1))
	if err != nil {
		return false, err
	}
	if len(data) > uploads.MaxBytes {
		return false, fmt.Errorf("larger than %d MiB", uploads.MaxBytes>>20)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return false, err
	}
	return true, os.WriteFile(to, data, 0o644)
}

// uploadsAt is where the board's uploads are served: no S3 keys are
// needed to read them. ok is false when the prefix leaves its folder.
func (b *Board) uploadsAt() (public, prefix string, ok bool) {
	st, _ := b.uploadStore()
	return st.PublicURL, st.Prefix, !slices.Contains(strings.Split(st.Prefix, "/"), "..")
}

// attachmentsBack puts an exported attachment's link back to its address
// on the CDN, so an import of an export changes no text.
func (b *Board) attachmentsBack() func([]byte) []byte {
	public, _, ok := b.uploadsAt()
	if !ok {
		return nil
	}
	local := regexp.MustCompile(`\]\(attachments/([A-Za-z0-9._/-]+)\)`)
	return func(data []byte) []byte {
		return local.ReplaceAll(data, []byte("]("+public+"/$1)"))
	}
}

// ImportMarkdown reads every dir/*.md into the board; on a Markdown
// folder board, dir "" or the folder's own is read under its lock.
// ok is false when there is no folder to read.
func (b *Board) ImportMarkdown(ctx context.Context, dir string) (rep ImportReport, ok bool, err error) {
	switch {
	case b.Files != nil && (dir == "" || sameDir(dir, b.Files.Dir())):
		rep, err = b.Files.Import(ctx)
	case dir == "":
		return rep, false, nil
	default:
		rep, err = mdfiles.ImportWith(ctx, b.Issues, dir, b.flatKind, b.attachmentsBack())
	}
	return rep, true, err
}

// sameDir says a and b are one folder, links resolved.
func sameDir(a, b string) bool {
	abs := func(p string) string {
		p, _ = filepath.Abs(p)
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	return abs(a) == abs(b)
}

package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/issues/issuesync"
	"github.com/guilbep/git-board/kernel"
)

// export --md copies each file of the board's uploads that an issue links
// into dir/attachments, and the link points there; a missing one is one
// warning and its link stays. An import of that folder changes no text.
// Not parallel: it sets UploadStore.
func TestExportCopiesAttachments(t *testing.T) {
	shot := []byte("\x89PNG\r\n\x1a\nnot really")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/git-board/x/2026-12/ab12/shot.png" {
			http.NotFound(w, r)
			return
		}
		w.Write(shot)
	}))
	defer srv.Close()
	old := UploadStore
	UploadStore = &UploadBucket{PublicURL: srv.URL, Prefix: "git-board/x"}
	t.Cleanup(func() { UploadStore = old })

	dir := filepath.Join(t.TempDir(), "repo")
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	b, err := Open(t.Context(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	me, err := issuesync.CreatePerson(t.Context(), b.Kernel, issuesync.NewPerson("", "me", ""))
	if err != nil {
		t.Fatal(err)
	}
	b.Issues.Me = kernel.ID(me.ID)
	link := srv.URL + "/git-board/x/2026-12/ab12/shot.png"
	gone := srv.URL + "/git-board/x/2026-12/cd34/gone.pdf"
	elsewhere := "https://example.org/a.png"
	body := "See ![shot.png](" + link + ") and [gone.pdf](" + gone + ") and ![a](" + elsewhere + ")"
	is, err := b.Issues.New(t.Context(), issues.NewReq{Title: "with a file", Body: body})
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "out")
	var warnings []string
	warn := func(s string) { warnings = append(warnings, s) }
	written, err := b.ExportMarkdownFiles(t.Context(), out, warn)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 2 || written[1] != "attachments/git-board/x/2026-12/ab12/shot.png" {
		t.Fatalf("written %q", written)
	}
	md := filepath.Join(out, written[0])
	text, err := os.ReadFile(md)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`!\[shot\.png\]\(([^)]+)\)`).FindSubmatch(text)
	if m == nil || filepath.IsAbs(string(m[1])) {
		t.Fatalf("no relative link to the file in:\n%s", text)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(md), filepath.FromSlash(string(m[1]))))
	if err != nil || !bytes.Equal(got, shot) {
		t.Fatalf("the link %s reads %q, %v; want the file's bytes", m[1], got, err)
	}
	if !bytes.Contains(text, []byte("[gone.pdf]("+gone+")")) || !bytes.Contains(text, []byte("![a]("+elsewhere+")")) {
		t.Errorf("a missing file's link or another host's changed:\n%s", text)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], gone) {
		t.Errorf("warnings %q; want one, of %s", warnings, gone)
	}

	again, err := b.ExportMarkdownFiles(t.Context(), out, warn)
	if err != nil || len(again) != 0 {
		t.Errorf("a second export wrote %q, %v; want nothing", again, err)
	}

	rep, _, err := b.ImportMarkdown(t.Context(), out)
	if err != nil || rep.Unchanged != 1 || len(rep.Updated) != 0 || len(rep.Conflicts) != 0 {
		t.Fatalf("import of the export: %+v, %v; want 1 unchanged", rep, err)
	}
	ths, err := b.Issues.Threads(t.Context(), []kernel.ID{kernel.ID(is.ID)})
	if err != nil {
		t.Fatal(err)
	}
	if d := ths[0].Events[0].Body; d != body {
		t.Errorf("description after import %q; want %q", d, body)
	}
}

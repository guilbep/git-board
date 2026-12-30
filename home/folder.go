package home

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guilbep/git-board/app"
)

// The folder of home (ADR 0026): the one that a person names, else the one
// they kept in home.toml, else the one that home is started in.

// KeptFolder is the folder that the person kept, "" for none.
func KeptFolder() (string, error) {
	s, err := readSettings()
	return s.Folder, err
}

// Folder is a folder looked at, for the person to choose it.
type Folder struct {
	Folder string `json:"folder"` // its whole path
	Own    string `json:"own"`    // the person's own folder, ~
	New    bool   `json:"new"`    // it is not there: choosing it makes it
	// Inside is the repository that the folder is, or is in: what is added
	// then goes among that repository's files. "" for none.
	Inside string `json:"inside,omitempty"`
	// Others are folders around it that a person may mean, the nearest
	// first, none of them in a repository.
	Others []string `json:"others"`
}

// FolderAt looks at the folder that a person wrote. ~ is their own.
func FolderAt(text string) (Folder, error) {
	bad := func(format string, a ...any) (Folder, error) {
		return Folder{}, &app.Error{Class: app.Usage, Err: fmt.Errorf(format, a...)}
	}
	text = strings.TrimSpace(text)
	own, _ := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(text, "~"); ok && own != "" && (rest == "" || rest[0] == '/' || rest[0] == filepath.Separator) {
		text = own + rest
	}
	if !filepath.IsAbs(text) {
		return bad("%s: write the folder's whole path, as ~/git", app.PlainLine(text))
	}
	out := Folder{Folder: filepath.Clean(text), Own: own, Others: []string{}}
	switch st, err := os.Stat(out.Folder); {
	case errors.Is(err, fs.ErrNotExist):
		if st, err := os.Stat(filepath.Dir(out.Folder)); err != nil || !st.IsDir() {
			return bad("%s is not there: make it first", filepath.Dir(out.Folder))
		}
		out.New = true
	case err != nil:
		return Folder{}, err
	case !st.IsDir():
		return bad("%s is not a folder", out.Folder)
	default:
		real, err := filepath.EvalSymlinks(out.Folder)
		if err != nil {
			return Folder{}, err
		}
		out.Folder = real
	}
	out.Inside = insideOf(out.Folder)
	if out.Inside == "" {
		return out, nil
	}
	for dir := filepath.Dir(out.Inside); len(out.Others) < 3 && dir != own && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if insideOf(dir) == "" {
			out.Others = append(out.Others, dir)
		}
	}
	return out, nil
}

// insideOf is the repository that dir is, or is in; "" for none. A person's
// own folder under git, for their settings, is no such repository.
func insideOf(dir string) string {
	own, _ := os.UserHomeDir()
	for ; dir != own; dir = filepath.Dir(dir) {
		if git, err := gitDirOf(dir); git != "" && err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return ""
}

// KeepFolder makes the folder when it is new, and keeps it: a command that
// names none takes it.
func KeepFolder(ctx context.Context, f Folder) error {
	if f.New {
		if err := os.Mkdir(f.Folder, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	return changeSettings(ctx, func(s *homeSettings) { s.Folder = f.Folder })
}

// In is a home like this one, for another folder.
func (h *Home) In(folder string) (*Home, error) {
	o := h.o
	o.Folder = folder
	out, err := New(o)
	if err == nil {
		out.Before = slices.Clone(h.Before)
	}
	return out, err
}

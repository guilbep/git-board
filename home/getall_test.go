package home

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/forge"
)

// All the code of an organization: what it is said first, what has code or
// is archived stays as it is, and one that fails holds no other up.
func TestGetAll(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"github", "gitlab"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			ctx, root := t.Context(), t.TempDir()
			f := newLab(t, kind)
			for _, name := range []string{"atlas", "broken", "old", "paper"} {
				f.add("lab/"+name, nil)
			}
			f.list(forge.Repository{ID: "9", Path: "lab/empty"})
			f.change(func(all []forge.Repository) {
				for i := range all {
					all[i].Archived = all[i].Path == "lab/old"
				}
			})
			h := homeAt(t, root)
			f.addTo(h)
			place := f.host + "/lab"
			asked := len(f.asked)
			w, err := h.Wants(ctx, "https://"+place+"/")
			if err != nil || w.Repositories != 3 || w.Size != 6<<20 || w.Archived != 1 || !strings.Contains(w.Says(), "3 repositories. That is about 6 MB") {
				t.Errorf("before: %+v, %v", w, err)
			}
			if len(f.asked) != asked {
				t.Errorf("a look asked the forge: %v", f.asked[asked:])
			}
			f.answer(func(w http.ResponseWriter, r *http.Request) bool {
				if strings.Contains(r.URL.Path, "/broken.git/") {
					w.WriteHeader(http.StatusInternalServerError)
					return true
				}
				return false
			})
			if err := h.GetAll(ctx, place, func(int, int) {}); err == nil || !strings.HasPrefix(err.Error(), "1 repository did not come. "+place+"/broken: ") {
				t.Errorf("with one that fails: %v", err)
			}
			for name, want := range map[string]bool{"atlas": true, "paper": true, "broken": false, "old": false} {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(place), name, ".git-board.toml")); (err == nil) != want {
					t.Errorf("%s: %v", name, err)
				}
			}
			f.answer(nil)
			if err := h.GetAll(ctx, place, func(int, int) {}); err != nil {
				t.Errorf("again: %v", err)
			}
			if w, err := h.Wants(ctx, place); err != nil || w.Repositories != 0 || !strings.Contains(w.Says(), "is here") {
				t.Errorf("after: %+v, %v", w, err)
			}
			if _, err := h.Wants(ctx, place+"/atlas"); app.Classify(err) != app.NotFound {
				t.Errorf("a repository is no organization: %v", err)
			}
		})
	}
}

func TestSizeOf(t *testing.T) {
	t.Parallel()
	for bytes, want := range map[int64]string{1: "1 MB", 5 << 20: "5 MB", 3 << 29: "1.5 GB", 1200 << 30: "1200 GB"} {
		if got := sizeOf(bytes); got != want {
			t.Errorf("%d: %q", bytes, got)
		}
	}
}

package releases

import (
	"slices"
	"testing"
)

// Missing lists what a project declares and a record lacks: each image at
// each deploy registry, the chart, the archives. A project that declares
// none lacks nothing.
func TestMissing(t *testing.T) {
	t.Parallel()
	cfg := Config{Images: []Image{{Name: "frontend"}}, Deploy: []Target{{Registry: "ghcr.io/x"}, {Registry: "ghcr.io/x"}, {Registry: "quay.io/x"}},
		Chart: &Chart{}, Binaries: []string{"./cmd/app"}}
	all := []string{"image frontend at ghcr.io/x", "image frontend at quay.io/x", "the chart", "the archives"}
	if got := cfg.Missing(nil); !slices.Equal(got, all) {
		t.Errorf("no record: %v", got)
	}
	rec := &Record{Published: []Published{{Type: "image", Name: "frontend", Place: "ghcr.io/x"}, {Type: "archive", Name: "a.tar.gz", Place: "forge"}}}
	if got := cfg.Missing(rec); !slices.Equal(got, []string{"image frontend at quay.io/x", "the chart"}) {
		t.Errorf("missing %v", got)
	}
	if got := (Config{}).Missing(nil); got != nil {
		t.Errorf("level 1 misses %v", got)
	}
}

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guilbep/git-board/hermetic"
)

func TestMain(m *testing.M) { hermetic.Run(m) }

// A benchmark's runs are named board/package/name, their median is
// what a budget holds.
func TestReadBenchMedian(t *testing.T) {
	t.Parallel()
	f := filepath.Join(t.TempDir(), "bench.txt")
	out := "pkg: github.com/guilbep/git-board/surface/cli\n" +
		"BenchmarkLs-2   5   90000000 ns/op\n" +
		"BenchmarkLs-2   5  110000000 ns/op\n" +
		"BenchmarkLs-2   5  100000000 ns/op\n" +
		"BenchmarkSet-2   5  60000000 ns/op  20000000 git-ns/op\n" +
		"pkg: github.com/guilbep/git-board/surface/http\n" +
		"BenchmarkListAll-2  5  1000 ns/op  67.36 MB/s\n"
	if err := os.WriteFile(f, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	runs, beside := map[string][]time.Duration{}, map[string][]time.Duration{}
	if err := readBench(f, "20k", runs, beside); err != nil {
		t.Fatal(err)
	}
	if m := median(runs["20k/cli/Ls"]); m != 100*time.Millisecond {
		t.Fatalf("20k/cli/Ls median = %v, runs %v", m, runs)
	}
	if mean, sd := spread(runs["20k/cli/Ls"]); mean != 100*time.Millisecond || sd != 10*time.Millisecond {
		t.Fatalf("mean ± sd = %v ± %v", mean, sd)
	}
	if _, sd := spread(runs["20k/http/ListAll"]); sd != 0 {
		t.Fatalf("one run: sd = %v", sd)
	}
	// a slow disk gives a write more time, a fast one never less
	for _, c := range []struct {
		name  string
		usual time.Duration
		want  float64
	}{{"20k/cli/Set", 10 * time.Millisecond, 2}, {"20k/cli/Set", 40 * time.Millisecond, 1}, {"20k/cli/Set", time.Millisecond, 3}, {"20k/cli/Ls", time.Millisecond, 1}} {
		if got := slowness(beside[c.name], c.usual); got != c.want {
			t.Errorf("slowness of %s, usual %v = %v, want %v", c.name, c.usual, got, c.want)
		}
	}
	if len(runs["20k/http/ListAll"]) != 1 {
		t.Fatalf("runs = %v", runs)
	}
	bs, order, err := readBudgets(filepath.Join("..", "..", "testdata", "perf", "budgets.txt"))
	if err != nil || len(order) == 0 || bs["20k/http/WorkTeamPage"].max != 300*time.Millisecond {
		t.Fatalf("budgets.txt: %v %v %v", bs["20k/http/WorkTeamPage"], len(order), err)
	}
}

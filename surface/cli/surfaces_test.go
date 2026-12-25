package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/guilbep/git-board/surface/tui"
)

// missingFeatures is how many cells of docs/spec/surfaces.md say
// "missing". It only goes down: a feature comes on the page, on the
// command line, and so in the terminal UI.
const missingFeatures = 8

// The page, the command line and the terminal UI do the same things:
// docs/spec/surfaces.md says where each feature is, and what it says is
// what the code has.
func TestSurfaces(t *testing.T) {
	t.Parallel()
	// from this file: a command's -C moves the process elsewhere
	_, self, _, _ := runtime.Caller(0)
	here := filepath.Dir(self)
	doc, err := os.ReadFile(filepath.Join(here, "../../docs/spec/surfaces.md"))
	if err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile("`([^`]+)`")
	named := []map[string]bool{{}, {}, {}} // routes, commands, keys
	missing := 0
	for _, line := range strings.Split(string(doc), "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Feature |") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) != 4 {
			t.Errorf("a row of %d cells, not 4: %s", len(cells), line)
			continue
		}
		for i, cell := range cells[1:] {
			cell = strings.TrimSpace(cell)
			switch {
			case cell == "missing" && i < 2:
				missing++
			case strings.HasPrefix(cell, "none: ") && len(cell) > len("none: ") && i < 2:
			case cell == "" && i == 2: // a command away, with ":"
			case code.MatchString(cell):
				for _, m := range code.FindAllStringSubmatch(cell, -1) {
					named[i][m[1]] = true
				}
			default:
				t.Errorf("%s: a cell names what it has in backquotes, or says missing, or none: and why, not %q", strings.TrimSpace(cells[0]), cell)
			}
		}
	}
	if missing != missingFeatures {
		t.Errorf("surfaces.md says missing %d times, missingFeatures is %d: a new feature comes on every surface; one no longer missing lowers the count", missing, missingFeatures)
	}

	routes := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(here, "../http/*.go"))
	pattern := regexp.MustCompile(`(?:Route\(\w+, |HandleFunc\()"((?:GET|POST|PUT|PATCH|DELETE) /api/[^"]+)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range pattern.FindAllStringSubmatch(string(src), -1) {
			routes[m[1]] = true
		}
	}
	if len(routes) < 50 {
		t.Fatalf("%d routes found in surface/http: how they are declared changed", len(routes))
	}
	commands := map[string]bool{"completion": true} // cobra adds it as the program runs
	var walk func(c *cobra.Command, path string)
	walk = func(c *cobra.Command, path string) {
		for _, sub := range c.Commands() {
			p := strings.TrimSpace(path + " " + sub.Name())
			if sub.Runnable() {
				commands[p] = true
			}
			walk(sub, p)
		}
	}
	walk(newRoot(), "")
	keys := map[string]bool{}
	for k := range tui.Keys {
		keys[k] = true
	}
	delete(keys, ":") // every command's, not a row's
	for i, x := range []struct {
		what string
		has  map[string]bool
	}{{"route", routes}, {"command", commands}, {"key", keys}} {
		for _, k := range sorted(x.has) {
			if !named[i][k] {
				t.Errorf("the %s %q is not in docs/spec/surfaces.md: say where the other surfaces have it", x.what, k)
			}
		}
		for _, k := range sorted(named[i]) {
			if !x.has[k] {
				t.Errorf("docs/spec/surfaces.md names the %s %q, which does not exist", x.what, k)
			}
		}
	}
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

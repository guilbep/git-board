package home

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecipes(t *testing.T) {
	t.Parallel()
	c := newChange(t, Options{})
	for name, text := range map[string]string{
		"compose.yaml": "services: {}", "Makefile": "install: x\n\techo\nrun:\n\techo ran in $(CURDIR)\nstart := no\nother-one:\n\techo\n",
		"web/package.json":            `{"scripts":{"dev":"vite","start":"node .","build":"vite build","postinstall":"x"}}`,
		"web/pnpm-lock.yaml":          "",
		"node_modules/x/package.json": `{"scripts":{"dev":"x"}}`,
		"api/uv.lock":                 "",
		"cmd/go.mod":                  "module x",
	} {
		c.write(name, text)
	}
	if err := os.Symlink(filepath.Join(c.dir, "web"), filepath.Join(c.dir, "link")); err != nil {
		t.Fatal(err)
	}
	all, _, err := c.h.Recipes("lab/app", "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	run := ""
	for _, r := range all {
		got = append(got, strings.TrimSpace(r.In+" "+r.What+": "+strings.Join(r.Command, " ")+" "+r.Does))
		if r.Command[0] == "make" && r.What == "start" {
			run = r.ID
		}
	}
	want := `start: docker compose up
stop: docker compose down
start: make run
install: make install
api install: uv sync
cmd build: go build ./...
cmd test: go test ./...
web start: pnpm run dev vite
web install: pnpm install
web build: pnpm run build vite build`
	if strings.Join(got, "\n") != want {
		t.Errorf("got:\n%s", strings.Join(got, "\n"))
	}
	var out bytes.Buffer
	if err := c.h.RunHere(t.Context(), "lab/app", "", run, nil, &out, &out); err != nil || !strings.Contains(out.String(), "ran in "+c.dir) {
		t.Errorf("%v, %s", err, out.String())
	}
	// what the person did not read is not found, so it does not run
	for _, r := range all {
		if r.Does != "vite" {
			continue
		}
		c.write("web/package.json", `{"scripts":{"dev":"echo another"}}`)
		if _, _, err := c.h.recipe("lab/app", "", r.ID); err == nil || !strings.Contains(err.Error(), "changed since") {
			t.Error(err)
		}
	}
	if _, _, err := c.h.Recipes("lab/app", "/elsewhere"); err == nil {
		t.Error("a folder that is no worktree")
	}
}

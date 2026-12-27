package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThemes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	const all = "ground = '#1a1b26'\nink = '#c0caf5'\nmain = '#7aa2f7'\nneeds = '#ff9e64'\n"
	for name, c := range map[string]struct{ text, name, wrong string }{
		"whole":        {text: all, name: "Yours"},
		"named":        {text: "name = 'Night'\n" + all, name: "Night"},
		"one missing":  {text: strings.Replace(all, "ink", "in", 1), wrong: "ink"},
		"no colour":    {text: all + "rail = 'url(//example.org)'", wrong: "rail"},
		"not TOML":     {text: "ground = ", wrong: "theme.toml"},
		"short colour": {text: strings.Replace(all, "#1a1b26", "#111", 1), wrong: "ground"},
	} {
		got, err := ownTheme(write(name+"/theme.toml", c.text))
		if c.wrong != "" {
			if got != nil || err == nil || !strings.Contains(err.Error(), c.wrong) {
				t.Errorf("%s: %+v, %v", name, got, err)
			}
		} else if err != nil || got.Name != c.name || got.Needs != "#ff9e64" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	if got, err := ownTheme(filepath.Join(dir, "none")); got != nil || err != nil {
		t.Errorf("no file: %+v, %v", got, err)
	}
	write("current/theme/colors.toml", "accent = '#7aa2f7'\nforeground = '#a9b1d6'\nbackground = '#1a1b26'\ncolor3 = '#e0af68'\n")
	write("current/theme.name", "tokyo-night\n")
	if got, err := omarchyTheme(filepath.Join(dir, "current")); err != nil || *got != (Theme{Name: "Omarchy: tokyo-night", Ground: "#1a1b26", Ink: "#a9b1d6", Main: "#7aa2f7", Needs: "#e0af68"}) {
		t.Errorf("Omarchy's: %+v, %v", got, err)
	}
}

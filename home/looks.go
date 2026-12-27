package home

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/guilbep/git-board/app"
)

// The look of the pages: one of six themes, the person's own from a file, or
// the desktop's. It is kept here and not in a browser, as home and each
// board are pages of other ports, which share nothing there.

// Theme is what a person's own look needs. The page makes the other colours
// of these, and keeps each text readable.
type Theme struct {
	Name   string `json:"name" toml:"name"`
	Ground string `json:"ground" toml:"ground"` // behind all
	Ink    string `json:"ink" toml:"ink"`       // the text
	Main   string `json:"main" toml:"main"`     // what acts, and what is chosen
	Needs  string `json:"needs" toml:"needs"`   // what waits for a person
	Rail   string `json:"rail,omitempty" toml:"rail"`
}

// Looks are the ones that a page can have here besides its six.
type Looks struct {
	Look    string `json:"look"` // the person's, "" when none was chosen
	Own     *Theme `json:"own,omitempty"`
	Omarchy *Theme `json:"omarchy,omitempty"`
	File    string `json:"file"`            // the one that holds Own
	Wrong   string `json:"wrong,omitempty"` // why Own or Omarchy can't be read
}

// The looks to choose from: LookAuto is light or dark as the computer.
const (
	LookAuto    = "computer"
	LookOwn     = "own"
	LookOmarchy = "omarchy"
)

// LookIDs are all of them.
var LookIDs = []string{LookAuto, "lake", "lake-night", "brick", "embers", "fir", "chalk", LookOwn, LookOmarchy}

// ReadLooks reads the choice and the two files: a change of one shows when
// a page asks again.
func ReadLooks() (Looks, error) {
	s, err := readSettings()
	if err != nil {
		return Looks{}, err
	}
	p, err := settingsFile()
	if err != nil {
		return Looks{}, err
	}
	out := Looks{Look: s.Look, File: filepath.Join(filepath.Dir(p), "theme.toml")}
	var wrong []error
	out.Own, err = ownTheme(out.File)
	wrong = append(wrong, err)
	if dir, err := os.UserHomeDir(); err == nil {
		out.Omarchy, err = omarchyTheme(filepath.Join(dir, ".config", "omarchy", "current"))
		wrong = append(wrong, err)
	}
	if err := errors.Join(wrong...); err != nil {
		out.Wrong = err.Error()
	}
	return out, nil
}

// KeepLook keeps the person's choice.
func KeepLook(ctx context.Context, look string) error {
	if !slices.Contains(LookIDs, look) {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s: no such theme; there are %s", app.PlainLine(look), strings.Join(LookIDs, ", "))}
	}
	return changeSettings(ctx, func(s *homeSettings) { s.Look = look })
}

// ownTheme reads the person's file, nil without one.
func ownTheme(file string) (*Theme, error) {
	var t Theme
	if ok, err := readColours(file, &t); !ok {
		return nil, err
	}
	if t.Name == "" {
		t.Name = "Yours"
	}
	return t.checked(file)
}

// omarchyTheme reads the theme that Omarchy has now, nil on another desktop.
// dir is its folder "current", where the names never change: a new theme
// takes the place of the one before.
func omarchyTheme(dir string) (*Theme, error) {
	file := filepath.Join(dir, "theme", "colors.toml")
	var c struct {
		Accent     string `toml:"accent"`
		Foreground string `toml:"foreground"`
		Background string `toml:"background"`
		Yellow     string `toml:"color3"`
	}
	if ok, err := readColours(file, &c); !ok {
		return nil, err
	}
	t := Theme{Name: "Omarchy", Ground: c.Background, Ink: c.Foreground, Main: c.Accent, Needs: c.Yellow}
	if name, err := os.ReadFile(filepath.Join(dir, "theme.name")); err == nil {
		if s := app.PlainLine(strings.TrimSpace(string(name))); s != "" {
			t.Name += ": " + s
		}
	}
	return t.checked(file)
}

func readColours(file string, to any) (bool, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		err = toml.Unmarshal(data, to)
	}
	if err != nil {
		return false, fmt.Errorf("%s: %w", file, err)
	}
	return true, nil
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// checked lets colours alone reach a page's style.
func (t Theme) checked(file string) (*Theme, error) {
	for _, c := range []struct{ key, value string }{{"ground", t.Ground}, {"ink", t.Ink}, {"main", t.Main}, {"needs", t.Needs}, {"rail", t.Rail}} {
		if c.key == "rail" && c.value == "" {
			continue
		}
		if !hexColour.MatchString(c.value) {
			return nil, fmt.Errorf("%s: %s is %q, and has to be a colour such as #1a1b26", file, c.key, app.PlainLine(c.value))
		}
	}
	return &t, nil
}

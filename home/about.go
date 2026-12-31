package home

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/guilbep/git-board/app"
)

// What a repository is made of, for a person who looks for one among
// hundreds: read from the names and the manifests of its checkout, or from
// what its forge says. Nothing of the repository is run, no link is
// followed, and only so much of it is read, as anyone may have written it.

// About is what a repository is. Its kind is a guess, or the person's word.
type About struct {
	Kind      string   `json:"kind,omitempty"` // Kinds; "" for no guess
	Text      string   `json:"text,omitempty"` // its own words for itself
	Languages []string `json:"languages"`      // the most used first
	Stack     []string `json:"stack"`          // what it is built with
	Icon      bool     `json:"icon,omitempty"` // it has a picture (Home.Icon)

	icon  string // its path in the checkout
	Yours bool   `json:"yours,omitempty"` // the kind is the person's word, no guess
}

// Kinds are what a repository can be.
var Kinds = []string{"map", "form", "web", "database", "data", "cli", "library", "infra", "docs"}

// How much of each repository is read.
const (
	aboutEntries = 4000
	aboutLevels  = 6
	aboutFolders = 40 // whose manifests are read
	aboutFile    = 256 << 10
)

// keptAbout is an About, and the state of the checkout that it is of.
type keptAbout struct {
	mark string
	about
}

type about = About

// Describe reads what the repositories of the last look are, those that
// changed since they were read. Now has it from then on.
func (h *Home) Describe(ctx context.Context) {
	h.mu.Lock()
	var repos []Repo
	if h.last != nil {
		repos = h.last.found.Repos
	}
	h.mu.Unlock()
	h.each(len(repos), func(i int) {
		r := repos[i]
		if ctx.Err() != nil || !cloned(r) {
			return
		}
		mark := aboutMark(r)
		h.mu.Lock()
		had, ok := h.abouts[r.Common]
		h.mu.Unlock()
		if ok && had.mark == mark {
			return
		}
		read := make(chan About, 1)
		go func() { // left behind when a file never ends
			defer func() {
				if recover() != nil { // a file made to break git-board hides no other
					read <- About{}
				}
			}()
			read <- describe(r.Dir)
		}()
		select {
		case a := <-read:
			h.mu.Lock()
			h.abouts[r.Common] = keptAbout{mark, a}
			h.mu.Unlock()
		case <-time.After(h.patience):
		case <-ctx.Done():
		}
	})
}

// cloned says that r has a checkout that a person made.
func cloned(r Repo) bool {
	return r.Problem == "" && !r.made && !r.only && len(r.Worktrees) > 0
}

// aboutMark changes when a commit or a checkout changes the files.
func aboutMark(r Repo) string {
	out := r.Dir
	for _, p := range []string{filepath.Join(r.Common, "index"), filepath.Join(r.Common, "HEAD"), r.Dir} {
		if st, err := os.Stat(p); err == nil {
			out += fmt.Sprintf(" %d %d", st.ModTime().UnixNano(), st.Size())
		}
	}
	return out
}

// changedAt is when a commit or a checkout was last made in a clone.
func changedAt(r Repo) (at time.Time) {
	logs := []string{filepath.Join(r.Common, "logs", "HEAD")}
	more, _ := filepath.Glob(filepath.Join(globbed(r.Common), "worktrees", "*", "logs", "HEAD"))
	for _, p := range append(logs, more...) {
		if st, err := os.Stat(p); err == nil && st.ModTime().After(at) {
			at = st.ModTime()
		}
	}
	return at
}

// globbed is a path that Glob takes as it is.
func globbed(p string) string {
	return strings.NewReplacer(`*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(p)
}

// withAbout gives each repository its level, and what is known of it.
func (h *Home) withAbout(out *Rows, repos []Repo) {
	at := map[string]Repo{}
	for _, r := range repos {
		at[r.Path] = r
	}
	h.mu.Lock()
	abouts := maps.Clone(h.abouts)
	h.mu.Unlock()
	mine, _ := readSettings() // broken: its own commands say so
	defer func() {
		for i := range out.Repositories {
			x := &out.Repositories[i]
			if kind := mine.Kinds[kindKey(out.Folder, *x)]; slices.Contains(Kinds, kind) {
				a := About{Languages: []string{}, Stack: []string{}}
				if x.About != nil {
					a = *x.About
				}
				a.Kind, a.Yours = kind, true
				x.About = &a
			}
		}
	}()
	for i := range out.Repositories {
		x := &out.Repositories[i]
		r, found := at[x.Path]
		switch {
		case found && cloned(r):
			x.Level = Code
			x.Changed = changedAt(r)
			x.Origin = r.Origin
			x.Copied = copiedOf(r.Common)
			if a, ok := abouts[r.Common]; ok {
				a := a.about
				if x.About != nil { // its forge's words, where it has none
					a.Text = cmp.Or(a.Text, x.About.Text)
				}
				x.About = &a
			}
		case found && r.Problem != "": // a clone, that can't be read
			x.Level = Code
		case x.Issues || x.State == Read || x.State == Reading:
			x.Level = Issues
		default:
			x.Level = OnlyListed
		}
	}
}

// kindKey names a repository in the person's settings: by where it is on its
// forge, so that a clone elsewhere is the same; else by its folder.
func kindKey(folder string, r Repository) string {
	return strings.ToLower(cmp.Or(r.Address, r.Origin, path.Join(filepath.ToSlash(folder), r.Path)))
}

// SetKind keeps the person's word on what a repository is; "" goes back to
// home's guess.
func (h *Home) SetKind(ctx context.Context, repository, kind string) error {
	if kind != "" && !slices.Contains(Kinds, kind) {
		return &app.Error{Class: app.Usage, Err: fmt.Errorf("%s is no kind: %s", app.PlainLine(kind), strings.Join(Kinds, ", "))}
	}
	rows := h.Now()
	i := slices.IndexFunc(rows.Repositories, func(r Repository) bool { return r.Path == repository })
	if i < 0 {
		return &app.Error{Class: app.NotFound, Err: errors.New("no such repository in the list: read it again")}
	}
	key := kindKey(rows.Folder, rows.Repositories[i])
	return changeSettings(ctx, func(s *homeSettings) {
		if s.Kinds == nil {
			s.Kinds = map[string]string{}
		}
		if s.Kinds[key] = kind; kind == "" {
			delete(s.Kinds, key)
		}
	})
}

// saidBy is what a forge says of a repository.
func saidBy(r *listedRepo) (*About, time.Time) {
	a := &About{Text: Short(r.About), Languages: []string{}, Stack: []string{}}
	if r.Language != "" {
		a.Languages = append(a.Languages, app.PlainLine(r.Language))
	}
	for _, t := range r.Topics[:min(len(r.Topics), 12)] {
		t = strings.ToLower(app.PlainLine(t))
		a.Stack = append(a.Stack, cmp.Or(tagOf[t], topicOf[t], t))
	}
	a.Kind = (&looked{stack: a.Stack}).kind()
	for _, t := range r.Topics {
		if a.Kind == "" && slices.Contains(Kinds, strings.ToLower(t)) {
			a.Kind = strings.ToLower(t)
		}
	}
	changed, _ := time.Parse(time.RFC3339, r.Pushed)
	return a, changed
}

// The levels of a repository: how much of it is on this computer.
const (
	Code       = "code"
	Issues     = "issues"
	OnlyListed = "listed"
)

// Matches says that each of the words is in what is known of r.
func (r Repository) Matches(words []string) bool {
	text := []string{r.Path, r.Address, r.Level}
	if a := r.About; a != nil {
		text = append(text, a.Kind, a.Text)
		text = append(append(text, a.Languages...), a.Stack...)
	}
	all := strings.ToLower(strings.Join(text, "\n"))
	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(all, strings.ToLower(w)) })
}

// Icon is the picture of the repository at that path, as a data: address:
// an <img> shows it, and runs nothing in it. "" for none.
func (h *Home) Icon(p string) string {
	r, ok := h.Repo(p)
	if !ok || !cloned(r) {
		return ""
	}
	h.mu.Lock()
	at := h.abouts[r.Common].icon
	h.mu.Unlock()
	if at == "" {
		return ""
	}
	root, err := os.OpenRoot(r.Dir)
	if err != nil {
		return ""
	}
	defer root.Close()
	kind, data := picture(root, at)
	if kind == "" {
		return ""
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// picture is the image in a file, and its media type; "" for none.
func picture(root *os.Root, at string) (kind string, data []byte) {
	data, err := smallFile(root, at)
	if err != nil {
		return "", nil
	}
	if path.Ext(at) == ".svg" {
		if !strings.Contains(string(data), "<svg") {
			return "", nil
		}
		return "image/svg+xml", data
	}
	if kind = http.DetectContentType(data); !strings.HasPrefix(kind, "image/") {
		return "", nil
	}
	return kind, data
}

// smallFile is a small file of the checkout. A link, a pipe or a device is
// none.
func smallFile(root *os.Root, at string) ([]byte, error) {
	at = filepath.FromSlash(at)
	st, err := root.Lstat(at)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > aboutFile {
		return nil, errors.New("no small file")
	}
	f, err := root.Open(at)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, aboutFile))
}

// notItsOwn are the folders whose files other people wrote, or a build.
var notItsOwn = map[string]bool{"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "venv": true, "env": true,
	"site-packages": true, "testdata": true, "fixtures": true, "third_party": true, "coverage": true, "__pycache__": true}

// looked is what was seen in a checkout.
type looked struct {
	root    *os.Root
	folders []string         // with a manifest, the root first
	files   map[string]bool  // the files of the first three levels, by path
	bytes   map[string]int64 // by language
	stack   []string
	bin     bool // it makes a command
	lib     bool // it is made to be used by another program
	text    string
}

// describe reads a checkout.
func describe(dir string) About {
	out := About{Languages: []string{}, Stack: []string{}}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return out
	}
	defer root.Close()
	l := &looked{root: root, files: map[string]bool{}, bytes: map[string]int64{}}
	l.walk()
	for _, f := range l.folders {
		l.manifests(f)
	}
	l.compose()
	out.Languages = append(out.Languages, l.languages()...)
	for _, tag := range l.stack {
		if !slices.Contains(out.Languages, tag) { // Vue is both
			out.Stack = append(out.Stack, tag)
		}
	}
	out.Text = l.words()
	out.Kind = l.kind()
	out.icon = l.icon()
	out.Icon = out.icon != ""
	return out
}

// walk notes the files, the nearest to the root first.
func (l *looked) walk() {
	type folder struct {
		at    string
		level int
	}
	seen := 0
	for next := []folder{{".", 0}}; len(next) > 0; next = next[1:] {
		f := next[0]
		d, err := l.root.Open(f.at)
		if err != nil {
			continue
		}
		entries, _ := d.ReadDir(aboutEntries)
		d.Close()
		slices.SortFunc(entries, func(a, b fs.DirEntry) int { return cmp.Compare(a.Name(), b.Name()) })
		manifest := false
		for _, e := range entries {
			name := e.Name()
			if seen++; seen > aboutEntries {
				return
			}
			at := path.Join(filepath.ToSlash(f.at), name)
			switch {
			case e.IsDir():
				if f.level+1 < aboutLevels && name[0] != '.' && !notItsOwn[strings.ToLower(name)] {
					next = append(next, folder{filepath.FromSlash(at), f.level + 1})
				}
			case e.Type().IsRegular():
				if f.level < 3 {
					l.files[at] = true
				}
				manifest = manifest || isManifest[name]
				if lang := languageOf[strings.ToLower(path.Ext(name))]; lang != "" {
					if st, err := e.Info(); err == nil && st.Size() < 1<<20 { // a bigger one was made by a program
						l.bytes[lang] += st.Size()
					}
				}
			}
		}
		if (manifest || f.at == ".") && f.level < 3 && len(l.folders) < aboutFolders {
			l.folders = append(l.folders, filepath.ToSlash(f.at))
		}
	}
}

func (l *looked) has(name string) bool { return l.files[name] }

func (l *looked) read(at string) []byte {
	if !l.files[at] {
		return nil
	}
	data, _ := smallFile(l.root, at)
	return data
}

func (l *looked) add(tags ...string) {
	for _, t := range tags {
		if t != "" && !slices.Contains(l.stack, t) {
			l.stack = append(l.stack, t)
		}
	}
}

// uses notes the packages that a manifest names.
func (l *looked) uses(names ...string) {
	slices.Sort(names)
	for _, n := range names {
		l.add(tagOf[strings.ToLower(n)])
	}
}

var requirement = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)

// manifests reads those of a folder.
func (l *looked) manifests(folder string) {
	in := func(name string) string { return path.Join(folder, name) }
	top := folder == "."
	var js struct {
		Description          string
		Private              bool
		Bin, Exports         any
		Main, Module         string
		Dependencies         map[string]any
		DevDependencies      map[string]any
		PeerDependencies     map[string]any
		OptionalDependencies map[string]any
	}
	if json.Unmarshal(l.read(in("package.json")), &js) == nil {
		for _, deps := range []map[string]any{js.Dependencies, js.PeerDependencies, js.DevDependencies} {
			for name := range deps {
				l.uses(name)
			}
		}
		l.lib = l.lib || top && !js.Private && (js.Main != "" || js.Module != "" || js.Exports != nil)
		l.bin = l.bin || top && js.Bin != nil
		if top {
			l.text = cmp.Or(l.text, js.Description)
		}
	}
	if mod := string(l.read(in("go.mod"))); mod != "" {
		for line := range strings.Lines(mod) {
			if strings.Contains(line, "// indirect") {
				continue
			}
			for _, word := range strings.Fields(line) {
				l.uses(word)
			}
		}
		if top {
			l.bin = l.bin || l.has("main.go") || slices.ContainsFunc([]string{"Cobra", "urfave/cli"}, func(t string) bool { return slices.Contains(l.stack, t) })
			l.lib = l.lib || !l.bin
		}
	}
	var py struct {
		Project struct {
			Description  string
			Dependencies []string
			Scripts      map[string]string
			Optional     map[string][]string `toml:"optional-dependencies"`
		}
		Tool struct {
			Poetry struct {
				Description  string
				Dependencies map[string]any
				Scripts      map[string]any
			}
		}
		Build any `toml:"build-system"`
	}
	if data := l.read(in("pyproject.toml")); data != nil && toml.Unmarshal(data, &py) == nil {
		for _, d := range py.Project.Dependencies {
			l.uses(requirement.FindString(d))
		}
		for _, more := range py.Project.Optional {
			for _, d := range more {
				l.uses(requirement.FindString(d))
			}
		}
		for name := range py.Tool.Poetry.Dependencies {
			l.uses(name)
		}
		if top {
			l.text = cmp.Or(l.text, py.Project.Description, py.Tool.Poetry.Description)
			l.bin = l.bin || len(py.Project.Scripts)+len(py.Tool.Poetry.Scripts) > 0
			l.lib = l.lib || py.Build != nil && !l.bin
		}
	}
	for _, name := range []string{"requirements.txt", "requirements-dev.txt", "environment.yml", "Pipfile"} {
		for line := range strings.Lines(string(l.read(in(name)))) {
			l.uses(requirement.FindString(strings.TrimLeft(line, " \t-\"")))
		}
	}
	var rs struct {
		Package      struct{ Description any }
		Bin          []any
		Lib          any
		Dependencies map[string]any
	}
	if data := l.read(in("Cargo.toml")); data != nil && toml.Unmarshal(data, &rs) == nil {
		for name := range rs.Dependencies {
			l.uses(name)
		}
		if top {
			said, _ := rs.Package.Description.(string)
			l.text = cmp.Or(l.text, said)
			l.bin = l.bin || len(rs.Bin) > 0 || l.has("src/main.rs")
			l.lib = l.lib || !l.bin
		}
	}
	for name, tag := range map[string]string{"composer.json": "PHP Composer", "Gemfile": "Ruby Bundler", "pom.xml": "Maven", "build.gradle": "Gradle", "build.gradle.kts": "Gradle", "DESCRIPTION": "R package",
		"Dockerfile": "Docker", "Chart.yaml": "Helm", "kustomization.yaml": "Kustomize", "ansible.cfg": "Ansible", "main.tf": "Terraform", "Makefile": "Make", "alembic.ini": "Alembic", "dbt_project.yml": "dbt",
		"Snakefile": "Snakemake", "nextflow.config": "Nextflow", "mkdocs.yml": "MkDocs", "zensical.toml": "Zensical", "hugo.toml": "Hugo", "wtx.toml": "wtx"} {
		if l.has(in(name)) {
			l.add(tag)
		}
	}
}

var image = regexp.MustCompile(`(?m)^\s*image:\s*["']?([\w./-]+)`)

// compose reads the services of Docker Compose.
func (l *looked) compose() {
	for _, f := range l.folders {
		for _, name := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"} {
			data := l.read(path.Join(f, name))
			if data == nil {
				continue
			}
			l.add("Docker Compose")
			for _, m := range image.FindAllSubmatch(data, -1) {
				l.uses("image " + path.Base(string(m[1])))
			}
		}
	}
	slices.SortStableFunc(l.stack, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
}

// rank puts what says the least last.
func rank(tag string) int {
	if i := slices.Index([]string{"Docker Compose", "Docker", "Make", "Vite", "Tailwind"}, tag); i >= 0 {
		return i + 1
	}
	return 0
}

// languages are those with a tenth of the text or more, three at most.
// Prose counts when there is nothing else.
func (l *looked) languages() (out []string) {
	total := int64(0)
	for lang, n := range l.bytes {
		if lang != "Markdown" {
			total += n
			out = append(out, lang)
		}
	}
	if total == 0 && l.bytes["Markdown"] > 0 {
		return []string{"Markdown"}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(l.bytes[b], l.bytes[a]), cmp.Compare(a, b)) })
	out = slices.DeleteFunc(out, func(lang string) bool { return l.bytes[lang]*10 < total })
	return out[:min(3, len(out))]
}

// words are its own for itself: its manifest's, else the first line of
// prose of its README.
func (l *looked) words() string {
	said := l.text
	for _, name := range []string{"README.md", "readme.md", "README.rst", "README"} {
		if said != "" {
			break
		}
		fence := false
		for line := range strings.Lines(string(l.read(name))) {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "```") {
				fence = !fence
			}
			if said != "" { // the rest of its paragraph
				if line == "" || len(said) > 400 {
					break
				}
				said += " " + line
				continue
			}
			if !fence && len(line) >= 20 && !strings.ContainsAny(line[:1], "#<[!|>=-*`:.") {
				said = line
			}
		}
	}
	return Short(plainWords(said))
}

var link = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)

func plainWords(s string) string {
	return strings.NewReplacer("**", "", "`", "", "__", "").Replace(link.ReplaceAllString(s, "$1"))
}

// Short is a text of another person on one line of a page.
func Short(s string) string {
	const most = 140
	s = app.PlainLine(s)
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	cut := string([]rune(s)[:most])
	if i := strings.LastIndexByte(cut, ' '); i > most/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:") + "…"
}

// kind is a guess: what it is for before how it is built.
func (l *looked) kind() string {
	any := func(tags ...string) bool {
		return slices.ContainsFunc(tags, func(t string) bool { return slices.Contains(l.stack, t) })
	}
	web := any("Vue", "Nuxt", "React", "Next.js", "Svelte", "Angular", "Astro", "Django", "Flask", "FastAPI", "Rails", "Laravel", "Express", "Streamlit", "Shiny")
	prose := len(l.languages()) == 1 && l.languages()[0] == "Markdown"
	switch {
	case any("MapLibre", "Leaflet", "OpenLayers", "Mapbox", "Cesium", "deck.gl", "GeoServer", "Folium"):
		return "map"
	case l.bin && !any("Next.js", "Nuxt", "Django", "Rails"):
		return "cli"
	case any("SurveyJS", "FormKit", "LimeSurvey", "Form.io"):
		return "form"
	case any("Airflow", "Dagster", "Prefect", "Luigi", "dbt", "Snakemake", "Nextflow"):
		return "data"
	case any("Docusaurus", "VitePress", "MkDocs", "Zensical", "Hugo") && !web:
		return "docs"
	case web && !l.lib:
		return "web"
	case any("Alembic", "Prisma") && !web:
		return "database"
	case l.lib:
		return "library"
	case web:
		return "web"
	case any("Terraform", "Ansible", "Helm", "Kustomize"):
		return "infra"
	case l.bytes["SQL"] > 0 && len(l.languages()) > 0 && l.languages()[0] == "SQL":
		return "database"
	case prose:
		return "docs"
	case any("Pandas", "Polars", "Jupyter") || l.bytes["Jupyter"] > 0:
		return "data"
	case any("Docker Compose"):
		return "infra"
	}
	return ""
}

var (
	iconLink = regexp.MustCompile(`(?i)<link\b[^>]*\brel=["']?[^"'>]*\bicon\b[^>]*>`)
	iconHref = regexp.MustCompile(`(?i)\bhref=["']?([^"'\s>]+)`)
)

// icon is where its picture is: the one that its page names, else a file
// with a name for one.
func (l *looked) icon() string {
	good := func(at string) bool {
		if !filepath.IsLocal(filepath.FromSlash(at)) || !slices.Contains([]string{".svg", ".png", ".ico", ".webp", ".gif", ".jpg"}, path.Ext(at)) {
			return false
		}
		kind, _ := picture(l.root, at)
		return kind != ""
	}
	for _, f := range l.folders {
		page := string(l.read(path.Join(f, "index.html")))
		for _, tag := range iconLink.FindAllString(page, 8) {
			m := iconHref.FindStringSubmatch(tag)
			if m == nil || strings.Contains(m[1], ":") {
				continue
			}
			href, _, _ := strings.Cut(strings.TrimLeft(strings.NewReplacer("%PUBLIC_URL%", "", "%BASE_URL%", "").Replace(m[1]), "./"), "?")
			for _, in := range []string{"public", "", "static"} {
				if at := path.Join(f, in, href); good(at) {
					return at
				}
			}
		}
	}
	for _, name := range []string{"favicon.svg", "icon.svg", "logo.svg", "favicon.png", "icon.png", "logo.png", "favicon.ico"} {
		for _, f := range l.folders {
			for _, in := range []string{"public", "", "static", "app", "src", "assets", "docs"} {
				if at := path.Join(f, in, name); l.has(at) && good(at) {
					return at
				}
			}
		}
	}
	return ""
}

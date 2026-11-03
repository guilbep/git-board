// Package matrix is the visibility matrix (issue #77): every pair of forge
// projects, private, internal and public, on GitHub and GitLab, synced
// through git-board, checked against the rules of docs/spec/sync.md's
// "Nothing private published". The run is matrix_test.go, against the
// fake forge by default, against github.com and gitlab.epfl.ch with
// -matrix.real; docs/guide/visibility-matrix.md says how to run it.
package matrix

import "github.com/guilbep/git-board/core/forge"

// Kind is a cell's project: a forge and a visibility.
type Kind string

const (
	GHPrivate  Kind = "gh-private"
	GHPublic   Kind = "gh-public"
	GLPrivate  Kind = "gl-private"
	GLInternal Kind = "gl-internal"
	GLPublic   Kind = "gl-public"
)

// Kinds are the matrix's projects, in the report's order.
var Kinds = []Kind{GHPrivate, GHPublic, GLPrivate, GLInternal, GLPublic}

// GitHub says the kind is a GitHub project, else a GitLab one.
func (k Kind) GitHub() bool { return k == GHPrivate || k == GHPublic }

// Visibility is the kind's.
func (k Kind) Visibility() forge.Visibility {
	switch k {
	case GHPublic, GLPublic:
		return forge.Public
	case GLInternal:
		return forge.Internal
	}
	return forge.Private
}

// Crosses says whether an issue opened on the source project reaches the
// destination, publish-private off. It is the spec's rules written out by
// hand, never computed from sync's own code, so that the run checks one
// against the other:
//
//   - "A public project gets nothing pulled from one that isn't": a
//     private source reaches private destinations only.
//   - "An internal project counts as public as a destination and as not
//     public as a source": nothing private goes to it, nothing of it goes
//     to a public one, and "between two internal projects, nothing goes
//     either".
//   - A public source goes everywhere.
//
// With publish-private set, every source reaches every destination; an
// issue opened in git-board, with no forge for origin, reaches every
// project; and a git remote gets every issue, whatever its forge (the spec
// has no rule for remotes).
var Crosses = map[Kind]map[Kind]bool{
	//            to: gh-private      gh-public        gl-private      gl-internal       gl-public
	GHPrivate:  {GHPrivate: true, GHPublic: false, GLPrivate: true, GLInternal: false, GLPublic: false},
	GHPublic:   {GHPrivate: true, GHPublic: true, GLPrivate: true, GLInternal: true, GLPublic: true},
	GLPrivate:  {GHPrivate: true, GHPublic: false, GLPrivate: true, GLInternal: false, GLPublic: false},
	GLInternal: {GHPrivate: true, GHPublic: false, GLPrivate: true, GLInternal: false, GLPublic: false},
	GLPublic:   {GHPrivate: true, GHPublic: true, GLPrivate: true, GLInternal: true, GLPublic: true},
}

// Cell is one scenario: a source project and a destination, or a project
// alone (Dst "") with a git remote.
type Cell struct{ Src, Dst Kind }

// Name names the cell for -run: gh-private-to-gl-public, gh-private-alone.
func (c Cell) Name() string {
	if c.Dst == "" {
		return string(c.Src) + "-alone"
	}
	return string(c.Src) + "-to-" + string(c.Dst)
}

// Cells are every source → destination pair, a kind with itself included
// (two projects), then each kind alone.
func Cells() []Cell {
	var out []Cell
	for _, s := range Kinds {
		for _, d := range Kinds {
			out = append(out, Cell{s, d})
		}
	}
	for _, s := range Kinds {
		out = append(out, Cell{Src: s})
	}
	return out
}

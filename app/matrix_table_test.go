package app

import "github.com/guilbep/git-board/forge"

// The visibility matrix (GB-45, docs/spec/sync.md): every pair
// of forge projects, private, internal and public, as GitHub and GitLab
// have them, synced through git-board, checked against the rule of
// docs/spec/sync.md, "Nothing private published". This file is the
// expected table, written by hand from the spec. matrix_test.go runs it on
// the fake forge, matrix_real_test.go on real ones.

// matrixKind is a cell's project: a forge and a visibility.
type matrixKind string

const (
	ghPrivate  matrixKind = "gh-private"
	ghPublic   matrixKind = "gh-public"
	glPrivate  matrixKind = "gl-private"
	glInternal matrixKind = "gl-internal"
	glPublic   matrixKind = "gl-public"
)

// matrixKinds are the matrix's projects, in the report's order. GitHub has
// no internal project.
var matrixKinds = []matrixKind{ghPrivate, ghPublic, glPrivate, glInternal, glPublic}

func (k matrixKind) onGitHub() bool { return k == ghPrivate || k == ghPublic }

// visibility is the kind's.
func (k matrixKind) visibility() forge.Visibility {
	switch k {
	case ghPublic, glPublic:
		return forge.Public
	case glInternal:
		return forge.Internal
	}
	return forge.Private
}

// matrixCrosses says whether an issue opened on the source project
// reaches the destination, publish-private off. It is the spec's rule
// written out by hand, never computed from sync's code, so that the run
// checks one against the other:
//
//   - "A public project gets nothing pulled from one that isn't": a
//     private source reaches private destinations only.
//   - "An internal project counts as public as a destination and as not
//     public as a source": nothing private goes to it, nothing of it goes
//     to a public one, and "between two internal projects, nothing goes
//     either".
//   - A public source goes everywhere.
//
// With publish-private set, every source reaches every destination. An
// issue opened in git-board has no forge for origin: it reaches every
// project. The git remote here is a local path, pushed with no check
// (TestPushGuard covers a remote on a forge).
var matrixCrosses = map[matrixKind]map[matrixKind]bool{
	//            to: gh-private      gh-public        gl-private      gl-internal       gl-public
	ghPrivate:  {ghPrivate: true, ghPublic: false, glPrivate: true, glInternal: false, glPublic: false},
	ghPublic:   {ghPrivate: true, ghPublic: true, glPrivate: true, glInternal: true, glPublic: true},
	glPrivate:  {ghPrivate: true, ghPublic: false, glPrivate: true, glInternal: false, glPublic: false},
	glInternal: {ghPrivate: true, ghPublic: false, glPrivate: true, glInternal: false, glPublic: false},
	glPublic:   {ghPrivate: true, ghPublic: true, glPrivate: true, glInternal: true, glPublic: true},
}

// matrixCell is one scenario: a source project and a destination with
// publish-private off or on, or a source alone (dst "") with its git
// remote.
type matrixCell struct {
	src, dst matrixKind
	pp       bool
}

// name names the cell for -run: gh-private-to-gl-public,
// gh-private-to-gl-public-pp, gh-private-alone.
func (c matrixCell) name() string {
	if c.dst == "" {
		return string(c.src) + "-alone"
	}
	n := string(c.src) + "-to-" + string(c.dst)
	if c.pp {
		n += "-pp"
	}
	return n
}

// crosses is the rule for the cell: true when the issue opened on the
// source reaches the destination.
func (c matrixCell) crosses() bool { return c.pp || matrixCrosses[c.src][c.dst] }

// matrixCells are every source and destination pair, a kind with itself
// included (two projects), with publish-private off then on, then each
// kind alone.
func matrixCells() []matrixCell {
	var out []matrixCell
	for _, pp := range []bool{false, true} {
		for _, s := range matrixKinds {
			for _, d := range matrixKinds {
				out = append(out, matrixCell{s, d, pp})
			}
		}
	}
	for _, s := range matrixKinds {
		out = append(out, matrixCell{src: s})
	}
	return out
}

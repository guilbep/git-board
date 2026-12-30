package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/releases/proof"

	"github.com/guilbep/git-board/inside"
)

// The cycle's set-up (experimental): the checks and test suites the
// project's own files suggest, and whose signed results count, written at
// once. The gate reads both from the base branch: a set-up counts once it
// is committed there.

// CycleSetup is what the set-up has, and what it would write.
type CycleSetup struct {
	Base string `json:"base"` // the branch whose checks and signers rule
	// Checks and Tests are the names the file has: none, and nothing can
	// be proven.
	Checks []string `json:"checks"`
	Tests  []string `json:"tests"`
	// Proposed is what a save adds: nothing the file has already.
	Proposed    proof.Proposal `json:"proposed"`
	SignersFile string         `json:"signers_file"`
	Signers     []CycleSigner  `json:"signers"`
	// You are the signer a save adds: this clone's signing key. KeyError
	// says why it has none.
	You      *CycleSigner `json:"you,omitempty"`
	KeyError string       `json:"key_error,omitempty"`
	// Findings is the private place of the security findings; none without
	// the security step.
	Findings *FindingsSetup `json:"findings,omitempty"`
	// NotOnBase are the files whose text here is not the base's yet.
	NotOnBase []string `json:"not_on_base"`
}

// CycleSigner is a signer, and whether it is this clone's key.
type CycleSigner struct {
	proof.Signer
	Yours bool `json:"yours,omitempty"`
}

// CycleSetupPick is what a save writes: the proposed checks and suites by
// name (nil: all of them), and the name your key signs as ("": You's).
type CycleSetupPick struct {
	Checks, Tests []string
	Name          string
	NoSigner      bool // leaves the signers file as it is
}

// ReadCycleSetup reads the set-up, and proposes; it writes nothing.
func (b *Board) ReadCycleSetup(ctx context.Context) (CycleSetup, error) {
	if !b.CycleOn() {
		return CycleSetup{}, ErrCycleOff
	}
	text, _, err := ConfigText(b.Dir)
	if err != nil {
		return CycleSetup{}, err
	}
	c := b.Config.Cycle
	s := CycleSetup{Base: b.BaseRef(ctx, b.Config.Branches.Base), Checks: slices.Sorted(maps.Keys(c.Checks)), Tests: slices.Sorted(maps.Keys(c.Tests)), SignersFile: c.SignersFile(), NotOnBase: []string{}}
	if s.Checks == nil {
		s.Checks = []string{}
	}
	if s.Tests == nil {
		s.Tests = []string{}
	}
	if s.Proposed, err = proof.Propose(b.Dir); err != nil { // a lefthook.yml that does not parse
		s.Proposed = proof.Proposal{Skipped: []proof.Skip{{Name: "lefthook.yml", Why: err.Error()}}}
	}
	for _, l := range []*map[string]proof.Suite{&s.Proposed.Checks, &s.Proposed.Tests} {
		has := c.Checks
		if l == &s.Proposed.Tests {
			has = c.Tests
		}
		if *l == nil {
			*l = map[string]proof.Suite{}
		}
		for name, x := range *l {
			if _, ok := has[name]; ok {
				delete(*l, name)
			} else if strings.Contains(name, ".") { // a dot parts a key's tables
				delete(*l, name)
				s.Proposed.Skipped = append(s.Proposed.Skipped, proof.Skip{Name: name, Run: strings.Join(x.Run, " "), Why: "a name with a dot: add it by hand"})
			}
		}
	}

	if s.Findings, err = b.findingsSetup(ctx); err != nil {
		return s, err
	}
	signers, err := b.signers(s.SignersFile)
	if err != nil {
		return s, err
	}
	mine := ""
	pub, err := proof.PublicKey(ctx, b.Dir)
	if err == nil {
		var typ string
		if typ, mine, err = proof.ParseKey(pub); err == nil {
			s.You = &CycleSigner{proof.Signer{Name: b.signerName(ctx), Type: typ, Key: mine}, true}
		}
	}
	if err != nil {
		s.KeyError = err.Error()
	}
	s.Signers = []CycleSigner{}
	for _, x := range proof.Signers(signers) {
		yours := x.Key == mine && mine != ""
		s.Signers = append(s.Signers, CycleSigner{x, yours})
		if yours {
			s.You = nil // there already
		}
	}
	for _, f := range []struct {
		path string
		text []byte
	}{{conf.FileName, text}, {s.SignersFile, signers}} {
		if at, err := proof.Show(ctx, b.Dir, s.Base, f.path); err == nil && !bytes.Equal(at, f.text) {
			s.NotOnBase = append(s.NotOnBase, f.path)
		}
	}
	return s, nil
}

// signers is the signers file as it is here, nil for none.
func (b *Board) signers(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(b.Dir, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func (b *Board) writeSigners(path string, data []byte) error {
	return inside.Write(b.Dir, filepath.FromSlash(path), data)
}

var notName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// signerName is what the viewer signs as: their login, else their name.
// Never their address: the file is the repository's, for all to read.
func (b *Board) signerName(ctx context.Context) string {
	if m, err := b.viewer(ctx, ""); err == nil && m.Login != "" && !strings.Contains(m.Login, "@") {
		return m.Login
	}
	name, _ := gitRunIn(ctx, b.Dir, "", "config", "--get", "user.name")
	return cmp.Or(strings.Trim(notName.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-"), "-._"), "me")
}

// cycleSetupKeys are the keys of .git-board.toml a save of pick sets.
func (s CycleSetup) keys(pick CycleSetupPick) (map[string]any, error) {
	set := map[string]any{}
	for _, l := range []struct {
		table, flag string
		names       []string
		from        map[string]proof.Suite
	}{{"checks", "check", pick.Checks, s.Proposed.Checks}, {"tests", "test suite", pick.Tests, s.Proposed.Tests}} {
		names := l.names
		if names == nil {
			names = slices.Collect(maps.Keys(l.from))
		}
		for _, name := range names {
			x, ok := l.from[name]
			if !ok {
				return nil, usagef("no %s %q is proposed: %s", l.flag, name, cmp.Or(strings.Join(slices.Sorted(maps.Keys(l.from)), ", "), "none is"))
			}
			t := map[string]any{"run": anys(x.Run)}
			if x.Dir != "" {
				t["dir"] = x.Dir
			}
			if len(x.Files) > 0 {
				t["files"] = anys(x.Files)
			}
			set["cycle."+l.table+"."+name] = t
		}
	}
	return set, nil
}

func anys(l []string) []any {
	out := make([]any, len(l))
	for i, s := range l {
		out[i] = s
	}
	return out
}

// WriteCycleSetup writes what pick keeps of the proposal in
// .git-board.toml, and your key in the signers file. Neither is
// committed: that is yours to do, on the base.
func (b *Board) WriteCycleSetup(ctx context.Context, pick CycleSetupPick) error {
	s, err := b.ReadCycleSetup(ctx)
	if err != nil {
		return err
	}
	set, err := s.keys(pick)
	if err != nil {
		return err
	}
	var signers []byte
	if s.You != nil && !pick.NoSigner {
		file, err := b.signers(s.SignersFile)
		if err != nil {
			return err
		}
		if signers, err = proof.AddSigner(file, cmp.Or(strings.TrimSpace(pick.Name), s.You.Name), s.You.Type+" "+s.You.Key); err != nil {
			return usagef("%v", err)
		}
	}
	if len(set) == 0 && signers == nil {
		return usagef("nothing to set up: no check is proposed, and no key to add")
	}
	if len(set) > 0 {
		_, v, err := ConfigText(b.Dir)
		if err != nil {
			return err
		}
		if _, err := SetConfigKeys(b.Dir, set, v, false); err != nil {
			return err
		}
	}
	if signers != nil {
		if err := b.writeSigners(s.SignersFile, signers); err != nil {
			return fmt.Errorf("the checks are written, the signers file is not: %w", err)
		}
	}
	return nil
}

// AddCycleSigner adds a key to the signers file: publicKey, a .pub file's
// line, or, "", this clone's own.
func (b *Board) AddCycleSigner(ctx context.Context, name, publicKey string) error {
	if !b.CycleOn() {
		return ErrCycleOff
	}
	if strings.TrimSpace(publicKey) == "" {
		var err error
		if publicKey, err = proof.PublicKey(ctx, b.Dir); err != nil {
			return usagef("%v", err)
		}
	}
	if strings.TrimSpace(name) == "" {
		return usagef("a signer needs a name")
	}
	return b.editSigners(func(file []byte) ([]byte, error) { return proof.AddSigner(file, strings.TrimSpace(name), publicKey) })
}

// RemoveCycleSigner takes a key, in base64, out of the signers file.
func (b *Board) RemoveCycleSigner(key string) error {
	if !b.CycleOn() {
		return ErrCycleOff
	}
	return b.editSigners(func(file []byte) ([]byte, error) { return proof.RemoveSigner(file, key) })
}

func (b *Board) editSigners(edit func([]byte) ([]byte, error)) error {
	path := b.Config.Cycle.SignersFile()
	file, err := b.signers(path)
	if err != nil {
		return err
	}
	out, err := edit(file)
	if err != nil {
		return usagef("%v", err)
	}
	return b.writeSigners(path, out)
}

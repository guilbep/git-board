package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/cycle"
	"github.com/guilbep/git-board/domain/issues"
	"github.com/guilbep/git-board/domain/people"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/domain/sign"
	"github.com/guilbep/git-board/kernel"
)

// Signed changes (docs/spec/forge.md): this clone signs what its person
// writes, and reads the signatures against the base branch's signers file.

const (
	// SignKey is the git config key that says what this computer signs.
	SignKey = "git-board.sign"
	// SigningKeyEnv is the key that signs in place of git's
	// user.signingkey: an agent's own.
	SigningKeyEnv = "GIT_BOARD_SIGNING_KEY"
)

// SignModes are SignKey's values: all is the default.
var SignModes = []string{"all", "decisions", "none"}

// seals is the base's signers file, read (issues.Seals).
type seals struct {
	base, path string // the ref read, "" for none, and the file there
	required   bool
	file       []byte // nil for none
	lines      []sign.Line
	mark       string
	err        error // the base does not read

	mu   sync.Mutex
	read map[string]verdict // by issue and operation
}

type verdict struct {
	names []string
	err   error
}

// signersAtBase is the base's rules on signatures, read again when a branch
// moved, by one git: each show and each write asks.
func (b *Board) signersAtBase(ctx context.Context) *seals {
	common := filepath.Dir(b.folder)
	s, _ := b.seals.get(b.Config.Branches.Base+"\n"+refsStamp(common), func() (*seals, error) {
		// what this folder says holds until a commit on the base says more
		s := &seals{required: b.Config.Signing.Required, path: b.Config.Cycle.SignersFile(), read: map[string]verdict{}}
		var text []byte
		s.base, text, s.file, s.err = b.atBase(ctx, s.path)
		switch {
		case s.err != nil:
		case s.base == "": // a repository without a commit
		case text == nil:
			s.required = false
		default:
			var cfg *Config
			f, err := conf.Parse(conf.FileName, text)
			if err == nil {
				cfg, err = readConfig(f, nil)
			}
			if s.err = err; err != nil {
				break
			}
			s.required = cfg.Signing.Required
			if p := cfg.Cycle.SignersFile(); p != s.path {
				s.path = p
				s.file, s.err = proof.Show(ctx, b.Dir, s.base, p)
			}
		}
		s.lines = sign.Read(s.file)
		h := sha256.Sum256(fmt.Appendf(nil, "%v\n%s", s.required, s.file))
		s.mark = hex.EncodeToString(h[:])
		return s, nil
	})
	return s
}

// atBase reads .git-board.toml and the signers file of the base branch, the
// one BaseRef names: its ref, "" when there is none, and nil for a file that
// it does not have.
func (b *Board) atBase(ctx context.Context, signers string) (ref string, text, keys []byte, err error) {
	var refs []string
	names := []string{"main", "master", "trunk"}
	if name := b.Config.Branches.Base; name != "" {
		names = []string{name}
	} else {
		refs = append(refs, "refs/remotes/origin/HEAD")
	}
	for _, n := range names {
		refs = append(refs, "refs/remotes/origin/"+n, "refs/heads/"+n)
	}
	if b.Config.Branches.Base != "" {
		refs = append(refs, names[0]) // a tag, or a commit
	}
	var in strings.Builder
	for _, r := range refs {
		fmt.Fprintf(&in, "%s^{commit}\n%s:%s\n%s:%s\n", r, r, conf.FileName, r, signers)
	}
	out, err := gitStdin(ctx, b.Dir, []byte(in.String()), "cat-file", "--batch")
	if err != nil {
		return "", nil, nil, err
	}
	next := func() []byte { // an object, nil for a missing one
		head, rest, _ := strings.Cut(out, "\n")
		out = rest
		i := strings.LastIndexByte(head, ' ')
		n, err := strconv.Atoi(head[i+1:])
		if i < 0 || err != nil || n+1 > len(out) {
			return nil
		}
		data := []byte(out[:n])
		out = out[n+1:]
		return data
	}
	for _, r := range refs {
		commit, text, keys := next(), next(), next()
		if commit != nil {
			return r, text, keys, nil
		}
	}
	return "", nil, nil, nil
}

// signedOnly says the project counts signed decisions alone.
func (b *Board) signedOnly(ctx context.Context) bool {
	return !b.readOnly && b.signersAtBase(ctx).required
}

// readSeals is the reader of a thread's signatures; nil in a project where
// nobody has a key for changes and no decision needs one.
func (b *Board) readSeals(ctx context.Context) issues.Seals {
	s := b.signersAtBase(ctx)
	if !s.required && !slices.ContainsFunc(s.lines, func(l sign.Line) bool { return l.For(sign.Namespace) }) {
		return nil
	}
	return s
}

func (s *seals) Mark() string { return s.mark }

func (s *seals) Of(issue kernel.ID) func(kernel.Entry, people.Who) *issues.Seal {
	seen := map[[sha256.Size]byte]kernel.ID{} // what was signed -> its pack
	return func(e kernel.Entry, author people.Who) *issues.Seal {
		payload, sig := kernel.Signed(issues.Kind.Name(), issue, e)
		if sig == "" {
			if e.Origin != nil {
				return nil // a forge's words
			}
			return &issues.Seal{State: issues.SealNone}
		}
		h := sha256.Sum256(payload)
		if first, ok := seen[h]; ok && first != e.ID.Pack() {
			return &issues.Seal{State: issues.SealBad, Why: "it is a copy of another change"}
		}
		seen[h] = e.ID.Pack()
		return s.seal(string(issue)+" "+string(e.ID), payload, sig, time.Unix(e.Time, 0), author)
	}
}

// seal is a signature read; key names it, "" for one not to keep.
func (s *seals) seal(key string, payload []byte, sig string, at time.Time, author people.Who) *issues.Seal {
	s.mu.Lock()
	v, ok := s.read[key]
	s.mu.Unlock()
	if !ok {
		v.names, v.err = sign.Verify(s.lines, sign.Namespace, payload, sig, at)
		if key != "" {
			s.mu.Lock()
			s.read[key] = v
			s.mu.Unlock()
		}
	}
	switch {
	case errors.Is(v.err, sign.ErrUnknown):
		return &issues.Seal{State: issues.SealUnlisted, Why: v.err.Error()}
	case v.err != nil:
		return &issues.Seal{State: issues.SealBad, Why: v.err.Error()}
	}
	for _, n := range v.names {
		agent, owner := agentOf(n)
		if isWho(n, author) {
			return &issues.Seal{State: issues.SealGood, By: n}
		}
		if agent != "" && isWho(owner, author) {
			return &issues.Seal{State: issues.SealGood, By: n, Agent: agent}
		}
	}
	return &issues.Seal{State: issues.SealUnlisted, By: v.names[0], Why: "the project lists the key as " + v.names[0]}
}

// agentOf is an agent's name in the signers file, coder@alice, in its parts;
// "" for a person's.
func agentOf(name string) (agent, owner string) {
	i := strings.LastIndex(name, "@")
	if i < 1 {
		return "", ""
	}
	return name[:i], name[i+1:]
}

// isWho says a name of the signers file is a person's: their login. The name
// they give themselves counts only for one without a login, who has no role
// that a login gives.
func isWho(name string, w people.Who) bool {
	if w.Login != "" {
		return strings.EqualFold(name, w.Login)
	}
	return strings.EqualFold(name, nameSlug(w.Name))
}

func nameSlug(name string) string {
	return strings.Trim(notName.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-"), "-._")
}

// keySilent is a key that did not answer: what is not a decision is written
// without it for a minute, and does not wait for it each time.
type keySilent struct {
	mu  sync.Mutex
	at  time.Time
	why string
}

func (k *keySilent) set(why string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.at, k.why = time.Now(), why
}

func (k *keySilent) get() (string, time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.why, k.at
}

// signWith is what this computer signs, and with which key: "" for none.
func (b *Board) signWith(ctx context.Context) (mode, key string, chosen bool) {
	mode = "all"
	out, _ := gitRun(ctx, b.Dir, "config", "--get-regexp", `^(user\.signingkey|git-board\.sign)$`)
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		k, v, _ := strings.Cut(line, " ")
		switch v = strings.TrimSpace(v); k {
		case SignKey:
			if slices.Contains(SignModes, v) {
				mode, chosen = v, true
			}
		case "user.signingkey":
			key = v
		}
	}
	if v := os.Getenv(SigningKeyEnv); v != "" {
		key = v
	}
	if key == "" {
		return mode, "", chosen
	}
	key, err := proof.KeyPath(key)
	if err != nil {
		return mode, "", chosen
	}
	if !strings.HasPrefix(key, "key::") && !strings.HasPrefix(key, "ssh-") {
		if _, err := os.Stat(key); err != nil {
			return mode, "", chosen // the id of a GPG key, or a file that is gone
		}
	}
	return mode, key, chosen
}

// decides is what a write decides, in words, "" for nothing; takes says that
// it may take a decision back.
func decides(ops []kernel.Op) (what string, takes bool) {
	for _, op := range ops {
		var d struct {
			Meta        map[string]string `json:"meta"`
			Add, Remove []string
		}
		if json.Unmarshal(op.Data, &d) != nil {
			continue
		}
		switch op.Kind {
		case "comment", "set-meta":
			if w := cycle.Decision(d.Meta); w != "" {
				what = w
			}
		case "change-labels":
			if cycle.SetsRisk(slices.Concat(d.Add, d.Remove)) {
				what = "risk"
			}
		case "delete":
			takes = true
		}
	}
	return what, takes
}

// sign is the signature of what the person here writes (kernel.Signer).
func (b *Board) sign(ctx context.Context, ops []kernel.Op, payload []byte) (string, []byte, error) {
	me := string(b.Issues.Me)
	for _, op := range ops {
		if op.Author != me || op.Origin != nil {
			return "", nil, nil // someone else's words, brought in
		}
	}
	what, takes := decides(ops)
	required := what != "" && b.signedOnly(ctx)
	refuse := func(why string) (string, []byte, error) {
		return "", nil, &Error{Class: Forbidden, Err: fmt.Errorf("this project counts signed decisions only, and this %s can't be signed: %s", what, why)}
	}
	mode, key, chosen := "all", "", false
	if b.signs {
		mode, key, chosen = b.signWith(ctx)
	}
	if key == "" && what != "" && mode != "none" {
		if sig, signed, ok, err := b.signInBrowser(ctx, what, payload); ok || err != nil {
			return sig, signed, err
		}
	}
	if !b.signs {
		if required {
			return refuse("the server signs for nobody. Make a passkey in Settings, Keys, and a developer lists it; or decide in git-board on your computer, with your own key")
		}
		return "", nil, nil
	}
	if mode == "none" || mode == "decisions" && what == "" && !takes || key == "" {
		if !required {
			return "", nil, nil
		}
		if key == "" {
			return refuse("git's user.signingkey names no SSH key here")
		}
		return refuse("git config " + SignKey + " is none")
	}
	if what == "" {
		if _, at := b.silent.get(); time.Since(at) < time.Minute {
			return "", nil, nil
		}
		if !takes && !(chosen && mode == "all") && touches(ctx, key) {
			return "", nil, nil // a security key asks for a touch: for a decision alone
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	sig, err := proof.SignAs(proof.Quiet(ctx), sign.Namespace, key, payload)
	if err != nil {
		b.silent.set("your key did not sign: " + err.Error())
		if required {
			return refuse("your key did not answer: " + err.Error())
		}
		return "", nil, nil
	}
	b.silent.set("")
	b.silent.mu.Lock()
	b.silent.at = time.Time{}
	b.silent.mu.Unlock()
	if required {
		who, _, err := b.People.WhoAmI(ctx)
		if err != nil {
			return "", nil, err
		}
		s := b.signersAtBase(ctx)
		if seal := s.seal("", payload, sig, time.Unix(ops[0].Time, 0), who); seal.State != issues.SealGood {
			return refuse(seal.Why + ". A developer adds it to " + s.path + " on " + b.BaseRef(ctx, b.Config.Branches.Base))
		} else if seal.Agent != "" && what == "risk" {
			return refuse("it is signed by the agent " + seal.Agent + ", and a person sets it")
		}
	}
	return sig, nil, nil
}

// touches says a key is a security key's.
func touches(ctx context.Context, key string) bool {
	pub, err := proof.PublicKeyOf(ctx, key)
	return err == nil && strings.HasPrefix(pub, "sk-")
}

// Keys is who can sign a change here, and what this computer signs.
type Keys struct {
	// Base is the branch whose signers file File counts, and Required what
	// it asks; RequiredHere is this folder's .git-board.toml.
	Base         string `json:"base"`
	File         string `json:"file"`
	Required     bool   `json:"required"`
	RequiredHere bool   `json:"required_here"`
	// NotOnBase says that the signers file or the setting here is not the
	// base's yet: it counts once it is.
	NotOnBase bool   `json:"not_on_base"`
	BaseError string `json:"base_error,omitempty"`
	Keys      []Key  `json:"keys"`

	// Name is what your key is listed as, "" while you chose nobody.
	Name  string `json:"name,omitempty"`
	Signs string `json:"signs"` // SignModes
	// Yours is this computer's key; none, and KeyError says why. Silent is
	// why it did not sign the last time.
	Yours    *Key   `json:"yours,omitempty"`
	KeyError string `json:"key_error,omitempty"`
	Silent   string `json:"silent,omitempty"`
	// Hosted says that this server is not the person's computer: nothing
	// is signed here.
	Hosted bool `json:"hosted,omitempty"`
}

// Key is a public key and whose it is.
type Key struct {
	Name        string `json:"name"`
	Agent       string `json:"agent,omitempty"` // coder of coder@alice, and Of alice
	Of          string `json:"of,omitempty"`
	Type        string `json:"type"`
	Key         string `json:"key"` // in base64
	Fingerprint string `json:"fingerprint"`
	// For is what it signs: changes, checks, releases.
	For    []string `json:"for"`
	Before string   `json:"before,omitempty"` // it counts until this day, 2026-12-31
	Yours  bool     `json:"yours,omitempty"`
	// Host is the web address that a passkey belongs to, "" for another key.
	Host string `json:"host,omitempty"`
	// OnBase says that its line counts already, as it is here.
	OnBase bool `json:"on_base"`
}

// keyUses are the namespaces a key is trusted in, in words.
var keyUses = []struct{ ns, word string }{{sign.Namespace, "changes"}, {proof.Namespace, "checks"}, {proof.ReleaseNamespace, "releases"}}

func keyOf(l sign.Line) Key {
	k := Key{Name: strings.Join(l.Names, ", "), Type: l.Key.Type(), Fingerprint: ssh.FingerprintSHA256(l.Key), Host: sign.PasskeyHost(l.Key), For: []string{}}
	_, k.Key, _ = strings.Cut(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(l.Key))), " ")
	if len(l.Names) == 1 {
		k.Agent, k.Of = agentOf(l.Names[0])
	}
	for _, u := range keyUses {
		if l.For(u.ns) {
			k.For = append(k.For, u.word)
		}
	}
	if !l.Before.IsZero() {
		k.Before = l.Before.Format(time.DateOnly)
	}
	return k
}

// Keys reads who can sign: the signers file of this folder, against the
// base's.
func (b *Board) Keys(ctx context.Context) (Keys, error) {
	at := b.signersAtBase(ctx)
	path := b.Config.Cycle.SignersFile()
	out := Keys{Base: b.BaseRef(ctx, b.Config.Branches.Base), File: path, Required: at.required, RequiredHere: b.Config.Signing.Required, Keys: []Key{}, Hosted: !b.signs}
	if at.err != nil {
		out.BaseError = at.err.Error()
	}
	file, err := b.signers(path)
	if err != nil {
		return out, err
	}
	out.NotOnBase = string(file) != string(at.file) || out.Required != out.RequiredHere
	me, known, err := b.People.WhoAmI(ctx)
	if err != nil {
		known = false // a person who is gone from the board
	}
	if known {
		out.Name = b.signerName(ctx)
	}
	mine := ""
	if b.signs {
		mode, key, _ := b.signWith(ctx)
		out.Signs = mode
		out.Silent, _ = b.silent.get()
		if key == "" {
			out.KeyError = "git's user.signingkey names no SSH key here"
		} else if pub, err := proof.PublicKeyOf(ctx, key); err != nil {
			out.KeyError = err.Error()
		} else if ls := sign.Read([]byte(b.signerName(ctx) + " " + pub)); len(ls) == 1 {
			k := keyOf(ls[0])
			k.For, k.Yours, mine = []string{}, true, k.Key
			out.Yours = &k
		}
	}
	for _, l := range sign.Read(file) {
		k := keyOf(l)
		k.Yours = k.Key == mine && mine != "" || k.Host != "" && known && isWho(k.Name, me)
		k.OnBase = slices.ContainsFunc(at.lines, func(o sign.Line) bool {
			x := keyOf(o)
			return x.Key == k.Key && x.Name == k.Name && x.Before == k.Before && slices.Equal(x.For, k.For)
		})
		if k.Yours && k.Key == mine && slices.Contains(k.For, "changes") {
			out.Yours.For, out.Yours.Name, out.Yours.OnBase = k.For, k.Name, k.OnBase
		}
		out.Keys = append(out.Keys, k)
	}
	return out, nil
}

// AddKey lets a key sign changes, in the signers file of this folder:
// publicKey is a .pub file's line, "" for this computer's; name the login of
// its person, or agent@login, "" for the one who writes here. It counts once a
// developer brings it to the base branch.
func (b *Board) AddKey(ctx context.Context, name, publicKey string) error {
	if strings.TrimSpace(publicKey) == "" {
		if !b.signs {
			return usagef("the key of this computer is the server's: give yours, a .pub file's line")
		}
		_, key, _ := b.signWith(ctx)
		if key == "" {
			return usagef("git's user.signingkey names no SSH key here")
		}
		var err error
		if publicKey, err = proof.PublicKeyOf(ctx, key); err != nil {
			return usagef("%v", err)
		}
	}
	if name = strings.TrimSpace(name); name == "" {
		name = b.signerName(ctx)
	}
	return b.editSigners(func(file []byte) ([]byte, error) { return proof.Trust(file, name, publicKey, sign.Namespace) })
}

// RemoveKey takes a key, in base64, out of the signers file: nothing that it
// signed counts then.
func (b *Board) RemoveKey(key string) error {
	return b.editSigners(func(file []byte) ([]byte, error) { return proof.RemoveSigner(file, key) })
}

// EndKey lets a key count until a day, 2026-12-31: what it signed before
// stays good, as for a person who leaves.
func (b *Board) EndKey(key, day string) error {
	on, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return usagef("a day as 2026-12-31, not %q", day)
	}
	return b.editSigners(func(file []byte) ([]byte, error) { return sign.End(file, key, on) })
}

// SetSigns writes what this computer signs in the clone's git config.
func (b *Board) SetSigns(ctx context.Context, mode string) error {
	if !slices.Contains(SignModes, mode) {
		return usagef("what to sign: %s, not %q", strings.Join(SignModes, ", "), mode)
	}
	if !b.signs {
		return usagef("nothing is signed here: this is a server, and not your computer")
	}
	_, err := gitRun(ctx, b.Dir, "config", "--local", SignKey, mode)
	return err
}

// SetSignedOnly writes [signing] required in .git-board.toml.
func (b *Board) SetSignedOnly(on bool) error {
	_, v, err := ConfigText(b.Dir)
	if err != nil {
		return err
	}
	_, err = SetConfigKeys(b.Dir, map[string]any{"signing.required": on}, v, false)
	return err
}

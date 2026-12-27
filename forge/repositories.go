package forge

import "context"

// Repository is one of the repositories of an organization, a group or an
// account, as its forge lists it. Every name in it is another person's.
type Repository struct {
	ID       string // the forge's, for good: a rename keeps it
	Path     string // EPFL-ENAC/co2-calculator, as the forge spells it
	Branch   string // the default one, "" in an empty repository
	Pushed   string // when it last changed, in the forge's own words
	Archived bool
	Fork     bool
}

type gitKey struct{}

type gitPlace struct {
	dir string
	env []string
}

// MaxPages is where a list of repositories ends: a forge that always has one
// more page is not followed for ever.
const MaxPages = 500

// WithGit is ctx, in which the logins are asked of git and of gh in the
// folder dir with the environment env. git reads the config of the
// repository it runs in, which may name a credential helper: a program.
func WithGit(ctx context.Context, dir string, env []string) context.Context {
	return context.WithValue(ctx, gitKey{}, gitPlace{dir, env})
}

// Git is WithGit's folder and environment: "" and nil for the process's own.
func Git(ctx context.Context) (dir string, env []string) {
	p, _ := ctx.Value(gitKey{}).(gitPlace)
	return p.dir, p.env
}

package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/guilbep/git-board/conf"
	"github.com/guilbep/git-board/domain/releases/proof"
	"github.com/guilbep/git-board/forge"
)

// ShareCopy offers a copy to the team: a pull request on origin's forge that
// adds its address to .git-board.toml, on the base branch as origin has it.
// The files checked out and the branch in use stay as they are. It answers
// the pull request's address; ErrNoPuller when origin is on no forge.
func (b *Board) ShareCopy(ctx context.Context, address string) (string, error) {
	all, err := b.ListCopies(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(all, func(c CopyPlace) bool { return samePlace(c.Address, address) })
	switch {
	case i < 0:
		return "", usagef("%s is no copy of this project: git board copy lists them", PlainLine(NoCredentials(address)))
	case all[i].Team && !all[i].Waits:
		return "", usagef("%s is the team's already", PlainLine(address))
	case filepath.IsAbs(all[i].Address):
		return "", usagef("%s is a folder on this computer: the team can't reach it", PlainLine(address))
	}
	address = all[i].Address
	open := OriginPuller
	if b.PRs != nil && b.PRs.Open != nil {
		open = b.PRs.Open
	}
	f, err := open(ctx, b)
	if err != nil {
		return "", err
	}
	branch := shareBranch(address)
	// offered before, by you or somebody else: that one, unless it was closed
	pr, err := f.FindPR(ctx, branch)
	if err != nil {
		return "", forgeErr(err)
	}
	if pr != nil && pr.State == "OPEN" {
		return pr.URL, b.shared(ctx, all[i], pr.URL)
	}
	if _, err := gitRun(ctx, b.Dir, "fetch", "--quiet", BoardRemote); err != nil {
		return "", fmt.Errorf("origin did not answer: %w", err)
	}
	base, ok := strings.CutPrefix(b.BaseRef(ctx, b.Config.Branches.Base), BoardRemote+"/")
	if !ok {
		return "", usagef("origin has no base branch: push it first")
	}
	commit, err := b.shareCommit(ctx, "refs/remotes/"+BoardRemote+"/"+base, address)
	if err != nil {
		return "", err
	}
	// forced: the branch is of this alone, and an older offer on it was closed
	if _, err := gitRun(ctx, b.Dir, "push", "--quiet", "--no-verify", BoardRemote, "+"+commit+":refs/heads/"+branch); err != nil {
		return "", fmt.Errorf("the branch %s did not go to origin: %w", branch, err)
	}
	pr, err = f.OpenPR(ctx, branch, base, "Keep a copy of the project at "+copyHost(address), shareBody(address))
	if err != nil {
		return "", forgeErr(fmt.Errorf("the branch %s is on origin, and no pull request of it: %w", branch, err))
	}
	return pr.URL, b.shared(ctx, all[i], pr.URL)
}

// shared notes the offer. One that the file here alone names is this clone's
// from now on too, and the team's once it is merged.
func (b *Board) shared(ctx context.Context, c CopyPlace, pull string) error {
	if c.Waits {
		if err := b.AddCopy(ctx, c.Address, false); err != nil {
			return err
		}
	}
	notes := b.copyNotes()
	n := notes[c.Address]
	n.Pull = pull
	notes[c.Address] = n
	return writeNote(b.copiesFile(), notes)
}

// shareBranch is the branch of the offer: one for each copy.
func shareBranch(address string) string {
	return "git-board/copy-" + TextVersion([]byte(address))[:8]
}

func copyHost(address string) string {
	t, _ := forge.FromRemote(address)
	return cmp.Or(t.Host, "another place")
}

func shareBody(address string) string {
	return "This adds a copy to `" + conf.FileName + "`:\n\n`" + address + "`\n\n" +
		"Once it is merged, each `git board sync` of the team fills the copy with the issues, the code and the tags, and goes on through it when this forge does not answer.\n\n" +
		"Everyone who syncs needs access to it there."
}

// shareCommit is a commit on base, whose one change is the address in the
// project's file. It is made beside the files checked out.
func (b *Board) shareCommit(ctx context.Context, base, address string) (string, error) {
	text, err := proof.Show(ctx, b.Dir, base, conf.FileName)
	if err != nil {
		return "", err
	}
	f, err := conf.Parse(conf.FileName, text)
	if err != nil {
		return "", fmt.Errorf("%s on the base branch: %w", conf.FileName, err)
	}
	has, probs := declareCopies(f).Get()
	if len(probs) > 0 {
		return "", fmt.Errorf("%s on the base branch: %w", conf.FileName, probs[0])
	}
	out, err := conf.SetValue(string(text), "copies.places", append(slices.Clone(has.Places), address))
	if err != nil {
		return "", err
	}
	if err := CheckConfig(b.Dir, []byte(out)); err != nil {
		return "", err
	}
	blob, err := gitRunIn(ctx, b.Dir, out, "hash-object", "-w", "--stdin")
	if err != nil {
		return "", err
	}
	list, err := gitRun(ctx, b.Dir, "ls-tree", "-z", base)
	if err != nil {
		return "", err
	}
	lines := slices.DeleteFunc(strings.SplitAfter(list, "\x00"), func(l string) bool {
		return l == "" || strings.HasSuffix(l, "\t"+conf.FileName+"\x00")
	})
	lines = append(lines, "100644 blob "+blob+"\t"+conf.FileName+"\x00")
	tree, err := gitRunIn(ctx, b.Dir, strings.Join(lines, ""), "mktree", "-z", "--missing")
	if err != nil {
		return "", err
	}
	args := []string{"commit-tree", tree, "-p", base, "-m", "Keep a copy of the project at " + copyHost(address)}
	if signs, _ := gitRun(ctx, b.Dir, "config", "--type=bool", "--get", "commit.gpgsign"); strings.TrimSpace(signs) == "true" {
		args = slices.Insert(args, 1, "-S") // commit-tree does not read it
	}
	return gitRunIn(ctx, b.Dir, "", args...)
}

// CopyForTeam offers the copy to the team, by a pull request. When origin is
// on no forge its address goes in the project's file here, with write.
func (b *Board) CopyForTeam(ctx context.Context, address string, write func(func() error) error) (note string, err error) {
	pull, err := b.ShareCopy(ctx, address)
	if errors.Is(err, ErrNoPuller) {
		if err := write(func() error { return b.TeamCopy(ctx, address) }); err != nil {
			return "", err
		}
		return "written in " + conf.FileName + ": it counts for the team once it is on " + cmp.Or(b.Config.Branches.Base, "the base branch"), nil
	}
	if err != nil {
		return "", err
	}
	return "for the team once this pull request is merged: " + pull, nil
}

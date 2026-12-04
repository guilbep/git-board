package app

import (
	"context"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/proof"
)

// ReleaseCheck is a check of the base at a release's commit: the proof
// domain's, named here for the surfaces.
type ReleaseCheck = proof.CheckStatus

// ReleaseProof is what a release's page shows of its proof (ADR 0024,
// sections 7 and 8), all of it read against what the base branch commits
// (ADR 0001, section 5).
type ReleaseProof struct {
	// TagSigner is who signed the tag, "" for no one the signers file knows.
	TagSigner string
	// Published is the record's lines, each signature that verifies named
	// with its signer.
	Published []releases.Published
	// Checks is the verdict of each check of the base at the commit.
	Checks []proof.CheckStatus
}

// ReleaseProof reads the proof of the release tag at commit, rec its
// record or nil. No base, no signers file, a signature that doesn't
// verify: each shows as less proof, never as an error. Each signature
// costs two ssh-keygen runs: this is for one release's page, never a list.
func (b *Board) ReleaseProof(ctx context.Context, tag, commit string, rec *releases.Record) ReleaseProof {
	p := ReleaseProof{Checks: []proof.CheckStatus{}}
	if rec != nil {
		p.Published = slices.Clone(rec.Published)
	}
	rules, err := AtBase(ctx, b.Dir, b.BaseRef(ctx, b.Config.Branches.Base))
	if err != nil {
		return p
	}
	if g, err := rules.Gate(ctx, b.Dir, commit); err == nil {
		p.Checks = g.Checks
	}
	if rules.Signers == nil {
		return p
	}
	p.TagSigner = tagSigner(ctx, b.Dir, tag, rules.Signers)
	for i, line := range p.Published {
		p.Published[i].Sigs = slices.Clone(line.Sigs)
		for j, s := range line.Sigs {
			payload, err := line.Payload(commit, s.Built)
			if err != nil {
				continue
			}
			if who, err := proof.VerifyAs(ctx, proof.ReleaseNamespace, rules.Signers, payload, s.Sig); err == nil {
				p.Published[i].Sigs[j].Signer = who
			}
		}
	}
	return p
}

// tagSigner is who signed the release tag, as signers name them: git
// signs a tag in the namespace "git", so the signer's line names it. ""
// for a tag not signed, not annotated, signed with another kind of key,
// or by a key the file doesn't let sign for git: a developer's own
// gpg.ssh.allowedSignersFile plays no part.
func tagSigner(ctx context.Context, dir, tag string, signers []byte) string {
	const begin, end = "-----BEGIN SSH SIGNATURE-----\n", "-----END SSH SIGNATURE-----"
	obj, err := gitRun(ctx, dir, "cat-file", "tag", "refs/tags/"+tag)
	payload, armored, signed := strings.Cut(obj, begin)
	if err != nil || !signed {
		return ""
	}
	sig, _, _ := strings.Cut(armored, end)
	who, err := proof.VerifyAs(ctx, "git", signers, []byte(payload), strings.ReplaceAll(sig, "\n", ""))
	if err != nil {
		return ""
	}
	return who
}

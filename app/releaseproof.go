package app

import (
	"context"
	"slices"
	"strings"

	"github.com/guilbep/git-board/domain/releases"
	"github.com/guilbep/git-board/domain/releases/proof"
)

// Vouched is rec's published lines, each signature that verifies named
// with its signer, as the signers file committed on the base branch names
// it (ADR 0024, section 7; ADR 0001, section 5). A signature that doesn't
// verify, no signers file or no base keeps no signer: the line is
// recorded, no more, and that is never an error. Each signature costs two
// ssh-keygen runs: this is for one release's page, never a list.
func (b *Board) Vouched(ctx context.Context, rec releases.Record) []releases.Published {
	out := slices.Clone(rec.Published)
	rules, err := AtBase(ctx, b.Dir, b.BaseRef(ctx, b.Config.Branches.Base))
	if err != nil || rules.Signers == nil {
		return out
	}
	for i, p := range out {
		out[i].Sigs = slices.Clone(p.Sigs)
		for j, s := range p.Sigs {
			payload, err := p.Payload(rec.Commit, s.Built)
			if err != nil {
				continue
			}
			if who, err := proof.VerifyAs(ctx, proof.ReleaseNamespace, rules.Signers, payload, s.Sig); err == nil {
				out[i].Sigs[j].Signer = who
			}
		}
	}
	return out
}

// TagSigner is who signed the release tag, as the base's signers file
// names them: git signs a tag in the namespace "git", so the signer's
// line names it. "" for a tag not signed, not annotated, signed with
// another kind of key, or by a key the file doesn't let sign for git: a
// developer's own gpg.ssh.allowedSignersFile plays no part.
func (b *Board) TagSigner(ctx context.Context, tag string) string {
	const begin, end = "-----BEGIN SSH SIGNATURE-----\n", "-----END SSH SIGNATURE-----"
	obj, err := gitRun(ctx, b.Dir, "cat-file", "tag", "refs/tags/"+tag)
	payload, armored, signed := strings.Cut(obj, begin)
	if err != nil || !signed {
		return ""
	}
	sig, _, _ := strings.Cut(armored, end)
	rules, err := AtBase(ctx, b.Dir, b.BaseRef(ctx, b.Config.Branches.Base))
	if err != nil || rules.Signers == nil {
		return ""
	}
	who, err := proof.VerifyAs(ctx, "git", rules.Signers, []byte(payload), strings.ReplaceAll(sig, "\n", ""))
	if err != nil {
		return ""
	}
	return who
}

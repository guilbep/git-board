package code

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// ChangesIn for a repository that is only read (Repo.Scratch). git
// merge-tree writes the merged tree's objects, and runs the merge drivers
// that the config names. Told to write them elsewhere, it still sets the
// time of each object the repository has already, a whole pack's too. So
// the merge is made here, a file at a time, from what git reads.

// entry is a path in a tree: its mode and its object, "" for none.
type entry struct{ mode, oid string }

// changesInRead tells whether merging branch into base would change no
// file of base: each file branch changed since they parted is, in base, as
// the branch has it, or merges to what base has.
// A file that the branch renamed is followed.
// ponytail: one that the base renamed after the branch was merged counts as
// not merged, where merge-tree follows it; read the base's renames if that
// shows in a real repository.
func (r Repo) changesInRead(ctx context.Context, base, branch string) bool {
	changed, err := r.git(ctx, "diff-tree", "-r", "-z", "--raw", "-M", "--merge-base", base, branch)
	if err != nil {
		return false // no common commit, or several
	}
	files, err := kept(r, "tree "+base, func() (map[string]entry, error) {
		out, err := r.git(ctx, "ls-tree", "-r", "-z", "--full-tree", base)
		if err != nil {
			return nil, err
		}
		files := map[string]entry{}
		for f := range strings.SplitSeq(string(out), "\x00") { // "<mode> <type> <id>\t<path>"
			head, path, _ := strings.Cut(f, "\t")
			if h := strings.Fields(head); len(h) == 3 {
				files[path] = entry{h[0], h[2]}
			}
		}
		return files, nil
	})
	if err != nil {
		return false
	}
	type merge struct{ ours, old, theirs string }
	var merges []merge
	var oids []string
	f := strings.Split(strings.TrimSuffix(string(changed), "\x00"), "\x00") // ":<old mode> <new mode> <old id> <new id> <letter>", then the path, and a renamed one's new path
	for i := 0; i+1 < len(f); i += 2 {
		h := strings.Fields(strings.TrimPrefix(f[i], ":"))
		if len(h) != 5 {
			return false
		}
		if strings.HasPrefix(h[4], "R") {
			if _, there := files[f[i+1]]; there || i+2 >= len(f) { // the old name is in the base
				return false
			}
			i++
		}
		there := func(mode, oid string) entry {
			if strings.Trim(mode, "0") == "" {
				return entry{}
			}
			return entry{mode, oid}
		}
		old, theirs, ours := there(h[0], h[2]), there(h[1], h[3]), files[f[i+1]]
		switch {
		case ours == theirs:
		case ours == old, !old.file(), !theirs.file(), !ours.file(), // not taken, or not to be merged
			theirs.mode != old.mode && theirs.mode != ours.mode:
			return false
		case theirs.oid == old.oid: // its mode alone
		case theirs.oid != ours.oid:
			merges = append(merges, merge{ours.oid, old.oid, theirs.oid})
			oids = append(oids, ours.oid, old.oid, theirs.oid)
		}
	}
	if len(merges) == 0 {
		return true
	}
	texts, err := r.blobs(ctx, "", oids)
	if err != nil {
		return false
	}
	tmp, err := os.MkdirTemp(r.Scratch, "merge-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(tmp)
	for _, m := range merges {
		args := []string{"merge-file", "-p", "-q"}
		for name, oid := range map[string]string{"ours": m.ours, "old": m.old, "theirs": m.theirs} {
			text, ok := texts[oid]
			if !ok || os.WriteFile(filepath.Join(tmp, name), text, 0o600) != nil {
				return false
			}
		}
		// its exit code is the number of conflicts
		out, err := Repo{Dir: tmp}.git(ctx, append(args, "ours", "old", "theirs")...)
		if err != nil || string(out) != string(texts[m.ours]) {
			return false
		}
	}
	return true
}

// file says the entry is a plain file: no link, no submodule, not absent.
func (e entry) file() bool { return strings.HasPrefix(e.mode, "100") }

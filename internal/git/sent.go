package git

import (
	"context"
	"strings"
)

// Change is a commit, and the files it changes.
type Change struct {
	Commit string
	Files  []string // from the repository's root
}

// commitMark starts a commit's line in what ChangesSent reads from git log,
// so a commit's id is never taken for a file's name.
const commitMark = "\x01"

// ChangesSent are the commits a push of local, a commit, sends to a remote,
// oldest first, each with the files under paths, from the repository's
// root, that it adds or changes against its first parent; a commit that
// changes none of them is left out. Where held, the commit the remote holds
// at the ref, is one this repository holds, those are the commits local
// holds that held doesn't. Where it is zeros, as for a ref the remote
// lacks, or one this repository hasn't fetched, they are those no ref of
// remote, by its name, holds as fetched. Every commit is read, a side
// branch's included, as each is sent whole.
func (r Repo) ChangesSent(ctx context.Context, local, held, remote string, paths []string) ([]Change, error) {
	args := []string{"log", "--reverse", "--full-history", "--diff-merges=first-parent", "--diff-filter=d",
		"-z", "--name-only", "--format=%x01%H", local}
	known, err := r.holdsCommit(ctx, held)
	if err != nil {
		return nil, err
	}
	if known {
		args = append(args, "^"+held)
	} else {
		args = append(args, "--not", "--remotes="+remote)
	}
	out, err := r.git(ctx, append(append(args, "--"), pathspecs(paths)...)...)
	if err != nil {
		return nil, err
	}
	return changes(string(out)), nil
}

// holdsCommit reports whether id names a commit this repository holds: not
// where it is zeros.
func (r Repo) holdsCommit(ctx context.Context, id string) (bool, error) {
	if strings.Trim(id, "0") == "" {
		return false, nil
	}
	_, ok, err := r.Commit(ctx, id)
	return ok, err
}

// changes reads git log's -z --name-only output, each commit's line marked
// with commitMark.
func changes(out string) []Change {
	var all []Change
	for field := range strings.SplitSeq(out, "\x00") {
		field = strings.TrimPrefix(field, "\n")
		if id, ok := strings.CutPrefix(field, commitMark); ok {
			all = append(all, Change{Commit: id})
			continue
		}
		if field != "" && len(all) > 0 {
			all[len(all)-1].Files = append(all[len(all)-1].Files, field)
		}
	}
	return all
}

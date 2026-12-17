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
// root, that it adds or changes; a commit that changes none of them is left
// out. They are the commits local holds that no ref of remote, by its name,
// holds as fetched, nor held, the commit the remote holds at the ref, where
// this repository holds it. A commit's files are those it changes against
// its parent; a merge's, those that differ from every parent, as a
// resolution does, so a file a merge carries whole from a parent is judged
// in the commit that made it, or not at all where the remote holds that.
func (r Repo) ChangesSent(ctx context.Context, local, held, remote string, paths []string) ([]Change, error) {
	not := []string{"--remotes=" + remote}
	known, err := r.holdsCommit(ctx, held)
	if err != nil {
		return nil, err
	}
	if known {
		not = append(not, held)
	}
	return r.changesOf(ctx, local, not, paths)
}

// ChangesSince are the commits tip holds that base doesn't, oldest first,
// each with the files under paths it adds or changes, as ChangesSent gives
// them: every commit a pull request or a push brings, whatever refs hold
// them.
func (r Repo) ChangesSince(ctx context.Context, tip, base string, paths []string) ([]Change, error) {
	return r.changesOf(ctx, tip, []string{base}, paths)
}

// changesOf are the commits tip holds that none of not does, as ChangesSent
// gives them.
func (r Repo) changesOf(ctx context.Context, tip string, not, paths []string) ([]Change, error) {
	args := []string{"log", "--reverse", "--full-history", "--diff-merges=combined", "--diff-filter=d",
		"-z", "--name-only", "--format=%x01%H", tip, "--not"}
	args = append(append(append(args, not...), "--"), pathspecs(paths)...)
	out, err := r.git(ctx, args...)
	if err != nil {
		return nil, err
	}
	return changes(string(out)), nil
}

// MergesSent are the merge commits a push of local, a commit, sends, oldest
// first, that no remote holds, by any of its refs as fetched, nor held, the
// commit the remote pushed to holds at the ref: a merge another remote
// holds is published already, and the push brings it nowhere new.
func (r Repo) MergesSent(ctx context.Context, local, held string) ([]string, error) {
	args := []string{"rev-list", "--merges", "--reverse", local, "--not", "--remotes"}
	known, err := r.holdsCommit(ctx, held)
	if err != nil {
		return nil, err
	}
	if known {
		args = append(args, held)
	}
	out, err := r.git(ctx, args...)
	return strings.Fields(string(out)), err
}

// MergesSince are the merge commits tip holds that base doesn't, oldest
// first, whatever refs hold them.
func (r Repo) MergesSince(ctx context.Context, tip, base string) ([]string, error) {
	out, err := r.git(ctx, "rev-list", "--merges", "--reverse", tip, "--not", base)
	return strings.Fields(string(out)), err
}

// RemoteHolds reports whether remote, by its name, holds commit, as this
// repository last fetched it: a ref of it is at the commit or after it. A
// remote given by its URL holds nothing so.
func (r Repo) RemoteHolds(ctx context.Context, remote, commit string) (bool, error) {
	out, err := r.git(ctx, "rev-list", "--max-count=1", commit, "--not", "--remotes="+remote)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == "", nil
}

// RemoteFetched reports whether this repository holds refs of remote, by
// its name, as fetched from it.
func (r Repo) RemoteFetched(ctx context.Context, remote string) (bool, error) {
	out, err := r.git(ctx, "for-each-ref", "--count=1", "--format=%(refname)", "refs/remotes/"+remote+"/")
	return strings.TrimSpace(string(out)) != "", err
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

// CheckedOut is the branch the checkout is on, as a full ref such as
// refs/heads/main; "" where HEAD names a commit alone, as during a rebase.
func (r Repo) CheckedOut(ctx context.Context) (string, error) {
	return r.checkedOut(ctx)
}

// MergesBetween reports whether to holds a merge that from doesn't.
func (r Repo) MergesBetween(ctx context.Context, from, to string) (bool, error) {
	out, err := r.git(ctx, "rev-list", "--min-parents=2", "--max-count=1", to, "^"+from)
	return len(strings.TrimSpace(string(out))) > 0, err
}

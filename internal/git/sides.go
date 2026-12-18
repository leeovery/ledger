package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// Sides are the commits a merge joins, and where they parted.
type Sides struct {
	Ours   string   // the commit the merge is made on: HEAD, or a merge commit's first parent
	Theirs string   // the commit it joins, the first of them in a merge of several
	Others []string // the further commits a merge of several joins, as an octopus merge does
	Base   string   // where they all parted; "" where they share no commit
}

// Commits are every commit s joins, ours first.
func (s Sides) Commits() []string {
	return append([]string{s.Ours, s.Theirs}, s.Others...)
}

// MergeSides are the sides of the merge under way, and whether one is:
// HEAD, and the commits MERGE_HEAD lists; or, before git has written it, as
// git's hooks of a merge run, those action names, action being
// GIT_REFLOG_ACTION as git sets it for them: "merge X Y" names the commits
// X and Y name, branch, tag or id, and a pull the branch it pulls, as
// MergedBranch reads it. Of them, it keeps those the merge commit will
// have as parents, as independent says: none, where git fast-forwards.
func (r Repo) MergeSides(ctx context.Context, action string) (Sides, bool, error) {
	joins, err := r.mergeHeads(ctx)
	if err == nil && len(joins) == 0 {
		joins, err = r.actionJoins(ctx, action)
	}
	if err != nil || len(joins) == 0 {
		return Sides{}, false, err
	}
	head, ok, err := r.Commit(ctx, "HEAD")
	if err != nil || !ok {
		return Sides{}, false, err
	}
	parents, err := r.independent(ctx, append([]string{head}, joins...))
	if err != nil || len(parents) < 2 {
		return Sides{}, false, err
	}
	return r.sides(ctx, parents[0], parents[1:])
}

// independent are commits, in their order, but those another of them
// holds, as git drops them from the parents of the merge it makes: HEAD
// too, where a commit it joins holds it, as git then fast-forwards, or
// merges the rest alone.
func (r Repo) independent(ctx context.Context, commits []string) ([]string, error) {
	out, err := r.git(ctx, append([]string{"merge-base", "--independent", "--end-of-options"}, commits...)...)
	if err != nil {
		return nil, err
	}
	kept := strings.Fields(string(out))
	var parents []string
	for _, c := range commits {
		if slices.Contains(kept, c) && !slices.Contains(parents, c) {
			parents = append(parents, c)
		}
	}
	return parents, nil
}

// ParentSides are the sides of commit, a merge: its first parent, and the
// others it joins; and whether it is a merge. A commit of one parent has
// none.
func (r Repo) ParentSides(ctx context.Context, commit string) (Sides, bool, error) {
	parents, err := r.Parents(ctx, commit)
	if err != nil || len(parents) < 2 {
		return Sides{}, false, err
	}
	return r.sides(ctx, parents[0], parents[1:])
}

// Parents are the parents of commit, the first first: none for a root.
func (r Repo) Parents(ctx context.Context, commit string) ([]string, error) {
	out, err := r.git(ctx, "rev-list", "--parents", "--max-count=1", "--end-of-options", commit)
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) == 0 {
		return nil, nil
	}
	return ids[1:], nil
}

// Merging reports whether a merge is under way: git has written
// MERGE_HEAD, as where it stopped on a conflict.
func (r Repo) Merging(ctx context.Context) (bool, error) {
	heads, err := r.mergeHeads(ctx)
	return len(heads) > 0, err
}

// mergeHeads are the commits MERGE_HEAD lists, a line each: none where no
// merge is under way.
func (r Repo) mergeHeads(ctx context.Context) ([]string, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "MERGE_HEAD")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(strings.TrimSpace(string(out)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return strings.Fields(string(data)), err
}

// actionJoins are the commits action, GIT_REFLOG_ACTION as MergeSides
// reads it, names: none where it names no merge, or a name in it no commit.
func (r Repo) actionJoins(ctx context.Context, action string) ([]string, error) {
	verb, args := readAction(action)
	if verb != "merge" {
		ref, err := r.branchActing(ctx, action)
		if err != nil || ref == "" {
			return nil, err
		}
		args = []string{ref}
	}
	joins := make([]string, len(args))
	for i, name := range args {
		commit, ok, err := r.Commit(ctx, name)
		if err != nil || !ok {
			return nil, err
		}
		joins[i] = commit
	}
	return joins, nil
}

// sides are the sides of a merge of joins, one commit or more, into ours.
func (r Repo) sides(ctx context.Context, ours string, joins []string) (Sides, bool, error) {
	s := Sides{Ours: ours, Theirs: joins[0], Others: joins[1:]}
	out, ok, err := r.query(ctx, append([]string{"merge-base", "--octopus", "--end-of-options"}, s.Commits()...)...)
	if err != nil {
		return Sides{}, false, err
	}
	if ok {
		s.Base = strings.TrimSpace(string(out))
	}
	return s, true, nil
}

// SideTrees are the files under paths, each from the repository's root,
// that s's base, ours and theirs hold, each read: base's empty where they
// share no commit.
func (r Repo) SideTrees(ctx context.Context, s Sides, paths []string) (base, ours, theirs Tree, err error) {
	trees, err := r.Trees(ctx, []string{s.Base, s.Ours, s.Theirs}, paths)
	if err != nil {
		return Tree{}, Tree{}, Tree{}, err
	}
	return trees[0], trees[1], trees[2], nil
}

// Trees are the files under paths, each from the repository's root, that
// each of commits holds, each read: empty for a commit given as "".
func (r Repo) Trees(ctx context.Context, commits, paths []string) ([]Tree, error) {
	everything := func(string) bool { return true }
	trees := make([]Tree, len(commits))
	for i, c := range commits {
		trees[i] = newTree()
		if c == "" {
			continue
		}
		var err error
		if trees[i], err = r.CommitTree(ctx, c, paths, everything); err != nil {
			return nil, err
		}
	}
	return trees, nil
}

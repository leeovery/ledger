package git

import "context"

// Sides are the two commits a merge joins, and where they parted.
type Sides struct {
	Ours   string // the commit the merge is made on: HEAD, or a merge commit's first parent
	Theirs string // the commit it joins
	Base   string // their merge base; "" where they share no commit
}

// MergeSides are the sides of the merge under way, and whether one is:
// HEAD, and the commit MergedCommit says it joins, as action names it.
func (r Repo) MergeSides(ctx context.Context, action string) (Sides, bool, error) {
	theirs, merging, err := r.MergedCommit(ctx, action)
	if err != nil || !merging {
		return Sides{}, false, err
	}
	ours, ok, err := r.Commit(ctx, "HEAD")
	if err != nil || !ok {
		return Sides{}, false, err
	}
	return r.sides(ctx, ours, theirs)
}

// ParentSides are the sides of commit, a merge of two commits: its first
// parent and its second; and whether it is such a merge. A commit of one
// parent, and a merge of more than two, has none.
func (r Repo) ParentSides(ctx context.Context, commit string) (Sides, bool, error) {
	if _, octopus, err := r.Commit(ctx, commit+"^3"); err != nil || octopus {
		return Sides{}, false, err
	}
	theirs, merge, err := r.Commit(ctx, commit+"^2")
	if err != nil || !merge {
		return Sides{}, false, err
	}
	ours, _, err := r.Commit(ctx, commit+"^1")
	if err != nil {
		return Sides{}, false, err
	}
	return r.sides(ctx, ours, theirs)
}

// sides are the sides of a merge of theirs into ours.
func (r Repo) sides(ctx context.Context, ours, theirs string) (Sides, bool, error) {
	base, _, err := r.MergeBase(ctx, ours, theirs)
	if err != nil {
		return Sides{}, false, err
	}
	return Sides{Ours: ours, Theirs: theirs, Base: base}, true, nil
}

// SideTrees are the files under paths, each from the repository's root,
// that s's base, ours and theirs hold, each read: base's empty where they
// share no commit.
func (r Repo) SideTrees(ctx context.Context, s Sides, paths []string) (base, ours, theirs Tree, err error) {
	everything := func(string) bool { return true }
	base = newTree()
	if s.Base != "" {
		if base, err = r.CommitTree(ctx, s.Base, paths, everything); err != nil {
			return Tree{}, Tree{}, Tree{}, err
		}
	}
	if ours, err = r.CommitTree(ctx, s.Ours, paths, everything); err != nil {
		return Tree{}, Tree{}, Tree{}, err
	}
	if theirs, err = r.CommitTree(ctx, s.Theirs, paths, everything); err != nil {
		return Tree{}, Tree{}, Tree{}, err
	}
	return base, ours, theirs, nil
}

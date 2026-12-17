package check

import (
	"context"
	"fmt"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// crossing is the problem with s, a merge whose two sides each changed
// the access files in .ledger/access since they parted, as access.Crossed
// says, requests aside, where an access file in v, the merge's view, is as
// one side holds it: no ledger access rotate has run in it (D529g4). Its sides are HEAD and the commit a merge under way joins:
// MERGE_HEAD, or, as git's pre-merge-commit hook runs, before git writes
// it, the commit c.ReflogAction names; and a merge commit's two parents.
// Only a record at format 7 or later, kept encrypted by v's settings, is
// held to it, as a rotate needs one. A rebase, a squash or a cherry-pick
// has one side, and passes. None where it finds nothing.
func (c Checker) crossing(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]Finding, error) {
	if v.format < settings.PeopleFormat || !v.p.Settings.Encrypt {
		return nil, nil
	}
	sides, merge, err := c.sidesOf(ctx, repo, v, s)
	if err != nil || !merge {
		return nil, err
	}
	base, ours, theirs, err := repo.SideTrees(ctx, sides, []string{access.Dir})
	if err != nil {
		return nil, err
	}
	held := make([]access.Files, 4)
	for i, t := range []access.Tree{base, ours, theirs, v.tree} {
		if held[i], err = access.FilesIn(t); err != nil {
			return nil, err
		}
	}
	if !access.Crossed(held[0], held[1], held[2]) {
		return nil, nil
	}
	unrotated := access.Unrotated(held[3], held[1], held[2])
	if len(unrotated) == 0 {
		return nil, nil
	}
	return []Finding{unrotatedMerge(unrotated, s)}, nil
}

// sidesOf are the sides of s, as crossing says, and whether it is a merge.
func (c Checker) sidesOf(ctx context.Context, repo git.Repo, v subjectView, s Subject) (git.Sides, bool, error) {
	if s.isCommit() {
		return repo.ParentSides(ctx, v.tip)
	}
	action := ""
	if s.merge {
		action = c.ReflogAction
	}
	return repo.MergeSides(ctx, action)
}

// unrotatedMerge is the problem with s, a merge whose sides both changed the
// access files in .ledger/access, whose access files of names are as one
// side holds them. A merge under way is mended by a rotate in it; a merge
// commit is undone, and made again with one.
func unrotatedMerge(names []string, s Subject) Finding {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = access.Dir + "/" + name
	}
	stands := "is as one side holds it"
	if len(paths) > 1 {
		stands = "are as one side holds them"
	}
	fix := "run ledger access rotate, which locks both sides' rings and a new project key for each of the people still on the project, then commit the merge"
	if s.isCommit() {
		fix = "undo the merge before it's pushed, keeping what isn't committed, with git reset --keep HEAD^; then merge again, run ledger access rotate in the merge, and commit it"
	}
	return Finding{
		Text: fmt.Sprintf("both sides of this merge changed the access files in %s since they parted, and %s %s, so no ledger access rotate has run in it: "+
			"without one, someone who has left, or whose access was taken away, can keep the newest project key, and someone given access on one side lacks the other side's; %s",
			access.Dir, record.AndList(paths), stands, fix),
	}
}

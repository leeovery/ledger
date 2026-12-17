package check

import (
	"context"
	"fmt"
	"io/fs"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// beforeFormat7Error is the one problem with a record at format 7 or later
// whose log holds lines from before format 7, which format 7 never writes:
// where they came from, as git tells it, and how to undo them.
type beforeFormat7Error struct {
	what, fix string
}

func (e *beforeFormat7Error) Error() string { return project.LogPath + ": " + e.what }

// Fix is how to undo what brought the lines in, and bring them in again
// once migrated.
func (e *beforeFormat7Error) Fix() string { return e.fix }

func (e *beforeFormat7Error) finding() Finding {
	return Finding{File: project.LogPath, Text: e.what + ": " + e.fix}
}

// WorkingBeforeFormat7 is the problem a check finds with the working tree
// of p where its log holds a line from before format 7, as the error a
// reader refuses the record with; nil where it holds none.
func (c Checker) WorkingBeforeFormat7(ctx context.Context, p project.Project) error {
	problem, err := c.beforeFormat7(ctx, p.Git(c.Git), p, p.WorkingTree(), WorkingTree())
	if err != nil || problem == nil {
		return err
	}
	return problem
}

// beforeFormat7 is the one problem with tree, what the subject s of p
// holds, opened, where p is at format 7 or later and its log holds a line
// from before format 7, wherever it sits, held or not; nil where it holds
// none, or where p is older, its lines its own.
func (c Checker) beforeFormat7(ctx context.Context, repo git.Repo, p project.Project, tree fs.FS, s Subject) (*beforeFormat7Error, error) {
	if p.Settings.Format < settings.PeopleFormat {
		return nil, nil
	}
	holds, err := holdsBeforeFormat7(tree, p.Rules().Kinds)
	if err != nil || !holds {
		return nil, err
	}
	if s.isCommit() {
		return &beforeFormat7Error{
			what: "holds lines from before format 7, brought in from a branch that hadn't migrated by a merge, a squash, a rebase or a cherry-pick",
			fix:  resetBefore("its branch"),
		}, nil
	}
	return c.cameInto(ctx, repo, p, s)
}

// holdsBeforeFormat7 reports whether the log in tree holds a line that only
// a log before format 7 writes, as migrate.BeforeFormat7 tells it. A line
// that doesn't parse, or stays sealed, is none it can tell.
func holdsBeforeFormat7(tree fs.FS, kinds record.Kinds) (bool, error) {
	log, err := read(tree, project.LogPath)
	if err != nil {
		return false, err
	}
	for _, text := range record.LineTexts(log.data) {
		if e, err := record.ParseLine([]byte(text), kinds); err == nil && migrate.BeforeFormat7(e) {
			return true, nil
		}
	}
	return false, nil
}

// cameInto is the problem with lines from before format 7 in the working
// tree or the index, the subject s of p, as what is under way says where
// they came from and how to undo them: a rebase, replaying this branch's
// commits from before the migration; HEAD not yet at format 7, the lines
// this branch's own; a merge, bringing them from the branch it joins; HEAD
// holding them, from a rebase or a cherry-pick since finished; or the
// working tree and the index alone holding them.
func (c Checker) cameInto(ctx context.Context, repo git.Repo, p project.Project, s Subject) (*beforeFormat7Error, error) {
	if rebasing, err := repo.Rebasing(ctx); err != nil || rebasing {
		return &beforeFormat7Error{
			what: "holds lines from before format 7, which the rebase under way replays from this branch's commits from before the migration",
			fix:  "undo it with git rebase --abort; then, where this branch hasn't migrated, run ledger migrate here and commit; and join the two by a merge, not a rebase",
		}, err
	}
	merging := s.merge
	if !merging {
		var err error
		if _, merging, err = repo.Commit(ctx, "MERGE_HEAD"); err != nil {
			return nil, err
		}
	}
	head, hasHead, err := repo.Commit(ctx, "HEAD")
	if err != nil || !hasHead {
		return onlyHere(), err
	}
	format, err := formatAt(ctx, repo, head)
	if err != nil {
		return nil, err
	}
	own := project.Older(format, settings.PeopleFormat)
	switch {
	case merging:
		ref, err := repo.MergedBranch(ctx, c.ReflogAction)
		if own {
			return ownMerge(format, ref), err
		}
		return mergedIn(ref), err
	case own:
		return ownLines(format, "put the record back as HEAD holds it, keeping every other change, with git restore --source=HEAD --staged --worktree -- "+
			project.Dir+" "+settings.File+"; then run ledger migrate here and commit, and bring in again whatever moved the record to format 7"), nil
	}
	held, err := headHolds(ctx, repo, c.Keys, p, head)
	if err != nil || held {
		return &beforeFormat7Error{
			what: "holds lines from before format 7, which this branch holds, brought in from a branch that hadn't migrated by a rebase, a pull with rebase or a cherry-pick",
			fix:  resetBefore("this branch"),
		}, err
	}
	return onlyHere(), nil
}

// ownLines is the problem with lines from before format 7 that are this
// branch's own, HEAD being at format, older than 7, undone as fix says.
func ownLines(format int, fix string) *beforeFormat7Error {
	return &beforeFormat7Error{what: fmt.Sprintf("holds lines from before format 7, this branch's own, as HEAD is at format %d, not yet migrated", format), fix: fix}
}

// ownMerge is the problem with this branch's own lines from before format
// 7, HEAD being at format, which a merge under way of a branch that
// migrated, ref, by its full ref where git says which for sure, else "",
// moves to format 7: the merge is undone, this branch migrates, and the
// other is merged again.
func ownMerge(format int, ref string) *beforeFormat7Error {
	other := "the other branch"
	if name, ok := branchName(ref); ok {
		other = name
	}
	return ownLines(format, "undo the merge with git merge --abort; then run ledger migrate here and commit, and merge "+other+" again")
}

// mergedIn is the problem with lines from before format 7 that a merge
// under way brings in from the branch it joins, ref, by its full ref where
// git says which for sure, else "".
func mergedIn(ref string) *beforeFormat7Error {
	from, migrate := "a branch that hadn't migrated", "run ledger migrate on the branch they came from and commit"
	if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		from, migrate = name+", a branch that hadn't migrated", "run ledger migrate on "+name+" and commit"
	} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
		from, migrate = name+", a branch that hadn't migrated", "check out a local branch of "+name+", run ledger migrate on it and commit"
	}
	return &beforeFormat7Error{
		what: "holds lines from before format 7, which came in from " + from,
		fix:  "undo the merge with git merge --abort; then " + migrate + ", and merge it again",
	}
}

// onlyHere is the problem with lines from before format 7 that the working
// tree or the index alone holds, brought in by a squash, a stash or a
// checkout: the log goes back to HEAD's, leaving every other change, and
// any entry meant to be kept comes back once migrated.
func onlyHere() *beforeFormat7Error {
	return &beforeFormat7Error{
		what: "holds lines from before format 7, from the branch or stash they came from, which hadn't migrated, by a squash, a stash or a checkout",
		fix: "put the log back as HEAD holds it, keeping every other change, with git checkout HEAD -- " + project.LogPath +
			"; then add again any entry meant to be kept, once migrated: run ledger migrate on its branch, commit and merge it, or add it again with ledger add",
	}
}

// resetBefore is how lines from before format 7 that what, a branch, holds
// are undone: it goes back to the commit before they came in, as git
// reflog shows it, keeping what isn't committed, and the branch they came
// from migrates and joins by a merge, as a rebase or a cherry-pick replays
// its commits from before the migration again.
func resetBefore(what string) string {
	return "reset " + what + " to the commit before they came in, which git reflog shows, with git reset --keep COMMIT; " +
		"then, where the branch they came from hasn't migrated, which after a rebase is this one, run ledger migrate on it and commit; " +
		"and join the two by a merge, not a rebase or a cherry-pick"
}

// headHolds reports whether head, HEAD's commit, holds a line from before
// format 7 in its log, opened with keys as p opens it.
func headHolds(ctx context.Context, repo git.Repo, keys project.Opener, p project.Project, head string) (bool, error) {
	t, err := repo.CommitTree(ctx, head, []string{project.LogPath}, everything)
	if err != nil {
		return false, err
	}
	opened, _, err := p.Opened(ctx, keys, head, t)
	if err != nil {
		return false, err
	}
	return holdsBeforeFormat7(opened, p.Rules().Kinds)
}

// branchName is the branch ref, a full ref, by its short name, and whether
// ref names a branch.
func branchName(ref string) (string, bool) {
	for _, under := range []string{"refs/heads/", "refs/remotes/"} {
		if name, ok := strings.CutPrefix(ref, under); ok {
			return name, true
		}
	}
	return "", false
}

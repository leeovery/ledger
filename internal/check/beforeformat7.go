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
// none, or where p is before format 7, its lines its own.
func (c Checker) beforeFormat7(ctx context.Context, repo git.Repo, p project.Project, tree fs.FS, s Subject) (*beforeFormat7Error, error) {
	if beforePeople(p.Settings.Format) {
		return nil, nil
	}
	holds, err := holdsBeforeFormat7(tree)
	if err != nil || !holds {
		return nil, err
	}
	if s.isCommit() {
		return committedBefore(ctx, repo, s.rev)
	}
	return c.cameInto(ctx, repo, p, s)
}

// committedBefore is the problem with lines from before format 7 that the
// commit rev names holds, as a push checks it: where it is a merge, as
// mergedAt says, as a check of its branch's working tree says it; else
// what brought them in, undone as resetBefore says; each once its branch
// is checked out.
func committedBefore(ctx context.Context, repo git.Repo, rev string) (*beforeFormat7Error, error) {
	const checkOut = "check out its branch, then "
	id, _, err := repo.Commit(ctx, rev)
	if err != nil {
		return nil, err
	}
	merged, err := mergedAt(ctx, repo, id)
	if err != nil {
		return nil, err
	}
	if merged != nil {
		merged.fix = checkOut + merged.fix
		return merged, nil
	}
	return &beforeFormat7Error{
		what: "holds lines from before format 7, brought in from a branch that hadn't migrated by a merge, a squash, a rebase or a cherry-pick",
		fix:  checkOut + resetBefore,
	}, nil
}

// beforePeople reports whether format, a record's, is before format 7, so
// the lines only a log before format 7 writes are its own: 0, where no
// settings name one, is not.
func beforePeople(format int) bool { return project.Older(format, settings.PeopleFormat) }

// holdsBeforeFormat7 reports whether the log in tree holds a line that only
// a log before format 7 writes, as migrate.BeforeFormat7 tells it, read as
// the migration reads it. A line that doesn't parse, or stays sealed, is
// none it can tell.
func holdsBeforeFormat7(tree fs.FS) (bool, error) {
	log, err := read(tree, project.LogPath)
	if err != nil {
		return false, err
	}
	for _, text := range record.LineTexts(log.data) {
		if e, err := record.ParseLine([]byte(text), record.DefaultKinds()); err == nil && migrate.BeforeFormat7(e) {
			return true, nil
		}
	}
	return false, nil
}

// rebasedInConflict is the one problem with lines from before format 7 that
// a rebase under way, stopped on a conflict, replayed into tree, the
// working tree: git rebase --abort undoes both, where resolving the
// conflict would only carry the rebase on. It is nil where no rebase is
// under way, or tree holds no such line, or is at a format before 7.
func rebasedInConflict(ctx context.Context, repo git.Repo, tree fs.FS) (*beforeFormat7Error, error) {
	rebasing, err := repo.Rebasing(ctx)
	if err != nil || !rebasing {
		return nil, err
	}
	if format, _ := project.FormatIn(tree); beforePeople(format) {
		return nil, nil
	}
	holds, err := holdsBeforeFormat7(tree)
	if err != nil || !holds {
		return nil, err
	}
	return rebaseUnderWay(), nil
}

// cameInto is the problem with lines from before format 7 in the working
// tree or the index, the subject s of p, as what is under way says where
// they came from and how to undo them, setting work aside and never
// discarding it: a rebase, replaying this branch's commits from before the
// migration; a merge, bringing them from the branch it joins, or into this
// branch, not yet migrated; HEAD before format 7, the lines its own; HEAD
// holding them, as heldAt says; or the working tree and the index alone
// holding them.
func (c Checker) cameInto(ctx context.Context, repo git.Repo, p project.Project, s Subject) (*beforeFormat7Error, error) {
	rebasing, err := repo.Rebasing(ctx)
	if err != nil {
		return nil, err
	}
	if rebasing {
		return rebaseUnderWay(), nil
	}
	merging := s.merge
	if !merging {
		if _, merging, err = repo.Commit(ctx, "MERGE_HEAD"); err != nil {
			return nil, err
		}
	}
	head, hasHead, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return nil, err
	}
	if !hasHead {
		return onlyHere(), nil
	}
	format, err := formatAt(ctx, repo, head)
	if err != nil {
		return nil, err
	}
	if merging {
		return c.mergeUnderWay(ctx, repo, format)
	}
	if beforePeople(format) {
		return ownLines(format, "set everything aside, so nothing is lost, with git stash push --include-untracked -m \"ledger: brought in before this branch migrated\"; "+
			"then run ledger migrate here and commit; then bring it all back with git stash pop, resolving any conflict; "+
			"then run ledger check, which says how to set aside the lines from before format 7 that the log, merged as a union, brings back beside their migrated copies"), nil
	}
	held, err := headHolds(ctx, repo, c.Keys, p, head)
	if err != nil {
		return nil, err
	}
	if held {
		return heldAt(ctx, repo, head)
	}
	return onlyHere(), nil
}

// heldAt is the problem with lines from before format 7 that HEAD, at head,
// holds: where head is a merge, as mergedAt says; otherwise a rebase or a
// cherry-pick since finished brought them, or such a merge further back,
// undone as resetBefore says.
func heldAt(ctx context.Context, repo git.Repo, head string) (*beforeFormat7Error, error) {
	merged, err := mergedAt(ctx, repo, head)
	if err != nil || merged != nil {
		return merged, err
	}
	return &beforeFormat7Error{
		what: "holds lines from before format 7, which this branch holds, brought in from a branch that hadn't migrated by a rebase, a pull with rebase, a cherry-pick, " +
			"or a merge made without Ledger's hooks",
		fix: resetBefore,
	}, nil
}

// mergedAt is the problem with lines from before format 7 that commit
// holds where it is a merge: one made without Ledger's hooks, as they
// refuse such a merge, undone as hooklessMerge says; nil where commit is no
// merge.
func mergedAt(ctx context.Context, repo git.Repo, commit string) (*beforeFormat7Error, error) {
	joined, merge, err := repo.Commit(ctx, commit+"^2")
	if err != nil || !merge {
		return nil, err
	}
	format, err := formatAt(ctx, repo, commit+"^1")
	if err != nil {
		return nil, err
	}
	ref, err := repo.BranchAt(ctx, joined)
	if err != nil {
		return nil, err
	}
	return hooklessMerge(format, ref), nil
}

// mergeUnderWay is the problem with lines from before format 7 that a merge
// under way brings in, HEAD being at format: this branch's own, where HEAD
// is before format 7, or else the branch the merge joins'.
func (c Checker) mergeUnderWay(ctx context.Context, repo git.Repo, format int) (*beforeFormat7Error, error) {
	ref, err := repo.MergedBranch(ctx, c.ReflogAction)
	if err != nil {
		return nil, err
	}
	if beforePeople(format) {
		return ownMerge(format, ref), nil
	}
	return mergedIn(ref), nil
}

// rebaseUnderWay is the problem with lines from before format 7 that a
// rebase under way replays from this branch's commits from before the
// migration.
func rebaseUnderWay() *beforeFormat7Error {
	return &beforeFormat7Error{
		what: "holds lines from before format 7, which the rebase under way replays from this branch's commits from before the migration",
		fix:  "undo it with git rebase --abort; then, where this branch hasn't migrated, run ledger migrate here and commit; and join the two by a merge, not a rebase",
	}
}

// ownLines is the problem with lines from before format 7 that are this
// branch's own, HEAD being at format, before 7, undone as fix says.
func ownLines(format int, fix string) *beforeFormat7Error {
	return &beforeFormat7Error{what: fmt.Sprintf("holds lines from before format 7, this branch's own, as HEAD is at format %d, not yet migrated", format), fix: fix}
}

// ownMerge is the problem with this branch's own lines from before format
// 7, HEAD being at format, which a merge under way of a branch that
// migrated, ref, by its full ref where git says which for sure, else "",
// moves to format 7: the merge is undone, this branch migrates, and the
// other is merged again.
func ownMerge(format int, ref string) *beforeFormat7Error {
	return ownLines(format, "undo the merge with git merge --abort; then run ledger migrate here and commit, and merge "+otherBranch(ref)+" again")
}

// mergedIn is the problem with lines from before format 7 that a merge
// under way brings in from the branch it joins, ref, by its full ref where
// git says which for sure, else "".
func mergedIn(ref string) *beforeFormat7Error {
	from, migrate := unmigrated(ref)
	return &beforeFormat7Error{
		what: "holds lines from before format 7, which came in from " + from,
		fix:  "undo the merge with git merge --abort; then " + migrate + ", and merge it again",
	}
}

// hooklessMerge is the problem with lines from before format 7 that HEAD,
// a merge made without Ledger's hooks, as git merge --no-verify makes one,
// holds: this branch's own, where it was at format, its first parent's,
// before 7, when it joined ref, which had migrated; else those of ref, the
// branch it joined, which hadn't. ref is by its full ref where git says
// which for sure, else "". The merge is undone by a reset to before it,
// which the fix gives only for a merge not yet pushed; then the side that
// hadn't migrated migrates, and the two merge again.
func hooklessMerge(format int, ref string) *beforeFormat7Error {
	const undo = "where the merge isn't pushed yet, undo it, keeping what isn't committed, with git reset --keep HEAD^; then "
	if beforePeople(format) {
		return &beforeFormat7Error{
			what: fmt.Sprintf("holds lines from before format 7, this branch's own, as it was at format %d, not yet migrated, when a merge made without Ledger's hooks joined %s, which had migrated",
				format, otherBranch(ref)),
			fix: undo + "run ledger migrate here and commit, and merge " + otherBranch(ref) + " again",
		}
	}
	from, migrate := unmigrated(ref)
	return &beforeFormat7Error{
		what: "holds lines from before format 7, which came in from " + from + ", by a merge made without Ledger's hooks",
		fix:  undo + migrate + ", and merge it again",
	}
}

// otherBranch is the branch a merge joins, ref, as a fix names it: by its
// short name where git says which for sure, else "the other branch".
func otherBranch(ref string) string {
	if name, ok := branchName(ref); ok {
		return name
	}
	return "the other branch"
}

// unmigrated is where lines from before format 7 came from, ref, the
// branch a merge joins, by its full ref where git says which for sure,
// else "": a branch that hadn't migrated; and how it migrates, a remote
// branch on a local branch of it.
func unmigrated(ref string) (from, migrate string) {
	name, ok := branchName(ref)
	switch {
	case !ok:
		return "a branch that hadn't migrated", "run ledger migrate on the branch they came from and commit"
	case strings.HasPrefix(ref, "refs/remotes/"):
		return name + ", a branch that hadn't migrated", "check out a local branch of " + name + ", run ledger migrate on it and commit"
	}
	return name + ", a branch that hadn't migrated", "run ledger migrate on " + name + " and commit"
}

// onlyHere is the problem with lines from before format 7 that the working
// tree or the index alone holds, brought in by a squash, a stash or a
// checkout: the log's changes are set aside in a stash, putting it back as
// HEAD holds it and leaving every other change, and any entry meant to be
// kept is added again from what that stash holds.
func onlyHere() *beforeFormat7Error {
	return &beforeFormat7Error{
		what: "holds lines from before format 7, from the branch or stash they came from, which hadn't migrated, by a squash, a stash or a checkout",
		fix: "set the log's changes aside, putting it back as HEAD holds it and keeping every other change, with git stash push -m \"ledger: lines from before format 7\" -- " +
			project.LogPath + "; then add again with ledger add each entry meant to be kept, from what that stash holds, which git stash show -p shows",
	}
}

// resetBefore is how lines from before format 7 that a branch, checked out,
// holds are undone: back to the commit before what brought them in began,
// as git reflog shows it, keeping what isn't committed. A rebase's
// (start) moves HEAD to the branch it replays onto, so the commit before it
// is the one on the line below. The branch that hadn't migrated migrates,
// and the two join by a merge, as a rebase or a cherry-pick replays its
// commits from before the migration again.
const resetBefore = "find in git reflog the entry that began bringing them in: the (start) of a rebase or a pull with rebase, " +
	"or else the first cherry-pick, merge or commit that brought them; " +
	"reset to the commit on the line just below that entry, keeping what isn't committed, with git reset --keep COMMIT; " +
	"then, where the branch they came from hasn't migrated, which after a rebase, or a merge into a branch that hadn't, is this one, run ledger migrate on it and commit; " +
	"and join the two by a merge, not a rebase or a cherry-pick"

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
	return holdsBeforeFormat7(opened)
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

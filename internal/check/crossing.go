package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// crossing is the problem with s where it is a merge whose access judgeMerge
// refuses (D3vqfn). Its sides are HEAD and the commits a merge under way
// joins: MERGE_HEAD's, or, as git's pre-merge-commit hook runs, before git
// writes it, those c.ReflogAction names; and a merge commit's parents. Only
// a record held to it, as heldToRotate says, by v's settings, is judged. A
// rebase, a squash or a cherry-pick has one side, and passes. A commit
// pre-push checks it leaves to UnrotatedSent, which judges every merge the
// push sends, once. None where it finds nothing.
func (c Checker) crossing(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]Finding, error) {
	if (c.ByHook && s.isCommit()) || !heldToRotate(v.format, v.p.Settings.Encrypt) {
		return nil, nil
	}
	sides, merge, err := c.sidesOf(ctx, repo, v, s)
	if err != nil || !merge {
		return nil, err
	}
	fault, found, err := judgeMerge(ctx, repo, sides, v.tree)
	if err != nil || !found {
		return nil, err
	}
	fix := fault.fix
	if s.isCommit() {
		if fix, err = undoChecked(ctx, repo, v.tip, fault); err != nil {
			return nil, err
		}
	}
	return []Finding{{Text: fault.why + "; " + fix}}, nil
}

// heldToRotate reports whether a record at format, kept encrypted where
// encrypt, is held to the rule judgeMerge keeps: from format 7, whose
// access files are named by person, and only kept encrypted, as a rotate
// needs a ring.
func heldToRotate(format int, encrypt bool) bool {
	return format >= settings.PeopleFormat && encrypt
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

// UnrotatedSent is the first of the merge commits a push sends, as
// git.MergesSent finds them, whose access judgeMerge refuses, each judged
// by its own settings, with how to undo it on s's ref: so a merge made past
// the hooks is caught with commits on top of it, before the remote holds
// it. False where none is refused.
func UnrotatedSent(ctx context.Context, repo git.Repo, s Sent) (Finding, bool, error) {
	merges, err := repo.MergesSent(ctx, s.Tip, s.Held, s.Remote)
	if err != nil {
		return Finding{}, false, err
	}
	for _, merge := range merges {
		fault, found, err := judgeMergeCommit(ctx, repo, merge)
		if err != nil {
			return Finding{}, false, err
		}
		if found {
			fix, err := undoSent(ctx, repo, merge, s, fault)
			return Finding{Text: fault.why + "; " + fix}, err == nil, err
		}
	}
	return Finding{}, false, nil
}

// judgeMergeCommit is what judgeMerge finds of merge, a merge commit, where
// its own settings hold it to the rule, as heldToRotate says.
func judgeMergeCommit(ctx context.Context, repo git.Repo, merge string) (mergeFault, bool, error) {
	trees, err := repo.Trees(ctx, []string{merge}, []string{settings.File, access.Dir})
	if err != nil {
		return mergeFault{}, false, err
	}
	text, err := fs.ReadFile(trees[0], settings.File)
	if errors.Is(err, fs.ErrNotExist) {
		return mergeFault{}, false, nil
	}
	if err != nil {
		return mergeFault{}, false, err
	}
	format, _ := settings.FormatOf(text)
	encrypt, _, err := settings.EncryptOf(text)
	if err != nil || !heldToRotate(format, encrypt) {
		return mergeFault{}, false, err
	}
	sides, _, err := repo.ParentSides(ctx, merge)
	if err != nil {
		return mergeFault{}, false, err
	}
	return judgeMerge(ctx, repo, sides, trees[0])
}

// mergeFault is what is wrong with a merge's access, and how it is mended.
type mergeFault struct {
	why   string // what is wrong
	fix   string // the fix while the merge is under way
	again string // how it is made again, once the merge commit holding it is undone
}

// judgeMerge is what is wrong with merged, what a merge of the sides s
// holds, and whether anything is. A merge whose two sides each changed the
// access files since they parted, requests aside, as access.Crossed says,
// ends with ledger access rotate run in it, which writes each afresh, so
// an access file as either side holds it means none has run. A merge of
// three or more commits is refused where any of them changed an access
// file, as a rotate locks two sides' rings: they merge one at a time.
func judgeMerge(ctx context.Context, repo git.Repo, s git.Sides, merged access.Tree) (mergeFault, bool, error) {
	trees, err := repo.Trees(ctx, append([]string{s.Base}, s.Commits()...), []string{access.Dir})
	if err != nil {
		return mergeFault{}, false, err
	}
	held := make([]access.Files, len(trees))
	for i, t := range trees {
		if held[i], err = access.FilesIn(t); err != nil {
			return mergeFault{}, false, err
		}
	}
	base, joined := held[0], held[1:]
	if len(joined) > 2 {
		changed := slices.ContainsFunc(joined, func(side access.Files) bool { return access.Changed(base, side) })
		return manyJoined(len(joined)), changed, nil
	}
	if !access.Crossed(base, joined[0], joined[1]) {
		return mergeFault{}, false, nil
	}
	files, err := access.FilesIn(merged)
	if err != nil {
		return mergeFault{}, false, err
	}
	unrotated := access.Unrotated(files, joined[0], joined[1])
	return unrotatedMerge(unrotated), len(unrotated) > 0, nil
}

// unrotatedMerge is the fault of a merge whose sides both changed the
// access files, whose access files of names are as one side holds them.
func unrotatedMerge(names []string) mergeFault {
	paths := make([]string, len(names))
	for i, name := range names {
		paths[i] = access.Dir + "/" + name
	}
	stands := "is as one side holds it"
	if len(paths) > 1 {
		stands = "are as one side holds them"
	}
	return mergeFault{
		why: fmt.Sprintf("both sides of this merge changed the access files in %s since they parted, and %s %s, so no ledger access rotate has run in it: "+
			"without one, someone who has left, or whose access was taken away, can keep the newest project key, and someone given access on one side lacks the other side's",
			access.Dir, record.AndList(paths), stands),
		fix:   "run ledger access rotate, which locks both sides' rings and a new project key for each of the people still on the project, then commit the merge",
		again: "merge again, run ledger access rotate in the merge, and commit it",
	}
}

// manyJoined is the fault of a merge of joined commits, three or more,
// one of which changed the access files.
func manyJoined(joined int) mergeFault {
	return mergeFault{
		why: fmt.Sprintf("this merge joins %d commits, and the access files in %s changed on at least one since they parted: "+
			"a rotate locks the rings of a merge's two sides, never more, so such a merge can leave someone who has left the newest project key, or a ring short of a side's key",
			joined, access.Dir),
		fix:   "undo it with git merge --abort, then merge one branch at a time, running ledger access rotate in each merge whose sides both changed the access files",
		again: "merge one branch at a time, running ledger access rotate in each merge whose sides both changed the access files",
	}
}

// undoChecked is how to undo merge, the merge commit ledger check
// --commit judged, before it's pushed, and make it again, as fault says.
// HEAD's branch holds it where it is HEAD, or HEAD holds it.
func undoChecked(ctx context.Context, repo git.Repo, merge string, fault mergeFault) (string, error) {
	head, _, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return "", err
	}
	onIt := merge == head
	if !onIt && head != "" {
		if onIt, err = repo.IsAncestor(ctx, merge, head); err != nil {
			return "", err
		}
	}
	return undoMerge(merge, "", onIt, merge == head, fault.again), nil
}

// undoSent is how to undo merge, a merge commit s sends, before it's
// pushed, on s's branch, and make it again, as fault says.
func undoSent(ctx context.Context, repo git.Repo, merge string, s Sent, fault mergeFault) (string, error) {
	checkedOut, err := repo.CheckedOut(ctx)
	if err != nil {
		return "", err
	}
	branch, _ := strings.CutPrefix(s.Ref, "refs/heads/")
	if branch == s.Ref {
		branch = ""
	}
	return undoMerge(merge, branch, checkedOut == s.Ref, merge == s.Tip, fault.again), nil
}

// undoMerge is how to undo merge, a merge commit, on branch, by its name,
// "" where unknown, before it's pushed, then make it again as again says:
// a reset to before it, keeping what isn't committed, on the branch, which
// is checked out first unless onIt says it is. Where the merge is the
// branch's last commit, last, and checked out, the reset names HEAD^;
// otherwise the merge itself, undoing any commits after it too unless it
// is the last.
func undoMerge(merge, branch string, onIt, last bool, again string) string {
	var first string
	switch {
	case onIt:
	case branch == "":
		first = "check out the branch that holds it; then "
	default:
		first = "check out " + branch + "; then "
	}
	reset := "git reset --keep " + merge + "^"
	switch {
	case onIt && last:
		reset = "git reset --keep HEAD^"
	case !last:
		reset += ", which undoes any commits made after it too"
	}
	return first + "undo the merge before it's pushed, keeping what isn't committed, with " + reset + "; then " + again
}

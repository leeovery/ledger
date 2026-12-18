package check

import (
	"cmp"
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
// a record held to it, as access.Rotates says, by v's settings, is judged. A
// rebase, a squash or a cherry-pick has one side, and passes. A commit
// pre-push checks it leaves to UnrotatedSent, which judges every merge the
// push sends, once. None where it finds nothing.
func (c Checker) crossing(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]Finding, error) {
	held := v.p.Settings
	held.Format = v.format
	if (c.ByHook && s.isCommit()) || !access.Rotates(held) {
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
	switch {
	case s.isCommit() && c.Hosted:
		fix = mendHosted
	case s.isCommit():
		if fix, err = undoChecked(ctx, repo, v.tip, fault); err != nil {
			return nil, err
		}
	}
	return []Finding{{Text: fault.why + "; " + fix}}, nil
}

// mendHosted is how to mend a merge a host refuses, as GitHub's check of a
// pull request, at the merge GitHub makes of it, or of a push to the
// default branch: no one can undo the merge it checks, so the pull
// request's branch takes the default branch in on a machine with the
// hooks, rotated, or the default branch is rotated where the merge landed.
const mendHosted = "on a machine with Ledger's hooks, merge the default branch into the pull request's branch, run ledger access rotate in the merge, commit it, " +
	"and push the branch; where the merge is on the default branch already, run ledger access rotate there, commit it, and push"

// settingsIn are the format and encrypt settings text, a .ledger.toml,
// gives, each read alone, judging no other: all a merge's access is judged
// by, as access.Rotates says. Text that doesn't read, as in conflict, gives
// neither.
func settingsIn(text []byte) settings.Settings {
	format, _ := settings.FormatOf(text)
	encrypt, _, err := settings.EncryptOf(text)
	return settings.Settings{Format: format, Encrypt: encrypt && err == nil}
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

// octopus is the problem with s, the index or the working tree, v its view,
// where it is a merge of more than one branch at once, as git's octopus
// merge makes, and whether it is one: the lineage keeps one merged
// branch's lines, so a line only another held could change or go unseen,
// and Ledger supports none. Where one of them changed the access files, it
// is the problem crossing finds, which says so too. None where s is no
// such merge, or a commit, which pre-push judges by the default branch
// alone. MERGE_HEAD is asked of git first, as the lineage asks it, so a
// check with no merge under way asks git nothing more.
func (c Checker) octopus(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]Finding, bool, error) {
	if s.isCommit() || v.tip == "" {
		return nil, false, nil
	}
	if !s.merge {
		_, merging, err := repo.Commit(ctx, "MERGE_HEAD")
		if err != nil || !merging {
			return nil, false, err
		}
	}
	sides, merge, err := c.sidesOf(ctx, repo, v, s)
	if err != nil || !merge || len(sides.Others) == 0 {
		return nil, false, err
	}
	crossed, err := c.crossing(ctx, repo, v, s)
	if err != nil || len(crossed) > 0 {
		return crossed, true, err
	}
	return []Finding{{Text: fmt.Sprintf("this merge joins %d commits, and Ledger's check follows a merge's two sides, never more, so a line only another side holds "+
		"could change unseen; undo it with git merge --abort, then merge one branch at a time", len(sides.Commits()))}}, true, nil
}

// madeOf are the commits whose history is the subject s's own, v its view:
// a commit itself; or HEAD, the tip, and the commits a merge under way
// joins, as crossing finds them.
func (c Checker) madeOf(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]string, error) {
	if s.isCommit() {
		return []string{v.tip}, nil
	}
	sides, merge, err := c.sidesOf(ctx, repo, v, s)
	if err != nil || !merge {
		return []string{v.tip}, err
	}
	return sides.Commits(), nil
}

// UnrotatedSent is the first of the merge commits a push sends, as
// git.MergesSent finds them, whose access judgeMerge refuses, each judged
// by its own settings, with how to undo it on s's ref: so a merge made past
// the hooks is caught with commits on top of it, before the remote holds
// it. False where none is refused.
func UnrotatedSent(ctx context.Context, repo git.Repo, s Sent) (Finding, bool, error) {
	merges, err := repo.MergesSent(ctx, s.Tip, s.Held)
	if err != nil {
		return Finding{}, false, err
	}
	merge, fault, found, err := firstUnrotated(ctx, repo, merges)
	if !found {
		return Finding{}, false, err
	}
	fix, err := undoSent(ctx, repo, merge, s, fault)
	return Finding{Text: fault.why + "; " + fix}, err == nil, err
}

// firstUnrotated is the first of merges, merge commits in order, whose
// access judgeMergeCommit refuses, with what it found, and whether there
// is one.
func firstUnrotated(ctx context.Context, repo git.Repo, merges []string) (string, mergeFault, bool, error) {
	for _, merge := range merges {
		fault, found, err := judgeMergeCommit(ctx, repo, merge)
		if err != nil || found {
			return merge, fault, found, err
		}
	}
	return "", mergeFault{}, false, nil
}

// judgeMergeCommit is what judgeMerge finds of merge, a merge commit, where
// its own settings hold it to the rule, as access.Rotates says.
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
	if !access.Rotates(settingsIn(text)) {
		return mergeFault{}, false, nil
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
		fix:   "run ledger access rotate, which locks both sides' rings and a new project key for each of the people still on the project, and each service still listed, then commit the merge",
		again: "merge again, run ledger access rotate in the merge, and commit it",
	}
}

// manyJoined is the fault of a merge of joined commits, three or more,
// one of which changed the access files, as access.ManyJoined refuses it.
func manyJoined(joined int) mergeFault {
	many := access.ManyJoined(joined)
	return mergeFault{why: many.Why, fix: many.Fix, again: access.OneAtATime}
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
	at := undoing{onIt: onIt}
	if onIt {
		at.tip = head
	}
	return at.fix(merge, fault.again), nil
}

// undoSent is how to undo merge, a merge commit s sends, before it's
// pushed, on s's branch, and make it again, as fault says.
func undoSent(ctx context.Context, repo git.Repo, merge string, s Sent, fault mergeFault) (string, error) {
	checkedOut, err := repo.CheckedOut(ctx)
	if err != nil {
		return "", err
	}
	at := undoing{onIt: checkedOut == s.Ref}
	if branch, ok := strings.CutPrefix(s.Ref, "refs/heads/"); ok {
		at.branch, at.tip = branch, s.Tip
	}
	at.tag, _ = strings.CutPrefix(s.Ref, "refs/tags/")
	if at.tag == s.Ref {
		at.tag = ""
	}
	return at.fix(merge, fault.again), nil
}

// undoing is where a merge commit to undo stands: on branch, by its name,
// "" where unknown; checked out, where onIt; under tip, the branch's last
// commit, the merge itself where nothing follows it, "" where unknown; and
// at tag, a tag pushed at it, where one is.
type undoing struct {
	branch, tip, tag string
	onIt             bool
}

// fix is how to undo merge before it's pushed, then make it again as again
// says: on the branch, checked out first unless it is, a reset to before
// the merge, keeping what isn't committed, which takes the commits after
// it off the branch too, to be picked again onto the new merge; and the
// tag moved to the new merge. A reset names HEAD^ only where the merge is
// HEAD. Each revision holding ^ is quoted, as zsh's extended globs read ^.
func (u undoing) fix(merge, again string) string {
	var b strings.Builder
	if !u.onIt {
		b.WriteString("check out " + cmp.Or(u.branch, "the branch that holds it") + "; then ")
	}
	last := u.tip == merge
	reset := "'" + merge + "^'"
	if u.onIt && last {
		reset = "'HEAD^'"
	}
	b.WriteString("undo the merge before it's pushed, keeping what isn't committed, with git reset --keep " + reset)
	switch {
	case last:
	case u.tip == "":
		b.WriteString(", which takes any commits after it off the branch too, so note its last commit first")
	default:
		b.WriteString(", which takes the commits after it, up to " + u.tip + ", off the branch too")
	}
	b.WriteString("; then " + again)
	switch {
	case last:
	case u.tip == "":
		b.WriteString("; then put the commits after it back with git cherry-pick " + merge + "..LAST, LAST being the commit you noted")
	default:
		b.WriteString("; then put the commits after it back with git cherry-pick " + merge + ".." + u.tip)
	}
	if u.tag != "" {
		b.WriteString("; then move the tag " + u.tag + " to the new merge with git tag -f " + u.tag + ", or delete it with git tag -d " + u.tag)
	}
	return b.String()
}

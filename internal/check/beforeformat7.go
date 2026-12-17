package check

import (
	"context"
	"strings"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// addsBeforeFormat7 reports whether the subject adds a line of the log
// from before format 7, as its shape tells (record.Entry.BeforeFormat7),
// as adds says. Format 7 writes none, so such a line came in from a branch
// that never migrated, by a merge, a squash or a rebase, as union merging
// the log keeps its lines as that branch holds them. Every other problem
// such a line makes is that one. A line that doesn't parse is none it can
// tell, and its check says why.
func (v subjectView) addsBeforeFormat7() (bool, error) {
	log, err := read(v.tree, project.LogPath)
	if err != nil {
		return false, err
	}
	kinds := v.p.Rules().Kinds
	for i, text := range record.LineTexts(log.data) {
		e, err := record.ParseLine([]byte(text), kinds)
		if err != nil || !e.BeforeFormat7() {
			continue
		}
		if adds, err := v.adds(i+1, text); adds || err != nil {
			return adds, err
		}
	}
	return false, nil
}

// beforeFormat7 is the one problem with a subject that adds lines of the
// log from before format 7, found by addsBeforeFormat7: they came in from
// a branch that never migrated, ref, by its full ref, where git says which
// for sure, else "". The merge, squash or rebase is undone, the branch
// migrated, and brought in again by a merge where it was made before the
// migration, as a rebase replays its commits from before it.
func beforeFormat7(ref string) Finding {
	branch, migrate := "a branch that hadn't migrated", "run ledger migrate on that branch and commit"
	if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		branch, migrate = name+", a branch that hadn't migrated", "run ledger migrate on "+name+" and commit"
	} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"); ok {
		branch, migrate = name+", a branch that hadn't migrated", "check out a local branch of "+name+", run ledger migrate on it and commit"
	}
	return Finding{File: project.LogPath, Text: "holds lines from before format 7, which came in from " + branch + ", through a merge, squash or rebase: " +
		"undo it, with git merge --abort, git rebase --abort, or git reset --hard ORIG_HEAD after a squash; then " + migrate +
		", and bring the branch in again by a merge, not a rebase, where it was made before the migration"}
}

// mergedBranch is the branch a merge under way joins, for the subject s,
// where git says which for sure, by its full ref; "" where it doesn't, and
// for a commit, which is no merge under way. action is GIT_REFLOG_ACTION,
// as git sets it for its hooks.
func mergedBranch(ctx context.Context, rd *reader, s Subject, action string) (string, error) {
	if s.isCommit() {
		return "", nil
	}
	return rd.repo.MergedBranch(ctx, action)
}

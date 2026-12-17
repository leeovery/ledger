package check

import "testing"

func TestTheFindingOfLinesFromBeforeFormat7NamesTheBranchGitSaysForSure(t *testing.T) {
	const undo = "undo it, with git merge --abort, git rebase --abort, or git reset --hard ORIG_HEAD after a squash; then "
	tests := []struct {
		name, ref, want string
	}{
		{"a local branch", "refs/heads/feat", "holds lines from before format 7, which came in from feat, a branch that hadn't migrated, through a merge, squash or rebase: " +
			undo + "run ledger migrate on feat and commit, and bring the branch in again by a merge, not a rebase, where it was made before the migration"},
		{"a remote branch", "refs/remotes/origin/feat", "holds lines from before format 7, which came in from origin/feat, a branch that hadn't migrated, through a merge, squash or rebase: " +
			undo + "check out a local branch of origin/feat, run ledger migrate on it and commit, and bring the branch in again by a merge, not a rebase, where it was made before the migration"},
		{"none for sure", "", "holds lines from before format 7, which came in from a branch that hadn't migrated, through a merge, squash or rebase: " +
			undo + "run ledger migrate on that branch and commit, and bring the branch in again by a merge, not a rebase, where it was made before the migration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := beforeFormat7(tt.ref); got.File != ".ledger/record.jsonl" || got.Line != 0 || got.Text != tt.want {
				t.Errorf("beforeFormat7(%q) = %+v, want the log, whole: %q", tt.ref, got, tt.want)
			}
		})
	}
}

package check

import "testing"

func TestAMergeBringingLinesFromBeforeFormat7NamesTheBranchGitSaysForSure(t *testing.T) {
	const (
		what = "holds lines from before format 7, which came in from "
		undo = "undo the merge with git merge --abort; then "
	)
	tests := []struct {
		name, ref, want string
	}{
		{"a local branch", "refs/heads/feat", what + "feat, a branch that hadn't migrated: " + undo + "run ledger migrate on feat and commit, and merge it again"},
		{"a remote branch", "refs/remotes/origin/feat", what + "origin/feat, a branch that hadn't migrated: " + undo +
			"check out a local branch of origin/feat, run ledger migrate on it and commit, and merge it again"},
		{"none for sure", "", what + "a branch that hadn't migrated: " + undo + "run ledger migrate on the branch they came from and commit, and merge it again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mergedIn(tt.ref).finding(); got.File != ".ledger/record.jsonl" || got.Line != 0 || got.Text != tt.want {
				t.Errorf("mergedIn(%q) = %+v, want the log, whole: %q", tt.ref, got, tt.want)
			}
		})
	}
}

func TestAMergeOntoABranchNotYetMigratedNamesTheOtherBranchToMergeAgain(t *testing.T) {
	const what = "holds lines from before format 7, this branch's own, as HEAD is at format 6, not yet migrated: " +
		"undo the merge with git merge --abort; then run ledger migrate here and commit, and merge "
	for ref, other := range map[string]string{"refs/heads/main": "main", "refs/remotes/origin/main": "origin/main", "": "the other branch"} {
		if got, want := ownMerge(6, ref).finding().Text, what+other+" again"; got != want {
			t.Errorf("ownMerge(6, %q) = %q, want %q", ref, got, want)
		}
	}
}

func TestAMergeMadeWithoutTheHooksIsUndoneByAResetToBeforeIt(t *testing.T) {
	const undo = "where the merge isn't pushed yet, undo it, keeping what isn't committed, with git reset --keep HEAD^; then "
	tests := []struct {
		name, ref string
		format    int // the format the branch merged into was at
		want      string
	}{
		{"into a branch not yet migrated", "refs/heads/main", 6, "holds lines from before format 7, this branch's own, as it was at format 6, not yet migrated, " +
			"when a merge made without Ledger's hooks joined main, which had migrated: " + undo + "run ledger migrate here and commit, and merge main again"},
		{"into it, git not saying which branch for sure", "", 6, "holds lines from before format 7, this branch's own, as it was at format 6, not yet migrated, " +
			"when a merge made without Ledger's hooks joined the other branch, which had migrated: " + undo + "run ledger migrate here and commit, and merge the other branch again"},
		{"of a branch not yet migrated", "refs/heads/old", 7, "holds lines from before format 7, which came in from old, a branch that hadn't migrated, " +
			"by a merge made without Ledger's hooks: " + undo + "run ledger migrate on old and commit, and merge it again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hooklessMerge(tt.format, tt.ref).finding(); got.File != ".ledger/record.jsonl" || got.Text != tt.want {
				t.Errorf("hooklessMerge(%d, %q) = %+v, want the log, whole: %q", tt.format, tt.ref, got, tt.want)
			}
		})
	}
}

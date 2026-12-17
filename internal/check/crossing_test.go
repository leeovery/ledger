package check

import "testing"

// In a merge under way, a conflict in the access files is settled by a
// rotate, never by hand; any other conflict is resolved by hand.
func TestAConflictInTheAccessFilesOfAMergeIsSettledByARotate(t *testing.T) {
	const (
		page   = ".ledger/product.md"
		access = ".ledger/access/p4tq8n"
		prefix = "the index has unmerged entries, a conflict in "
		rotate = "run ledger access rotate, which writes every access file afresh from both sides of the merge, then commit the merge"
	)
	tests := []struct {
		name            string
		paths, byRotate []string
		want            string
	}{
		{"a page", []string{page}, nil, prefix + page + ": resolve it, then check again"},
		{"an access file outside a merge", []string{access}, nil, prefix + access + ": resolve it, then check again"},
		{"an access file in a merge", []string{access}, []string{access}, prefix + access + ": " + rotate},
		{"both in a merge", []string{access, page}, []string{access}, prefix + access + ", " + page + ": resolve " + page + " by hand; for the access files, " + rotate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inConflict(tt.paths, tt.byRotate); got.Text != tt.want {
				t.Errorf("inConflict(%q, %q) = %q, want %q", tt.paths, tt.byRotate, got.Text, tt.want)
			}
		})
	}
}

func TestTheUndoOfAMergeCommitNamesHEADOnlyWhereTheMergeIsHEAD(t *testing.T) {
	const (
		merge = "7e29fd2b38b2bea7a7f4dde95619685911aa0001"
		again = "merge again"
		keep  = "undo the merge before it's pushed, keeping what isn't committed, with git reset --keep "
	)
	tests := []struct {
		name       string
		branch     string
		onIt, last bool
		want       string
	}{
		{"HEAD", "main", true, true, keep + "HEAD^; then " + again},
		{"under commits on the branch checked out", "main", true, false, keep + merge + "^, which undoes any commits made after it too; then " + again},
		{"the last commit of another branch", "m", false, true, "check out m; then " + keep + merge + "^; then " + again},
		{"a commit of a branch unknown", "", false, false, "check out the branch that holds it; then " + keep + merge + "^, which undoes any commits made after it too; then " + again},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := undoMerge(merge, tt.branch, tt.onIt, tt.last, again); got != tt.want {
				t.Errorf("undoMerge(%s) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

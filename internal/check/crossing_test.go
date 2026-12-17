package check

import (
	"testing"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/settings"
)

// In a merge under way, a conflict in the access files is settled as the
// merged settings say: by a rotate where the record is kept encrypted, by
// hand where it's plain; any other conflict is resolved by hand.
func TestAConflictInTheAccessFilesOfAMergeIsSettledAsTheMergedSettingsSay(t *testing.T) {
	const (
		page   = ".ledger/product.md"
		file   = ".ledger/access/p4tq8n"
		prefix = "the index has unmerged entries, a conflict in "
		rotate = "run ledger access rotate, which writes every access file afresh from both sides of the merge"
		byHand = "settle each by hand, as the record is kept plain: where a side took the file out, as for someone who has left, take it out with git rm; " +
			"otherwise keep the side holding the person's public key now, with git checkout --ours or --theirs, and git add it"
	)
	encrypted := settingsIn([]byte("format = 7\nencrypt = true\n"))
	plain := settingsIn([]byte("format = 7\n"))
	tests := []struct {
		name        string
		paths, held []string
		settings    settings.Settings
		want        string
	}{
		{"a page", []string{page}, nil, encrypted, prefix + page + ": resolve it, then check again"},
		{"an access file outside a merge", []string{file}, nil, encrypted, prefix + file + ": resolve it, then check again"},
		{"an access file in a merge of an encrypted record", []string{file}, []string{file}, encrypted, prefix + file + ": " + rotate + ", then commit the merge"},
		{"an access file in a merge of a plain record", []string{file}, []string{file}, plain, prefix + file + ": " + byHand + ", then commit the merge"},
		{"an access file in a merge whose settings don't read", []string{file}, []string{file}, settingsIn([]byte("<<<<<<< HEAD\n")), prefix + file + ": " + byHand + ", then commit the merge"},
		{"both in a merge", []string{file, page}, []string{file}, encrypted, prefix + file + ", " + page + ": resolve " + page + " by hand; for the access files, " + rotate + ", then commit the merge"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := inConflict(tt.paths, tt.held, access.Settling(tt.settings)); got.Text != tt.want {
				t.Errorf("inConflict(%q, %q) = %q, want %q", tt.paths, tt.held, got.Text, tt.want)
			}
		})
	}
}

func TestTheUndoOfAMergeCommitPutsTheCommitsAfterItBackAndNamesHEADOnlyWhereTheMergeIsHEAD(t *testing.T) {
	const (
		merge = "7e29fd2b38b2bea7a7f4dde95619685911aa0001"
		tip   = "9c11aa2b38b2bea7a7f4dde95619685911aa0002"
		again = "merge again"
		keep  = "undo the merge before it's pushed, keeping what isn't committed, with git reset --keep "
	)
	tests := []struct {
		name string
		at   undoing
		want string
	}{
		{"HEAD", undoing{branch: "main", tip: merge, onIt: true}, keep + "'HEAD^'; then " + again},
		{
			"under commits on the branch checked out", undoing{branch: "main", tip: tip, onIt: true},
			keep + "'" + merge + "^', which takes the commits after it, up to " + tip + ", off the branch too; then " + again +
				"; then put the commits after it back with git cherry-pick " + merge + ".." + tip,
		},
		{"the last commit of another branch", undoing{branch: "m", tip: merge}, "check out m; then " + keep + "'" + merge + "^'; then " + again},
		{
			"a commit of a branch unknown", undoing{},
			"check out the branch that holds it; then " + keep + "'" + merge + "^', which takes any commits after it off the branch too, so note its last commit first; then " + again +
				"; then put the commits after it back with git cherry-pick " + merge + "..LAST, LAST being the commit you noted",
		},
		{
			"a tag at it", undoing{tag: "v1"},
			"check out the branch that holds it; then " + keep + "'" + merge + "^', which takes any commits after it off the branch too, so note its last commit first; then " + again +
				"; then put the commits after it back with git cherry-pick " + merge + "..LAST, LAST being the commit you noted" +
				"; then move the tag v1 to the new merge with git tag -f v1, or delete it with git tag -d v1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.at.fix(merge, again); got != tt.want {
				t.Errorf("undoing%+v.fix() = %q, want %q", tt.at, got, tt.want)
			}
		})
	}
}

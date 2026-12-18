package git_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	firstCommit  = "1111111111111111111111111111111111111111"
	secondCommit = "2222222222222222222222222222222222222222"
	thirdCommit  = "3333333333333333333333333333333333333333"
	fourthCommit = "4444444444444444444444444444444444444444"
)

// porcelain is git blame --porcelain's answer for a file of three lines,
// the first and third from one commit, the second from another, a line's
// text looking like a header among them.
const porcelain = firstCommit + " 1 1 1\n" +
	"author Sarah Collins\n" +
	"summary one\n" +
	"filename .ledger/record.jsonl\n" +
	"\t{\"type\":\"decision\"}\n" +
	secondCommit + " 1 2 1\n" +
	"author James Carter\n" +
	"summary " + firstCommit + " 9 9\n" +
	"previous " + firstCommit + " .ledger/record.jsonl\n" +
	"filename .ledger/record.jsonl\n" +
	"\t" + firstCommit + " 4 4\n" +
	firstCommit + " 3 3 1\n" +
	"\t{\"type\":\"note\"}\n"

func TestLineCommitsReadsEachLinesCommitFromOneBlame(t *testing.T) {
	tests := []struct {
		name string
		past []string
		args string
	}{
		{"blaming every commit", nil, "blame --porcelain HEAD -- .ledger/record.jsonl"},
		{"blaming past some", []string{secondCommit, thirdCommit}, "blame --porcelain --ignore-rev " + secondCommit + " --ignore-rev " + thirdCommit + " HEAD -- .ledger/record.jsonl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Stdout(tt.args, porcelain)

			got, err := git.Repo{Runner: fake}.LineCommits(t.Context(), "HEAD", ".ledger/record.jsonl", tt.past)

			if want := []string{firstCommit, secondCommit, firstCommit}; err != nil || !slices.Equal(got, want) || len(fake.Ran()) != 1 {
				t.Errorf("LineCommits(HEAD, past %q) = %q, %v, in %d runs; want %q, in one", tt.past, got, err, len(fake.Ran()), want)
			}
		})
	}
}

// edits is git log -p -U0's answer for four commits changing a file, the
// newest first: one changing a line, beside a line removed that reads like
// a diff's header; a merge, which git shows no lines of; one adding a line
// with no line end; and the one making the file.
const edits = firstCommit + " " + secondCommit + "\n\n" +
	"diff --git a/.ledger.toml b/.ledger.toml\n" +
	"index 9eaaa64..1098a5d 100644\n" +
	"--- a/.ledger.toml\n" +
	"+++ b/.ledger.toml\n" +
	"@@ -1,2 +1 @@\n" +
	"-format = 6\n" +
	"--- old\n" +
	"+format = 7\n" +
	fourthCommit + " " + secondCommit + " " + thirdCommit + "\n\n" +
	secondCommit + " " + thirdCommit + "\n\n" +
	"diff --git a/.ledger.toml b/.ledger.toml\n" +
	"index 25458e5..9eaaa64 100644\n" +
	"--- a/.ledger.toml\n" +
	"+++ b/.ledger.toml\n" +
	"@@ -2,0 +3 @@ format = 6\n" +
	"+encrypt = true\n" +
	"\\ No newline at end of file\n" +
	thirdCommit + "\n\n" +
	"diff --git a/.ledger.toml b/.ledger.toml\n" +
	"new file mode 100644\n" +
	"index 0000000..25458e5\n" +
	"--- /dev/null\n" +
	"+++ b/.ledger.toml\n" +
	"@@ -0,0 +1,2 @@\n" +
	"+format = 6\n" +
	"+-- old\n"

func TestEditsReadsWhatEachCommitChangedFromOneLog(t *testing.T) {
	fake := gittest.New().Stdout("log --full-history -p -U0 --format=%H %P --no-color --no-ext-diff --no-textconv --no-renames --end-of-options HEAD MERGE_HEAD -- :(top,literal).ledger.toml", edits)

	got, err := git.Repo{Runner: fake}.Edits(t.Context(), []string{"HEAD", "MERGE_HEAD"}, ".ledger.toml")

	want := []git.Edit{
		{Commit: firstCommit, Parents: []string{secondCommit}, Removed: []string{"format = 6", "-- old"}, Added: []string{"format = 7"}},
		{Commit: fourthCommit, Parents: []string{secondCommit, thirdCommit}},
		{Commit: secondCommit, Parents: []string{thirdCommit}, Added: []string{"encrypt = true"}},
		{Commit: thirdCommit, Parents: []string{}, Added: []string{"format = 6", "-- old"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("Edits(HEAD MERGE_HEAD, .ledger.toml) = %+v, %v, in %d runs; want %+v, in one", got, err, len(fake.Ran()), want)
	}
}

// git answers a name naming no commit, or more than one, with the name,
// then why.
func TestCommitsGivesEachFullIDInOneRun(t *testing.T) {
	answers := firstCommit + " commit 230\n" + "beef^{commit} ambiguous\n" + "dead^{commit} missing\n"
	fake := gittest.New().Stdout("cat-file --batch-check", answers)

	got, err := git.Repo{Runner: fake}.Commits(t.Context(), []string{"1111111", "beef", "dead"})

	if want := []string{firstCommit, "", ""}; err != nil || !slices.Equal(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("Commits(1111111, beef, dead) = %q, %v, in %d runs; want %q, in one", got, err, len(fake.Ran()), want)
	}
	if stdin := string(fake.Ran()[0].Stdin); stdin != "1111111^{commit}\nbeef^{commit}\ndead^{commit}\n" {
		t.Errorf("Commits piped %q to git, want each named as a commit", stdin)
	}
}

func TestCommitDaysGivesTheDayEachCommitWasWrittenInOneRun(t *testing.T) {
	fake := gittest.New().Stdout("log --no-walk=unsorted --stdin --format=%H %as", firstCommit+" 2026-11-30\n"+secondCommit+" 2026-12-05\n")

	got, err := git.Repo{Runner: fake}.CommitDays(t.Context(), []string{firstCommit, secondCommit})

	if want := map[string]string{firstCommit: "2026-11-30", secondCommit: "2026-12-05"}; err != nil || !reflect.DeepEqual(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("CommitDays() = %v, %v, in %d runs; want %v, in one", got, err, len(fake.Ran()), want)
	}
	if stdin := string(fake.Ran()[0].Stdin); stdin != firstCommit+"\n"+secondCommit+"\n" {
		t.Errorf("CommitDays piped %q to git, want each commit on a line", stdin)
	}
}

package git_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	firstCommit  = "1111111111111111111111111111111111111111"
	secondCommit = "2222222222222222222222222222222222222222"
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
	fake := gittest.New().Stdout("blame --porcelain HEAD -- .ledger/record.jsonl", porcelain)

	got, err := git.Repo{Runner: fake}.LineCommits(t.Context(), "HEAD", ".ledger/record.jsonl")

	if want := []string{firstCommit, secondCommit, firstCommit}; err != nil || !slices.Equal(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("LineCommits(HEAD) = %q, %v, in %d runs; want %q, in one", got, err, len(fake.Ran()), want)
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

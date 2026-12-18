package git_test

import (
	"maps"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	renamesFlags = "-M --diff-filter=RD --name-status --no-relative --no-color -z"
	stagedDiff   = "diff " + renamesFlags + " --cached --end-of-options " + headCommit + " --"
	workingDiff  = "diff " + renamesFlags + " --end-of-options " + headCommit + " --"
	renamesLog   = "log " + renamesFlags + " --format= --end-of-options " + headCommit + " --"
)

func TestRenamedFollowsEachPathToTheEndOfItsChain(t *testing.T) {
	// Newest first: guide.md became docs/guide.md before notes.md took
	// its old name, and was renamed again after.
	log := "R100\x00docs/guide.md\x00guide/intro.md\x00" +
		"R095\x00notes.md\x00guide.md\x00" +
		"R100\x00guide.md\x00docs/guide.md\x00" +
		"R100\x00access-design.md\x00docs/access.md\x00"
	fake := gittest.New().Stdout(renamesLog, log)

	got, err := git.Repo{Runner: fake}.Renamed(t.Context(), headCommit, git.UncommittedNone, []string{"access-design.md", "notes.md", "keys.md"})

	want := map[string]string{"access-design.md": "docs/access.md", "notes.md": "guide.md"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("Renamed() = %v, %v; want %v: notes.md's rename came after guide.md's own", got, err, want)
	}
	if ran := fake.Ran(); len(ran) != 1 {
		t.Errorf("Renamed() ran git %d times, want once for every path: %v", len(ran), ran)
	}
}

func TestRenamedReadsWhatIsStagedBeforeHistory(t *testing.T) {
	fake := gittest.New().
		Stdout(stagedDiff, "R100\x00docs/access.md\x00guide/access.md\x00").
		Stdout(renamesLog, "R100\x00access-design.md\x00docs/access.md\x00")

	got, err := git.Repo{Runner: fake}.Renamed(t.Context(), headCommit, git.UncommittedStaged, []string{"access-design.md"})

	if want := map[string]string{"access-design.md": "guide/access.md"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("Renamed() = %v, %v; want %v, its committed rename then its staged one", got, err, want)
	}
}

// Where what is staged explains every path, history is never read.
func TestRenamedReadsHistoryOnlyForAPathTheChangesLeaveUnseen(t *testing.T) {
	fake := gittest.New().Stdout(workingDiff, "R100\x00access-design.md\x00docs/access.md\x00")

	got, err := git.Repo{Runner: fake}.Renamed(t.Context(), headCommit, git.UncommittedWorking, []string{"access-design.md"})

	if want := map[string]string{"access-design.md": "docs/access.md"}; err != nil || !maps.Equal(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("Renamed() = %v, %v, running %v; want %v, from one run of git diff", got, err, fake.Ran(), want)
	}
}

func TestRenamedAsksNothingWithNoCommitOrNoPath(t *testing.T) {
	fake := gittest.New()
	r := git.Repo{Runner: fake}

	none, err := r.Renamed(t.Context(), "", git.UncommittedWorking, []string{"a.md"})
	if err != nil || len(none) != 0 {
		t.Errorf("Renamed() with no commit = %v, %v; want nothing", none, err)
	}
	if none, err = r.Renamed(t.Context(), headCommit, git.UncommittedNone, nil); err != nil || len(none) != 0 {
		t.Errorf("Renamed() of no path = %v, %v; want nothing", none, err)
	}
	if ran := fake.Ran(); len(ran) != 0 {
		t.Errorf("Renamed() ran %v, want nothing", ran)
	}
}

func TestRenamedLeavesOutARenameWhoseFileWasDeletedSince(t *testing.T) {
	fake := gittest.New().
		Stdout(workingDiff, "D\x00docs/access.md\x00").
		Stdout(renamesLog, "R100\x00access-design.md\x00docs/access.md\x00D\x00notes.md\x00")

	got, err := git.Repo{Runner: fake}.Renamed(t.Context(), headCommit, git.UncommittedWorking, []string{"access-design.md", "notes.md"})

	if err != nil || len(got) != 0 {
		t.Errorf("Renamed() = %v, %v; want nothing: one renamed then deleted, one deleted", got, err)
	}
}

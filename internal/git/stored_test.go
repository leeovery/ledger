package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const gitPathIndex = "rev-parse --path-format=absolute --git-path index"

// indexFile is a file standing for the index file, its path as git gives it
// seeded in fake.
func indexFile(t *testing.T, fake *gittest.Runner) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "index")
	writeIndex(t, p)
	fake.Stdout(gitPathIndex, p+"\n")
	return p
}

// writeIndex writes the index file at p anew, as git does: a new file,
// renamed into place.
func writeIndex(t *testing.T, p string) {
	t.Helper()
	if err := os.WriteFile(p+".lock", []byte("DIRC"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p+".lock", p); err != nil {
		t.Fatal(err)
	}
}

// withHEAD is fake whose HEAD holds files.
func withHEAD(fake *gittest.Runner, files map[string]string) *gittest.Runner {
	return fake.Stdout(verifyHEAD, headCommit+"\n").Tree(headCommit, files)
}

func texts(versions [][]byte) []string {
	out := make([]string, len(versions))
	for i, v := range versions {
		out[i] = string(v)
	}
	return out
}

func TestStoredVersionsAreTheIndexsThenHEADs(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner
		want []string
	}{
		{
			"the index's, then HEAD's",
			withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "staged\n"}), map[string]string{".ledger/now.md": "committed\n"}),
			[]string{"staged\n", "committed\n"},
		},
		{
			"one version, where the index and HEAD hold the same",
			withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "same\n"}), map[string]string{".ledger/now.md": "same\n"}),
			[]string{"same\n"},
		},
		{
			"HEAD's alone, where the index doesn't hold it",
			withHEAD(gittest.New().Index(map[string]string{}), map[string]string{".ledger/now.md": "committed\n"}),
			[]string{"committed\n"},
		},
		{
			"ours, then theirs, then HEAD's, where a merge left it unmerged",
			withHEAD(gittest.New().Unmerged(".ledger/now.md", "base\n", "ours\n", "theirs\n"), map[string]string{".ledger/now.md": "head\n"}),
			[]string{"ours\n", "theirs\n", "head\n"},
		},
		{
			"the index's alone, before the first commit",
			gittest.New().Index(map[string]string{".ledger/now.md": "staged\n"}).Exit(verifyHEAD, 1),
			[]string{"staged\n"},
		},
		{
			"none, where git stores nothing there",
			withHEAD(gittest.New().Index(map[string]string{".ledger/other.md": "x\n"}), map[string]string{".ledger/other.md": "x\n"}),
			[]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			indexFile(t, tt.fake)

			got, err := git.Repo{Runner: tt.fake}.StoredUnder(".ledger").Versions(t.Context(), ".ledger/now.md")

			if err != nil || !slices.Equal(texts(got), tt.want) {
				t.Errorf("Versions(.ledger/now.md) = %q, %v; want %q", texts(got), err, tt.want)
			}
		})
	}
}

func TestStoredInIndexIsOnlyOfAFileTheIndexHoldsMerged(t *testing.T) {
	committed := map[string]string{".ledger/now.md": "committed\n"}
	tests := []struct {
		name string
		fake *gittest.Runner
		want bool
	}{
		{"merged", withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "staged\n"}), committed), true},
		{"unmerged", withHEAD(gittest.New().Unmerged(".ledger/now.md", "base\n", "ours\n", "theirs\n"), committed), false},
		{"in HEAD alone", withHEAD(gittest.New().Index(map[string]string{}), committed), false},
		{"stored nowhere", withHEAD(gittest.New().Index(map[string]string{}), nil), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			indexFile(t, tt.fake)

			got, err := git.Repo{Runner: tt.fake}.StoredUnder(".ledger").InIndex(t.Context(), ".ledger/now.md")

			if err != nil || got != tt.want {
				t.Errorf("InIndex(.ledger/now.md) = %t, %v; want %t", got, err, tt.want)
			}
		})
	}
}

func TestStoredInIndexFailsWhereTheIndexCantBeRead(t *testing.T) {
	fake := gittest.New().Exit(gitPathIndex, 128)

	got, err := git.Repo{Runner: fake}.StoredUnder(".ledger").InIndex(t.Context(), ".ledger/now.md")

	if exit, ok := errors.AsType[*gittest.ExitError](err); got || !ok || exit.Code != 128 {
		t.Errorf("InIndex(.ledger/now.md), git failing = %t, %v; want false and git's exit 128", got, err)
	}
}

func TestStoredReadsTheIndexAgainOnceItIsWrittenAnew(t *testing.T) {
	fake := withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "before\n"}), nil)
	index := indexFile(t, fake)
	stored := git.Repo{Runner: fake}.StoredUnder(".ledger")
	if _, err := stored.Versions(t.Context(), ".ledger/now.md"); err != nil {
		t.Fatalf("Versions() error = %v", err)
	}
	fake.Index(map[string]string{".ledger/now.md": "after\n"})
	writeIndex(t, index)

	got, err := stored.Versions(t.Context(), ".ledger/now.md")

	if want := []string{"after\n"}; err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("Versions() once the index is written anew = %q, %v; want %q", texts(got), err, want)
	}
}

func TestStoredAsksGitNothingMoreWhileTheIndexIsUnchanged(t *testing.T) {
	fake := withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "x\n", ".ledger/log.md": "y\n"}), nil)
	indexFile(t, fake)
	stored := git.Repo{Runner: fake}.StoredUnder(".ledger")
	if _, err := stored.Versions(t.Context(), ".ledger/now.md"); err != nil {
		t.Fatalf("Versions() error = %v", err)
	}
	ran := len(fake.Ran())

	got, err := stored.Versions(t.Context(), ".ledger/log.md")

	if want := []string{"y\n"}; err != nil || !slices.Equal(texts(got), want) || len(fake.Ran()) != ran {
		t.Errorf("Versions() of another file, the index unchanged = %q, %v, running %d more git commands; want %q and none", texts(got), err, len(fake.Ran())-ran, want)
	}
}

func TestStoredReadsOnlyTheFolderItIsFor(t *testing.T) {
	fake := withHEAD(gittest.New().Index(map[string]string{".ledger/now.md": "x\n", "README.md": "y\n"}), map[string]string{"README.md": "y\n"})
	indexFile(t, fake)

	got, err := git.Repo{Runner: fake}.StoredUnder(".ledger").Versions(t.Context(), "README.md")

	if err != nil || len(got) != 0 {
		t.Errorf("Versions(README.md) of what's stored under .ledger = %q, %v; want none", texts(got), err)
	}
}

// TestStoredGoneIsWhatGitStoresOfFilesGoneFromTheWorkTree is a file moved
// with plain mv, before git add: the index still holds it where it was.
func TestStoredGoneIsWhatGitStoresOfFilesGoneFromTheWorkTree(t *testing.T) {
	root := t.TempDir()
	// .ledger/notes, a folder git stores a file in, is a file now
	for _, p := range []string{".ledger/now.md", ".ledger/specs/built/spec.md", ".ledger/notes"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), []byte("on disk\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fake := withHEAD(gittest.New().Index(map[string]string{
		".ledger/now.md":        "now\n",
		".ledger/specs/spec.md": "staged spec\n",
		".ledger/specs/old.md":  "now\n",
		".ledger/specs/also.md": "now\n",
		".ledger/notes/a.md":    "in a folder\n",
	}), map[string]string{".ledger/specs/spec.md": "committed spec\n", ".ledger/specs/gone.md": "deleted\n"})
	indexFile(t, fake)

	got, err := git.Repo{Runner: fake, Dir: root}.StoredUnder(".ledger").Gone(t.Context())

	if want := []string{"in a folder\n", "now\n", "deleted\n", "staged spec\n", "committed spec\n"}; err != nil || !slices.Equal(texts(got), want) {
		t.Errorf("Gone() = %q, %v; want %q: each gone path's versions, in the paths' order, each once", texts(got), err, want)
	}
}

func TestTipsHoldingGivesOneTipForEachDifferentThingHeld(t *testing.T) {
	const refs = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"
	listed := "aaaa refs/heads/main \n" +
		"bbbb refs/heads/old \n" +
		"cccc refs/heads/side \n" +
		"dddd refs/remotes/origin/HEAD refs/remotes/origin/main\n" +
		"aaaa refs/remotes/origin/main \n"
	answers := "1111 tree 60\n" + "bbbb:.ledger/access missing\n" + "2222 tree 60\n" + "1111 tree 60\n"
	fake := gittest.New().Stdout(refs, listed).Stdout("cat-file --batch-check", answers)

	got, err := git.Repo{Runner: fake}.TipsHolding(t.Context(), ".ledger/access")

	if want := []string{"aaaa", "cccc"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("TipsHolding(.ledger/access) = %q, %v; want %q", got, err, want)
	}
}

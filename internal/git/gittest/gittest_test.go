package gittest_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

func TestSeededTreesReadBackAsGitWouldGiveThem(t *testing.T) {
	files := map[string]string{".ledger/record.jsonl": "{}\n", "docs/a.md": "# A\n"}
	fake := gittest.New().Tree("c0ffee", map[string]string{"other.md": "other\n"}).Index(files)
	repo := git.Repo{Runner: fake, Dir: "/work"}
	all := func(string) bool { return true }

	index, err := repo.IndexTree(t.Context(), []string{".ledger", "docs"}, all)
	if err != nil {
		t.Fatalf("IndexTree() error = %v", err)
	}
	commit, err := repo.CommitTree(t.Context(), "c0ffee", []string{"other.md"}, all)
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}

	for name, text := range files {
		if got, err := fs.ReadFile(index, name); err != nil || string(got) != text {
			t.Errorf("the index's %s = %q, %v; want %q", name, got, err, text)
		}
	}
	if got, err := fs.ReadFile(commit, "other.md"); err != nil || string(got) != "other\n" {
		t.Errorf("the commit's other.md = %q, %v; want %q", got, err, "other\n")
	}
}

func TestTheWorkingTreeListsTheFilesOnDiskButGits(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{".git/HEAD", "docs/a.md", "docs/old/b.md", "README.md"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := git.Repo{Runner: gittest.New(), Dir: dir}.WorkingFiles(t.Context(), []string{"docs", ".git"})

	if want := []string{"docs/a.md", "docs/old/b.md"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("WorkingFiles(docs, .git) = %q, %v; want %q", got, err, want)
	}
}

func TestTheLocalConfigSeededIsSetAndListedAsGitWould(t *testing.T) {
	fake := gittest.New().Local(map[string]string{"hook.ledger-pre-commit.event": "pre-commit", "user.name": "Lee"})
	repo := git.Repo{Runner: fake, Dir: "/work"}
	if err := repo.SetLocal(t.Context(), "hook.ledger-pre-push.event", "pre-push"); err != nil {
		t.Fatalf("SetLocal() error = %v", err)
	}

	got, err := repo.LocalSettings(t.Context(), `^hook\.ledger-`)
	none, noneErr := repo.LocalSettings(t.Context(), `^core\.`)

	want := map[string]string{"hook.ledger-pre-commit.event": "pre-commit", "hook.ledger-pre-push.event": "pre-push"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("LocalSettings(^hook.ledger-) = %q, %v; want %q", got, err, want)
	}
	if noneErr != nil || len(none) != 0 {
		t.Errorf("LocalSettings(^core.) = %q, %v; want none", none, noneErr)
	}
}

func TestBatchCheckAnswersTheCommitsAndFilesTheSeededTreesHold(t *testing.T) {
	fake := gittest.New().Tree("c0ffee", map[string]string{"docs/a.md": "# A\n"})
	names := []string{"c0ffee^{commit}", "c0ffee:docs/a.md", "c0ffee:docs/b.md", "bad^{commit}", "bad:docs/a.md"}

	got, err := git.Repo{Runner: fake}.HoldsEach(t.Context(), names)

	if want := []bool{true, true, false, false, false}; err != nil || !slices.Equal(got, want) {
		t.Errorf("HoldsEach(%q) = %v, %v; want %v", names, got, err, want)
	}
}

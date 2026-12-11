package gittest_test

import (
	"io/fs"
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

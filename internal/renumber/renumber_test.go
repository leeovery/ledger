package renumber_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
)

// checkout is git finding the checkout at root, holding settings nowhere
// else.
type checkout struct{ root string }

func (c checkout) Locate(context.Context) (git.Checkout, error) {
	return git.Checkout{TopLevel: c.root, CommonDir: filepath.Join(c.root, ".git")}, nil
}

func (checkout) Holds(context.Context, string, string) (bool, error) { return false, nil }

func (checkout) BranchHolding(context.Context, string) (git.Holder, bool, error) {
	return git.Holder{}, false, nil
}

func TestTextAtReadsOnlyTheLogTheSessionFilesAndThePages(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".ledger.toml"), []byte("format = 1\nowner = \"Lee\"\npages = [\"*.md\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), checkout{root: root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}
	const commit = "1111111111111111111111111111111111111111"
	fake := gittest.New().Tree(commit, map[string]string{
		project.LogPath:                  "log\n",
		".ledger/sessions/2026-12-01.md": "# 1 Dec\n",
		"README.md":                      "readme\n",
		"src/main.go":                    "package main\n",
		"docs/notes.md":                  "notes\n",
	})

	tree, err := renumber.TextAt(t.Context(), git.Repo{Runner: fake, Dir: root}, p, commit)
	if err != nil {
		t.Fatal(err)
	}

	var read []string
	for _, f := range tree.Files() {
		if _, err := tree.ReadFile(f); err == nil {
			read = append(read, f)
		}
	}
	if want := []string{project.LogPath, ".ledger/sessions/2026-12-01.md", "README.md"}; !slices.Equal(slices.Sorted(slices.Values(read)), slices.Sorted(slices.Values(want))) {
		t.Errorf("TextAt() read %q, want the log, the session file and the page alone, %q", read, want)
	}
}

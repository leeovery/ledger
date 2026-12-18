//go:build integration

package git_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/git"
)

func TestRenamedFindsWhatARealGitSawRenamed(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "access-design.md"), "# Access\n\nWho may read the record, and how.\n")
	writeFile(t, filepath.Join(repo, "notes.md"), "# Notes\n\nWhat was said about keys.\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "mv", "access-design.md", "access.md")
	commitAll(t, repo, "two")
	if err := os.Mkdir(filepath.Join(repo, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "mv", "access.md", "docs/access.md")
	// Moved on disk, and only marked as to be added: the working tree has
	// the rename, and the index none.
	if err := os.Rename(filepath.Join(repo, "notes.md"), filepath.Join(repo, "docs", "notes.md")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "--intent-to-add", "docs/notes.md")
	head := commitOf(t, r, "HEAD")
	paths := []string{"access-design.md", "notes.md"}

	tests := []struct {
		name string
		read git.Uncommitted
		want map[string]string
	}{
		{"in history alone, as a commit holds it", git.UncommittedNone, map[string]string{"access-design.md": "access.md"}},
		{"staged too, as the index holds it", git.UncommittedStaged, map[string]string{"access-design.md": "docs/access.md"}},
		{"in the working tree too, staged or not", git.UncommittedWorking, map[string]string{"access-design.md": "docs/access.md", "notes.md": "docs/notes.md"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Renamed(t.Context(), head, tt.read, paths)

			if err != nil || !maps.Equal(got, tt.want) {
				t.Errorf("Renamed(%v) = %v, %v; want %v", paths, got, err, tt.want)
			}
		})
	}
}

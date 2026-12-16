//go:build integration

package git_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
)

// filtered is a repository holding notes/a.txt, committed as "abc\n", and
// a smudge filter set up since that writes it upper case: what a key
// arriving after a checkout is to Ledger's filter.
func filtered(t *testing.T) string {
	t.Helper()
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, "notes", "a.txt"), "abc\n")
	runGit(t, repo, "add", "notes")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
	runGit(t, repo, "config", "filter.upper.smudge", "tr a-z A-Z")
	runGit(t, repo, "config", "filter.upper.clean", "tr A-Z a-z")
	writeFile(t, filepath.Join(repo, ".gitattributes"), "*.txt filter=upper\n")
	return repo
}

func TestCheckOutWritesAFileRemovedThroughItsFilter(t *testing.T) {
	repo := filtered(t)
	a := filepath.Join(repo, "notes", "a.txt")
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}

	if err := (git.Repo{Runner: git.Exec{}, Dir: repo}).CheckOut(t.Context(), []string{"notes/a.txt"}); err != nil {
		t.Fatalf("CheckOut(notes/a.txt) error = %v", err)
	}

	if data, err := os.ReadFile(a); err != nil || string(data) != "ABC\n" {
		t.Errorf("notes/a.txt after CheckOut() reads %q, %v; want it through the filter, %q", data, err, "ABC\n")
	}
}

// TestCheckOutPassesOverAFileWhoseStatMatchesTheIndex pins why a file to
// write afresh is removed first.
func TestCheckOutPassesOverAFileWhoseStatMatchesTheIndex(t *testing.T) {
	repo := filtered(t)

	if err := (git.Repo{Runner: git.Exec{}, Dir: repo}).CheckOut(t.Context(), []string{"notes/a.txt"}); err != nil {
		t.Fatalf("CheckOut(notes/a.txt) error = %v", err)
	}

	if data, err := os.ReadFile(filepath.Join(repo, "notes", "a.txt")); err != nil || string(data) != "abc\n" {
		t.Errorf("notes/a.txt, unchanged since the commit, after CheckOut() reads %q, %v; want git to pass over it, %q", data, err, "abc\n")
	}
}

func TestDeletedListsTheTrackedFilesGoneFromDisk(t *testing.T) {
	repo := realRepo(t)
	for _, f := range []string{"notes/kept.txt", "notes/gone.txt", "other/gone.txt"} {
		writeFile(t, filepath.Join(repo, filepath.FromSlash(f)), "text\n")
	}
	runGit(t, repo, "add", "-A")
	writeFile(t, filepath.Join(repo, "notes", "untracked.txt"), "text\n")
	for _, f := range []string{"notes/gone.txt", "other/gone.txt"} {
		if err := os.Remove(filepath.Join(repo, filepath.FromSlash(f))); err != nil {
			t.Fatal(err)
		}
	}

	got, err := (git.Repo{Runner: git.Exec{}, Dir: repo}).Deleted(t.Context(), []string{"notes"})

	if want := []string{"notes/gone.txt"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Deleted(notes) = %q, %v; want %q", got, err, want)
	}
}

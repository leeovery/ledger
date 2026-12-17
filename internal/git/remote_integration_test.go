//go:build integration

package git_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
)

// A remote added by hand, not cloned, leaves this clone no origin/HEAD:
// RemoteDefault asks the remote, whose HEAD names trunk.
func TestRemoteDefaultAsksTheRemoteWhereThisCloneDoesntKnow(t *testing.T) {
	repo := realRepo(t)
	bare := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, repo, "init", "-q", "--bare", "-b", "trunk", bare)
	runGit(t, repo, "checkout", "-q", "-b", "trunk")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	runGit(t, repo, "remote", "add", "origin", bare)
	runGit(t, repo, "push", "-q", "origin", "trunk")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}

	got, named, err := r.RemoteDefault(t.Context(), "origin")

	if err != nil || !named || got != "trunk" {
		t.Errorf("RemoteDefault(origin) = %q, %v, %v; want trunk", got, named, err)
	}
}

// RemoteURL reads origin through url.<base>.insteadOf, and says where
// there's no origin.
func TestRemoteURLReadsThroughInsteadOf(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	if _, there, err := r.RemoteURL(t.Context(), "origin"); err != nil || there {
		t.Fatalf("RemoteURL(origin) with no origin = %v, %v; want none", there, err)
	}
	runGit(t, repo, "remote", "add", "origin", "work:acme/shop.git")
	runGit(t, repo, "config", "url.git@github.com:.insteadOf", "work:")

	got, there, err := r.RemoteURL(t.Context(), "origin")

	if err != nil || !there || got != "git@github.com:acme/shop.git" {
		t.Errorf("RemoteURL(origin) = %q, %v, %v; want git@github.com:acme/shop.git", got, there, err)
	}
}

// Staged names what the next commit changes under the paths asked, before
// the first commit and after it.
func TestStagedIsWhatTheNextCommitChanges(t *testing.T) {
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, "a", "one"), "1\n")
	writeFile(t, filepath.Join(repo, "a", "two"), "2\n")
	writeFile(t, filepath.Join(repo, "b"), "b\n")
	runGit(t, repo, "add", "-A")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	if got, err := r.Staged(t.Context(), []string{"a"}); err != nil || !slices.Equal(got, []string{"a/one", "a/two"}) {
		t.Fatalf("Staged(a) before the first commit = %q, %v; want a/one and a/two", got, err)
	}
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
	writeFile(t, filepath.Join(repo, "a", "one"), "1\n")
	runGit(t, repo, "rm", "-q", "a/two")
	runGit(t, repo, "add", "-A")

	got, err := r.Staged(t.Context(), []string{"a", "b"})

	if err != nil || !slices.Equal(got, []string{"a/two"}) {
		t.Errorf("Staged(a, b) = %q, %v; want a/two alone, removed, as a/one is unchanged", got, err)
	}
}

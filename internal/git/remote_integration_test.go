//go:build integration

package git_test

import (
	"path/filepath"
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

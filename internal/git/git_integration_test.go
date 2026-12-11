//go:build integration

package git

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// These run the real git, in folders of their own with no config but their
// own: go test -tags integration ./internal/git/

func TestLocateInARealCheckoutAndItsWorktree(t *testing.T) {
	repo := realRepo(t)
	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "wt")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	runGit(t, repo, "worktree", "add", "-q", worktree)

	tests := []struct {
		name string
		dir  string
		want Checkout
	}{
		{"from a folder of the main checkout", sub, Checkout{TopLevel: repo, CommonDir: filepath.Join(repo, ".git")}},
		{"from a worktree, sharing the main checkout's git folder", worktree, Checkout{TopLevel: resolved(t, worktree), CommonDir: filepath.Join(repo, ".git")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Repo{Runner: Exec{}, Dir: tt.dir}.Locate(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Locate() in %s = %+v, %v; want %+v", tt.dir, got, err, tt.want)
			}
		})
	}
}

func TestLocateOutsideARealRepository(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	_, err := Repo{Runner: Exec{}, Dir: dir}.Locate(t.Context())

	if !errors.Is(err, ErrNoCheckout) {
		t.Errorf("Locate() outside a repository error = %v, want ErrNoCheckout", err)
	}
}

// realRepo is a new repository, its path with symlinks resolved, as git
// gives it.
func realRepo(t *testing.T) string {
	t.Helper()
	isolate(t)
	repo := resolved(t, t.TempDir())
	runGit(t, repo, "init", "-q")
	return repo
}

// isolate keeps the person's own git config out of the run.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if res, err := (Exec{}).Run(t.Context(), dir, args...); err != nil {
		t.Fatalf("git %q in %s: %v: %s", args, dir, err, res.Stderr)
	}
}

func resolved(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

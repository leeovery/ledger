//go:build integration

package git_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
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
		want git.Checkout
	}{
		{"from a folder of the main checkout", sub, git.Checkout{TopLevel: repo, CommonDir: filepath.Join(repo, ".git")}},
		{"from a worktree, sharing the main checkout's git folder", worktree, git.Checkout{TopLevel: resolved(t, worktree), CommonDir: filepath.Join(repo, ".git")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := git.Repo{Runner: git.Exec{}, Dir: tt.dir}.Locate(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Locate() in %s = %+v, %v; want %+v", tt.dir, got, err, tt.want)
			}
		})
	}
}

func TestLinkedInARealCheckoutAndItsWorktree(t *testing.T) {
	repo := realRepo(t)
	worktree := filepath.Join(t.TempDir(), "wt")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	runGit(t, repo, "worktree", "add", "-q", worktree)

	for dir, want := range map[string]bool{repo: false, worktree: true} {
		if got, err := (git.Repo{Runner: git.Exec{}, Dir: dir}).Linked(t.Context()); err != nil || got != want {
			t.Errorf("Linked() in %s = %v, %v; want %v", dir, got, err, want)
		}
	}
}

func TestConfigInARealRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}

	if _, ok, err := r.UserName(t.Context()); err != nil || ok {
		t.Errorf("UserName() unset = %v, %v; want none", ok, err)
	}
	runGit(t, repo, "config", "user.name", "Lee Overy")
	if got, ok, err := r.UserName(t.Context()); err != nil || !ok || got != "Lee Overy" {
		t.Errorf("UserName() = %q, %v, %v; want Lee Overy", got, ok, err)
	}
	if err := r.SetHooksPath(t.Context(), ".githooks"); err != nil {
		t.Fatalf("SetHooksPath() error = %v", err)
	}
	if got, ok, err := r.HooksPath(t.Context()); err != nil || !ok || got != ".githooks" {
		t.Errorf("HooksPath() after SetHooksPath(.githooks) = %q, %v, %v; want .githooks", got, ok, err)
	}
}

func TestLocateOutsideARealRepository(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	_, err := git.Repo{Runner: git.Exec{}, Dir: dir}.Locate(t.Context())

	if !errors.Is(err, git.ErrNoCheckout) {
		t.Errorf("Locate() outside a repository error = %v, want git.ErrNoCheckout", err)
	}
}

// realRepo is a new repository, its path with symlinks resolved, as git
// gives it.
func realRepo(t *testing.T) string {
	t.Helper()
	isolate(t)
	repo := resolved(t, t.TempDir())
	runGit(t, repo, "init", "-q", "-b", "main")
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
	if res, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: dir, Args: args}); err != nil {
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

func TestHistoryInARealRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	ctx := t.Context()

	if _, ok, err := r.Commit(ctx, "HEAD"); err != nil || ok {
		t.Errorf("Commit(HEAD) before any commit = %v, %v; want none", ok, err)
	}
	if got, err := r.DefaultBranch(ctx); err != nil || !reflect.DeepEqual(got, git.DefaultBranch{Name: "main"}) {
		t.Errorf("DefaultBranch() with nothing committed = %+v, %v; want main, with no refs", got, err)
	}
	if _, ok, err := r.HooksPath(ctx); err != nil || ok {
		t.Errorf("HooksPath() unset = %v, %v; want none", ok, err)
	}

	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	head := commitOf(t, r, "HEAD")
	if got, err := r.DefaultBranch(ctx); err != nil || !reflect.DeepEqual(got, git.DefaultBranch{Name: "main"}) {
		t.Errorf("DefaultBranch() on main, with no remote = %+v, %v; want no refs: the local main is what's checked out", got, err)
	}
	runGit(t, repo, "remote", "add", "origin", t.TempDir())
	runGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "b.md"), "two\n")
	commitAll(t, repo, "two")
	tip := commitOf(t, r, "HEAD")
	runGit(t, repo, "branch", "-q", "-f", "main", tip)
	d, err := r.DefaultBranch(ctx)
	want := git.DefaultBranch{Name: "origin/main", Refs: []git.Branch{{Name: "origin/main", Commit: head}, {Name: "main", Commit: tip}}}
	if err != nil || !reflect.DeepEqual(d, want) {
		t.Errorf("DefaultBranch() on a feature branch = %+v, %v; want %+v", d, err, want)
	}
	if got, ok, err := defaultBase(ctx, r, d, tip); err != nil || !ok || got != (git.Branch{Name: "main", Commit: tip}) {
		t.Errorf("DefaultBase() with main ahead of origin/main = %+v, %v, %v; want main", got, ok, err)
	}
	runGit(t, repo, "update-ref", "refs/remotes/origin/main", tip)
	if d, err = r.DefaultBranch(ctx); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := defaultBase(ctx, r, d, tip); err != nil || !ok || got != (git.Branch{Name: "origin/main", Commit: tip}) {
		t.Errorf("DefaultBase() with main at origin/main = %+v, %v, %v; want origin/main", got, ok, err)
	}
	runGit(t, repo, "checkout", "-q", "main")
	if got, err := r.DefaultBranch(ctx); err != nil || len(got.Refs) != 1 || got.Refs[0].Name != "origin/main" {
		t.Errorf("DefaultBranch() on main = %+v, %v; want origin/main alone", got, err)
	}
	runGit(t, repo, "checkout", "-q", "feature")
	runGit(t, repo, "update-ref", "refs/remotes/origin/trunk", "HEAD")
	runGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	runGit(t, repo, "config", "core.hooksPath", ".githooks")

	if got, err := r.DefaultBranch(ctx); err != nil || got.Name != "origin/trunk" || got.Refs[0] != (git.Branch{Name: "origin/trunk", Commit: tip}) {
		t.Errorf("DefaultBranch() = %+v, %v; want origin/trunk first", got, err)
	}
	if got, ok, err := r.HooksPath(ctx); err != nil || !ok || got != ".githooks" {
		t.Errorf("HooksPath() = %q, %v, %v; want .githooks", got, ok, err)
	}
	if _, ok, err := r.Commit(ctx, "--output=x"); err != nil || ok {
		t.Errorf("Commit(--output=x) = %v, %v; want it read as a revision naming nothing", ok, err)
	}
	runGit(t, repo, "checkout", "-q", "--orphan", "other")
	runGit(t, repo, "rm", "-rq", "--cached", ".")
	commitAll(t, repo, "other")
	if _, ok, err := r.MergeBase(ctx, head, "HEAD"); err != nil || ok {
		t.Errorf("MergeBase() of unrelated histories = %v, %v; want none", ok, err)
	}
}

func TestRebasingInARealRebase(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "a.md"), "feature\n")
	commitAll(t, repo, "feature")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, filepath.Join(repo, "a.md"), "main\n")
	commitAll(t, repo, "main")
	runGit(t, repo, "checkout", "-q", "feature")

	if got, err := r.Rebasing(t.Context()); err != nil || got {
		t.Errorf("Rebasing() before the rebase = %v, %v; want false", got, err)
	}
	_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"rebase", "-q", "main"}}) // conflicts, as it means to
	if got, err := r.Rebasing(t.Context()); err != nil || !got {
		t.Errorf("Rebasing() stopped on a conflict = %v, %v; want true", got, err)
	}
	runGit(t, repo, "rebase", "--abort")
	if got, err := r.Rebasing(t.Context()); err != nil || got {
		t.Errorf("Rebasing() once aborted = %v, %v; want false", got, err)
	}
}

func TestUnmergedInARealConflict(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "a.md"), "feature\n")
	commitAll(t, repo, "feature")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, filepath.Join(repo, "a.md"), "main\n")
	commitAll(t, repo, "main")
	_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"merge", "-q", "feature"}}) // conflicts, as it means to

	got, err := r.Unmerged(t.Context())

	if err != nil || !slices.Equal(got, []string{"a.md"}) {
		t.Errorf("Unmerged() in a conflict = %q, %v; want a.md", got, err)
	}
}

func TestTreesInARealRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: filepath.Join(repo, "sub")}
	writeFile(t, filepath.Join(repo, ".ledger", "record.jsonl"), "committed\n")
	writeFile(t, filepath.Join(repo, "sub", "keep"), "")
	commitAll(t, repo, "one")
	writeFile(t, filepath.Join(repo, ".ledger", "record.jsonl"), "committed\nstaged\n")
	runGit(t, repo, "add", ".ledger/record.jsonl")
	writeFile(t, filepath.Join(repo, ".ledger", "record.jsonl"), "committed\nstaged\nin the working tree\n")
	want := func(p string) bool { return p == ".ledger/record.jsonl" }

	index, err := r.IndexTree(t.Context(), []string{".ledger"}, want)
	if err != nil {
		t.Fatalf("IndexTree() error = %v", err)
	}
	commit, err := r.CommitTree(t.Context(), commitOf(t, r, "HEAD"), []string{".ledger"}, want)
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}

	for _, tt := range []struct {
		tree git.Tree
		name string
		want string
	}{{index, "the index", "committed\nstaged\n"}, {commit, "HEAD", "committed\n"}} {
		got, err := fs.ReadFile(tt.tree, ".ledger/record.jsonl")
		if err != nil || string(got) != tt.want {
			t.Errorf("%s, from a subfolder, holds .ledger/record.jsonl as %q, %v; want %q", tt.name, got, err, tt.want)
		}
	}
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", message)
}

func commitOf(t *testing.T, r git.Repo, rev string) string {
	t.Helper()
	id, ok, err := r.Commit(t.Context(), rev)
	if err != nil || !ok {
		t.Fatalf("Commit(%s) = %v, %v", rev, ok, err)
	}
	return id
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// defaultBase is the default branch's text tip holds, as renumber reads it.
func defaultBase(ctx context.Context, r git.Repo, d git.DefaultBranch, tip string) (git.Branch, bool, error) {
	bases, err := r.DefaultBases(ctx, d, tip)
	if err != nil {
		return git.Branch{}, false, err
	}
	return r.DefaultBase(ctx, bases)
}

func TestTheDefaultBranchIsMasterOrTheOnlyRemotesInARealRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	runGit(t, repo, "checkout", "-q", "-b", "master")
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "remote", "add", "upstream", t.TempDir())
	runGit(t, repo, "update-ref", "refs/remotes/upstream/master", "HEAD")

	got, err := r.DefaultBranch(t.Context())

	want := git.DefaultBranch{Name: "upstream/master", Refs: []git.Branch{{Name: "upstream/master", Commit: commitOf(t, r, "HEAD")}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("DefaultBranch() with master on a remote named upstream, no HEAD set = %+v, %v; want %+v", got, err, want)
	}
}

func TestHooksDirReadsCoreHooksPathAsGitDoes(t *testing.T) {
	repo := realRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	tests := []struct {
		set  string // core.hooksPath; "" for unset
		want string
	}{
		{"", filepath.Join(repo, ".git", "hooks")},
		{".husky", filepath.Join(repo, ".husky")},
		{"~/hooks", filepath.Join(home, "hooks")},
	}
	for _, tt := range tests {
		t.Run("core.hooksPath "+tt.set, func(t *testing.T) {
			if tt.set == "" {
				_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"config", "--unset", "core.hooksPath"}})
			} else {
				runGit(t, repo, "config", "core.hooksPath", tt.set)
			}

			got, err := r.HooksDir(t.Context())

			if err != nil || evalDir(t, got) != evalDir(t, tt.want) {
				t.Errorf("HooksDir() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

// evalDir is path with its folder's links resolved, as a temporary folder
// on macOS is reached through one.
func evalDir(t *testing.T, path string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, filepath.Base(path))
}

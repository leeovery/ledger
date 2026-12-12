//go:build integration

package git_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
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
	if got, err := (git.Repo{Runner: git.Exec{}, Dir: worktree}).MainCheckout(t.Context()); err != nil || got != (git.Main{Path: repo, Branch: "main"}) {
		t.Errorf("MainCheckout() in %s = %+v, %v; want %q", worktree, got, err, repo)
	}
}

func TestMainCheckoutOfARealBareRepositoryOrSeparateGitFolder(t *testing.T) {
	tests := []struct {
		name string
		make func(t *testing.T) string // the repository, returning a linked worktree of it
		want git.Main
	}{
		{"a bare repository", worktreeOfABareRepository, git.Main{Bare: true}},
		{"a bare repository named .git", worktreeOfABareDotGit, git.Main{Bare: true}},
		{"a checkout with a separate git folder", worktreeOfASeparateGitFolder, git.Main{Branch: "main"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worktree := tt.make(t)

			got, err := git.Repo{Runner: git.Exec{}, Dir: worktree}.MainCheckout(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("MainCheckout() = %+v, %v; want %+v, never a git folder", got, err, tt.want)
			}
		})
	}
}

// worktreeOfABareRepository is a linked worktree of a bare repository.
func worktreeOfABareRepository(t *testing.T) string {
	t.Helper()
	isolate(t)
	bare, worktree := filepath.Join(t.TempDir(), "shop.git"), filepath.Join(t.TempDir(), "main")
	runGit(t, filepath.Dir(bare), "init", "-q", "--bare", bare)
	runGit(t, bare, "worktree", "add", "-q", "-b", "main", worktree)
	return worktree
}

// worktreeOfABareDotGit is a linked worktree of a bare repository named
// .git, which git lists by the folder above it.
func worktreeOfABareDotGit(t *testing.T) string {
	t.Helper()
	isolate(t)
	return worktreeOf(t, bareDotGit(t, "trunk"), "feature", "-b", "feature")
}

// worktreeOfASeparateGitFolder is a linked worktree of a checkout made
// with --separate-git-dir, which git lists by its git folder.
func worktreeOfASeparateGitFolder(t *testing.T) string {
	t.Helper()
	isolate(t)
	main, gitDir, worktree := filepath.Join(t.TempDir(), "shop"), filepath.Join(t.TempDir(), "shop.git"), filepath.Join(t.TempDir(), "wt")
	runGit(t, filepath.Dir(main), "init", "-q", "-b", "main", "--separate-git-dir", gitDir, main)
	runGit(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	runGit(t, main, "worktree", "add", "-q", worktree)
	return worktree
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
	runGit(t, repo, "config", "core.hooksPath", ".husky/_")
	if got, ok, err := r.HooksPath(t.Context()); err != nil || !ok || got != ".husky/_" {
		t.Errorf("HooksPath() = %q, %v, %v; want .husky/_", got, ok, err)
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

func TestTreesOfTheRootListTheWholeRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: filepath.Join(repo, "sub")}
	writeFile(t, filepath.Join(repo, "a.md"), "a\n")
	writeFile(t, filepath.Join(repo, "sub", "b.md"), "b\n")
	commitAll(t, repo, "one")
	everything := func(string) bool { return true }

	index, err := r.IndexTree(t.Context(), []string{"."}, everything)
	if err != nil {
		t.Fatalf("IndexTree(.) error = %v", err)
	}
	commit, err := r.CommitTree(t.Context(), commitOf(t, r, "HEAD"), []string{"."}, everything)
	if err != nil {
		t.Fatalf("CommitTree(.) error = %v", err)
	}

	for name, tree := range map[string]git.Tree{"the index": index, "HEAD": commit} {
		a, aErr := fs.ReadFile(tree, "a.md")
		b, bErr := fs.ReadFile(tree, "sub/b.md")
		if string(a) != "a\n" || string(b) != "b\n" || aErr != nil || bErr != nil {
			t.Errorf("%s of ., from a subfolder, holds a.md %q, %v and sub/b.md %q, %v; want both", name, a, aErr, b, bErr)
		}
	}
}

func TestWorkingFilesAreWhatGitSeesInTheWorkingTree(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: filepath.Join(repo, "sub")}
	writeFile(t, filepath.Join(repo, ".gitignore"), "ignored.md\n.cache/\n")
	writeFile(t, filepath.Join(repo, "docs", "tracked.md"), "t\n")
	writeFile(t, filepath.Join(repo, "docs", "gone.md"), "g\n")
	commitAll(t, repo, "one")
	writeFile(t, filepath.Join(repo, "docs", "new.md"), "n\n")
	writeFile(t, filepath.Join(repo, "docs", "ignored.md"), "i\n")
	writeFile(t, filepath.Join(repo, ".cache", "notes.md"), "c\n")
	writeFile(t, filepath.Join(repo, "sub", "b.md"), "b\n")
	if err := os.Remove(filepath.Join(repo, "docs", "gone.md")); err != nil {
		t.Fatal(err)
	}

	got, err := r.WorkingFiles(t.Context(), []string{"docs", ".cache", "sub"})

	want := []string{"docs/gone.md", "docs/new.md", "docs/tracked.md", "sub/b.md"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("WorkingFiles() from a subfolder = %q, %v; want %q: tracked, deleted or not, and untracked but not ignored", got, err, want)
	}
	for p, want := range map[string]bool{"docs/ignored.md": true, ".cache": true, "docs/tracked.md": false, "docs/new.md": false} {
		if got, err := r.Ignored(t.Context(), p); got != want || err != nil {
			t.Errorf("Ignored(%s) = %v, %v; want %v", p, got, err, want)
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

func TestBranchHoldingInARealRepository(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	ctx := t.Context()
	if got, err := r.Holds(ctx, "HEAD", ".ledger.toml"); err != nil || got {
		t.Errorf("Holds(HEAD) before any commit = %v, %v; want false", got, err)
	}
	runGit(t, repo, "checkout", "-q", "-b", "develop")
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "branch", "-q", "old")
	writeFile(t, filepath.Join(repo, "sub", ".ledger.toml"), "format = 1\n")
	commitAll(t, repo, "nested")
	if got, ok, err := r.BranchHolding(ctx, ".ledger.toml"); err != nil || ok {
		t.Errorf("BranchHolding() with the file only in a folder = %+v, %v, %v; want none at the root", got, ok, err)
	}
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 1\n")
	commitAll(t, repo, "set up")
	origin := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, repo, "init", "-q", "--bare", "-b", "develop", origin)
	runGit(t, repo, "remote", "add", "origin", origin)
	runGit(t, repo, "push", "-q", "origin", "develop")
	runGit(t, repo, "checkout", "-q", "old")

	if got, ok, err := r.BranchHolding(ctx, ".ledger.toml"); err != nil || !ok || got != (git.Holder{Branch: "develop"}) {
		t.Errorf("BranchHolding() on a branch from before = %+v, %v, %v; want develop", got, ok, err)
	}
	if err := r.EnsureDefaultBranch(ctx); err == nil || err.Error() != (&git.NoDefaultBranchError{Remote: "origin"}).Error() {
		t.Errorf("EnsureDefaultBranch() with origin holding develop alone, its HEAD unset = %v; want origin's HEAD unset", err)
	}
	runGit(t, repo, "remote", "set-head", "origin", "--auto")
	if err := r.EnsureDefaultBranch(ctx); err != nil {
		t.Errorf("EnsureDefaultBranch() once origin's HEAD is set = %v; want it found", err)
	}
	if got, ok, err := r.BranchHolding(ctx, ".ledger.toml"); err != nil || !ok || got != (git.Holder{Branch: "origin/develop"}) {
		t.Errorf("BranchHolding() once origin's HEAD names develop = %+v, %v, %v; want origin/develop", got, ok, err)
	}
}

func TestDefaultNameInRealRepositories(t *testing.T) {
	tests := []struct {
		name string
		make func(t *testing.T) string // the repository, returning the checkout to ask from
		want string                    // "" for none
	}{
		{name: "git init on master, nothing committed", make: func(t *testing.T) string { return repoOn(t, "master") }, want: "master"},
		{
			name: "a bare repository on trunk, nothing committed at all, from a worktree on feature: HEAD's branch",
			make: func(t *testing.T) string { return worktreeOf(t, bareOn(t, "trunk"), "feature", "-b", "feature") },
			want: "feature",
		},
		{
			name: "a bare repository on trunk, with commits on trunk, from a worktree on feature",
			make: func(t *testing.T) string {
				bare := bareOn(t, "trunk")
				commitAll(t, worktreeOf(t, bare, "trunk"), "one")
				return worktreeOf(t, bare, "feature", "-b", "feature")
			},
			want: "trunk",
		},
		{
			name: "a bare repository named .git, cloned bare on trunk, from a worktree on feature",
			make: func(t *testing.T) string { return worktreeOf(t, bareDotGit(t, "trunk"), "feature", "-b", "feature") },
			want: "trunk",
		},
		{
			name: "a bare repository on an empty master, with commits on main",
			make: func(t *testing.T) string {
				main := worktreeOf(t, bareOn(t, "master"), "main", "-b", "main")
				commitAll(t, main, "one")
				return main
			},
			want: "main",
		},
		{
			name: "a bare repository's HEAD on trunk, a tag named trunk beside it",
			make: func(t *testing.T) string {
				bare := bareOn(t, "trunk")
				trunk := worktreeOf(t, bare, "trunk")
				commitAll(t, trunk, "one")
				runGit(t, trunk, "tag", "trunk")
				return worktreeOf(t, bare, "feature", "-b", "feature")
			},
			want: "trunk",
		},
		{
			name: "origin's HEAD on trunk, a local branch named origin/trunk beside it",
			make: func(t *testing.T) string {
				repo := repoOn(t, "work")
				commitAll(t, repo, "one")
				runGit(t, repo, "remote", "add", "origin", t.TempDir())
				runGit(t, repo, "update-ref", "refs/remotes/origin/trunk", "HEAD")
				runGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
				runGit(t, repo, "branch", "origin/trunk")
				return repo
			},
			want: "trunk",
		},
		{
			name: "trunk alone, with commits and no remote: none",
			make: func(t *testing.T) string {
				repo := repoOn(t, "trunk")
				commitAll(t, repo, "one")
				return repo
			},
			want: "",
		},
		{
			name: "a single-branch clone of feature: none",
			make: func(t *testing.T) string {
				origin := repoOn(t, "main")
				commitAll(t, origin, "one")
				runGit(t, origin, "branch", "feature")
				clone := filepath.Join(resolved(t, t.TempDir()), "clone")
				runGit(t, origin, "clone", "-q", "--single-branch", "--branch", "feature", origin, clone)
				return clone
			},
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			dir := tt.make(t)

			got, named, err := git.Repo{Runner: git.Exec{}, Dir: dir}.DefaultName(t.Context())

			if err != nil || named != (tt.want != "") || got != tt.want {
				t.Errorf("DefaultName() = %q, %v, %v; want %q", got, named, err, tt.want)
			}
		})
	}
}

func TestMainCheckoutAndDefaultNameAgreeABareRepositoryIsBareOnceSparseCheckoutMovesItsConfig(t *testing.T) {
	isolate(t)
	bare := bareOn(t, "trunk")
	commitAll(t, worktreeOf(t, bare, "trunk"), "one")
	feature := worktreeOf(t, bare, "feature", "-b", "feature")
	runGit(t, feature, "sparse-checkout", "init")
	r := git.Repo{Runner: git.Exec{}, Dir: feature}

	main, err := r.MainCheckout(t.Context())
	if err != nil || !main.Bare {
		t.Errorf("MainCheckout() with core.bare in config.worktree = %+v, %v; want bare", main, err)
	}
	if got, _, err := r.DefaultName(t.Context()); err != nil || got != "trunk" {
		t.Errorf("DefaultName() with core.bare in config.worktree = %q, %v; want trunk, its own HEAD's", got, err)
	}
}

// bareDotGit is a bare repository named .git, inside the project's folder,
// cloned bare from a repository on branch with a commit, as git clone
// --bare url proj/.git makes one.
func bareDotGit(t *testing.T, branch string) string {
	t.Helper()
	src := repoOn(t, branch)
	commitAll(t, src, "one")
	bare := filepath.Join(resolved(t, t.TempDir()), "proj", ".git")
	runGit(t, src, "clone", "-q", "--bare", src, bare)
	return bare
}

// repoOn is a new repository on branch, nothing committed.
func repoOn(t *testing.T, branch string) string {
	t.Helper()
	repo := resolved(t, t.TempDir())
	runGit(t, repo, "init", "-q", "-b", branch)
	return repo
}

// bareOn is a new bare repository whose HEAD names branch.
func bareOn(t *testing.T, branch string) string {
	t.Helper()
	bare := filepath.Join(resolved(t, t.TempDir()), "shop.git")
	runGit(t, filepath.Dir(bare), "init", "-q", "--bare", "-b", branch, bare)
	return bare
}

// worktreeOf adds a worktree of the repository at bare, in a folder of the
// name, git worktree add given args, returning its path. Given none, git
// checks out the branch of the folder's name, as yet unborn where nothing
// is committed.
func worktreeOf(t *testing.T, bare, name string, args ...string) string {
	t.Helper()
	worktree := filepath.Join(resolved(t, t.TempDir()), name)
	runGit(t, bare, append(append([]string{"worktree", "add", "-q"}, args...), worktree)...)
	return worktree
}

func TestRunAttachedHandsGitItsStdinAndPassesOnItsOutputAndExit(t *testing.T) {
	repo := realRepo(t)
	var stdout, stderr bytes.Buffer

	code, err := git.Exec{}.RunAttached(t.Context(), git.Attached{
		Dir: repo, Args: []string{"hash-object", "--stdin"}, Stdin: []byte("text\n"), Stdout: &stdout, Stderr: &stderr,
	})

	if err != nil || code != 0 || stdout.String() != "8e27be7d6154a1f68ea9160ef0e18691d20560dc\n" {
		t.Errorf("RunAttached(hash-object) = %d, %v, printing %q; want 0 and the blob's id", code, err, stdout.String())
	}
	stderr.Reset()
	code, err = git.Exec{}.RunAttached(t.Context(), git.Attached{Dir: repo, Args: []string{"cat-file", "-e", "nothing"}, Stdout: &stdout, Stderr: &stderr})
	if err != nil || code != 128 || stderr.Len() == 0 {
		t.Errorf("RunAttached(cat-file of nothing) = %d, %v, saying %q; want git's 128 and its words", code, err, stderr.String())
	}
}

func TestTreesFollowLinksToAFileInTheRepositoryAndSayWhereOthersLead(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "AGENTS.md"), "# Agents\n")
	writeFile(t, filepath.Join(repo, "docs", "guide.md"), "# Guide\n")
	links := map[string]string{
		"CLAUDE.md":  "AGENTS.md",
		"docs/up.md": "../AGENTS.md",
		"chain.md":   "CLAUDE.md", // on to AGENTS.md through CLAUDE.md
		"out.md":     "../outside.md",
		"abs.md":     "/etc/hosts",
		"dir":        "docs",
		"gone.md":    "nowhere.md",
		"loop.md":    "loop2.md",
		"loop2.md":   "loop.md",
	}
	for link, target := range links {
		if err := os.Symlink(target, filepath.Join(repo, link)); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, repo, "add", "-A")
	commitAll(t, repo, "links")
	all := func(string) bool { return true }
	paths := []string{"CLAUDE.md", "docs", "chain.md", "out.md", "abs.md", "dir", "gone.md", "loop.md"}
	trees := map[string]func() (git.Tree, error){
		"the index": func() (git.Tree, error) { return r.IndexTree(t.Context(), paths, all) },
		"a commit":  func() (git.Tree, error) { return r.CommitTree(t.Context(), "HEAD", paths, all) },
	}
	wantLinks := []git.Link{
		{Path: "abs.md", Target: "/etc/hosts", Leads: git.LeadsOutside},
		{Path: "dir", Target: "docs", Leads: git.LeadsToFolder},
		{Path: "gone.md", Target: "nowhere.md", Leads: git.LeadsUnlisted},
		{Path: "loop.md", Target: "loop.md", Leads: git.LeadsOn},
		{Path: "out.md", Target: "../outside.md", Leads: git.LeadsOutside},
	}
	for name, tree := range trees {
		t.Run(name, func(t *testing.T) {
			tree, err := tree()
			if err != nil {
				t.Fatal(err)
			}
			if got := tree.Files(); !slices.Equal(got, []string{"CLAUDE.md", "chain.md", "docs/guide.md", "docs/up.md"}) {
				t.Errorf("Files() = %q, want the links to AGENTS.md as files", got)
			}
			for _, link := range []string{"CLAUDE.md", "chain.md", "docs/up.md"} {
				if got, err := fs.ReadFile(tree, link); err != nil || string(got) != "# Agents\n" || tree.Target(link) != "AGENTS.md" {
					t.Errorf("ReadFile(%s) = %q, %v, target %q; want AGENTS.md's text, and AGENTS.md", link, got, err, tree.Target(link))
				}
			}
			if got := tree.Target("docs/guide.md"); got != "docs/guide.md" {
				t.Errorf("Target(docs/guide.md) = %q, want the file itself", got)
			}
			if got := tree.Links(); !reflect.DeepEqual(got, wantLinks) {
				t.Errorf("Links() = %+v,\nwant %+v", got, wantLinks)
			}
			if !tree.Holds("out.md") || !tree.Holds("dir") {
				t.Errorf("Holds(out.md, dir) = false, want links held though not followed")
			}
		})
	}
}

func TestLFSInstalledIsGitFindingGitLFS(t *testing.T) {
	r := git.Repo{Runner: git.Exec{}, Dir: realRepo(t)}
	gitAt, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gitAt, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	if installed, err := r.LFSInstalled(t.Context()); err != nil || installed {
		t.Errorf("LFSInstalled() with no git-lfs on the PATH = %t, %v; want false", installed, err)
	}
	writeFile(t, filepath.Join(bin, "git-lfs"), "#!/bin/sh\necho git-lfs/3.8.1\n")
	if err := os.Chmod(filepath.Join(bin, "git-lfs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if installed, err := r.LFSInstalled(t.Context()); err != nil || !installed {
		t.Errorf("LFSInstalled() with git-lfs on the PATH = %t, %v; want true", installed, err)
	}
}

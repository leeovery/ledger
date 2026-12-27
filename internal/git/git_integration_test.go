//go:build integration

package git_test

import (
	"bytes"
	"cmp"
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

// isolate keeps the person's own git config out of the run, and git's
// maintenance with it.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// Else a commit or push starts git maintenance detached, which on git
	// 2.54 deletes loose files another git may still be reading.
	global := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, global, "[maintenance]\n\tauto = false\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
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

	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	head := commitOf(t, r, "HEAD")
	if got, err := r.DefaultBranch(ctx); err != nil || !reflect.DeepEqual(got, git.DefaultBranch{Name: "main", Unshared: git.Branch{Name: "main", Commit: head}}) {
		t.Errorf("DefaultBranch() on main, with no remote = %+v, %v; want no refs, the local main being what's checked out, and main unshared", got, err)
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
	if got, err := r.DefaultBases(ctx, d, tip); err != nil || !reflect.DeepEqual(got, []git.Branch{{Name: "origin/main", Commit: head}, {Name: "main", Commit: tip}}) {
		t.Errorf("DefaultBases() with main ahead of origin/main = %+v, %v; want where tip meets each", got, err)
	}
	runGit(t, repo, "checkout", "-q", "main")
	if got, err := r.DefaultBranch(ctx); err != nil || len(got.Refs) != 1 || got.Refs[0].Name != "origin/main" {
		t.Errorf("DefaultBranch() on main = %+v, %v; want origin/main alone", got, err)
	}
	runGit(t, repo, "checkout", "-q", "feature")
	runGit(t, repo, "update-ref", "refs/remotes/origin/trunk", "HEAD")
	runGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")

	if got, err := r.DefaultBranch(ctx); err != nil || got.Name != "origin/trunk" || got.Refs[0] != (git.Branch{Name: "origin/trunk", Commit: tip}) {
		t.Errorf("DefaultBranch() = %+v, %v; want origin/trunk first", got, err)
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

func TestSquashingInARealSquash(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "b.md"), "feature\n")
	commitAll(t, repo, "feature")
	runGit(t, repo, "checkout", "-q", "main")

	runGit(t, repo, "merge", "-q", "--squash", "feature")
	if got, err := r.Squashing(t.Context()); err != nil || !got {
		t.Errorf("Squashing() once git merge --squash has staged the branch = %v, %v; want true", got, err)
	}
	runGit(t, repo, "commit", "-q", "--no-edit")
	if got, err := r.Squashing(t.Context()); err != nil || got {
		t.Errorf("Squashing() once the squash is committed = %v, %v; want false", got, err)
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

func TestTheRulesARealGitIgnoresByAndWhereTheyAreSet(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, ".ledger", "record.jsonl"), "{}\n")
	writeFile(t, filepath.Join(repo, "notes.md"), "tracked\n")
	commitAll(t, repo, "one")
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "# git's own lines\n/.ledger/\n")
	writeFile(t, filepath.Join(repo, ".gitignore"), "*.md\n!keep.md\n")
	writeFile(t, filepath.Join(repo, ".ledger", "now.md"), "n\n")
	writeFile(t, filepath.Join(repo, ".ledger", "keep.md"), "k\n")
	exclude := git.IgnoreRule{Source: ".git/info/exclude", Line: 2, Pattern: "/.ledger/"}
	markdown := git.IgnoreRule{Source: ".gitignore", Line: 1, Pattern: "*.md"}

	if got, ok, err := r.FolderIgnoredBy(t.Context(), ".ledger"); err != nil || !ok || got != exclude {
		t.Errorf("FolderIgnoredBy(.ledger), holding a file git tracks = %+v, %v, %v; want %+v", got, ok, err, exclude)
	}
	if got, err := r.IgnoredFiles(t.Context(), []string{".ledger"}); err != nil || !slices.Equal(got, []string{".ledger/keep.md", ".ledger/now.md"}) {
		t.Errorf("IgnoredFiles(.ledger) = %q, %v; want the two git doesn't track", got, err)
	}
	got, err := r.IgnoredBy(t.Context(), []string{"notes.md", "new.md", "keep.md", "other.txt"})
	if want := map[string]git.IgnoreRule{"new.md": markdown}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("IgnoredBy() = %+v, %v; want %+v: a file tracked, let in by a negated rule, or matched by none, left out", got, err, want)
	}
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "")
	if got, ok, err := r.FolderIgnoredBy(t.Context(), ".ledger"); err != nil || ok {
		t.Errorf("FolderIgnoredBy(.ledger) with no rule for it = %+v, %v, %v; want none", got, ok, err)
	}
}

func TestARealGitNamesTheRuleForAFolderNotYetMade(t *testing.T) {
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), "/.ledger/\n")

	got, ok, err := git.Repo{Runner: git.Exec{}, Dir: repo}.FolderIgnoredBy(t.Context(), ".ledger")

	if want := (git.IgnoreRule{Source: ".git/info/exclude", Line: 1, Pattern: "/.ledger/"}); err != nil || !ok || got != want {
		t.Errorf("FolderIgnoredBy(.ledger), before it is made = %+v, %v, %v; want %+v", got, ok, err, want)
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
		t.Errorf("BranchHolding() with the file only in a folder = %q, %v, %v; want none at the root", got, ok, err)
	}
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 1\n")
	commitAll(t, repo, "set up")
	origin := filepath.Join(t.TempDir(), "origin.git")
	runGit(t, repo, "init", "-q", "--bare", "-b", "develop", origin)
	runGit(t, repo, "remote", "add", "origin", origin)
	runGit(t, repo, "push", "-q", "origin", "develop")
	runGit(t, repo, "checkout", "-q", "old")

	if got, ok, err := r.BranchHolding(ctx, ".ledger.toml"); err != nil || !ok || got != "develop" {
		t.Errorf("BranchHolding() on a branch from before = %q, %v, %v; want develop", got, ok, err)
	}
	runGit(t, repo, "remote", "set-head", "origin", "--auto")
	if got, ok, err := r.BranchHolding(ctx, ".ledger.toml"); err != nil || !ok || got != "origin/develop" {
		t.Errorf("BranchHolding() once origin's HEAD names develop = %q, %v, %v; want origin/develop", got, ok, err)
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

func TestMapGivesALinkListedAsAFileAsTheFileItLeadsToAndNeverALinksTarget(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, ".ledger", "spec.md"), "# Spec\n")
	writeFile(t, filepath.Join(repo, "docs", "plain.md"), "# Plain\n")
	links := map[string]string{
		"docs/page.md":     "../.ledger/spec.md",
		".ledger/out.md":   "../docs/plain.md",
		".ledger/gone.md":  "nowhere.md",
		".ledger/inner.md": "spec.md",
	}
	for link, target := range links {
		if err := os.Symlink(target, filepath.Join(repo, link)); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, repo, "add", "-A")
	commitAll(t, repo, "links")
	tree, err := r.CommitTree(t.Context(), "HEAD", []string{".ledger", "docs"}, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	given := make(map[string]string)

	mapped, err := tree.Map(func(p string, data []byte) ([]byte, error) {
		given[p] += string(data)
		return append([]byte("mapped "), data...), nil
	})

	want := map[string]string{".ledger/spec.md": "# Spec\n# Spec\n# Spec\n", "docs/plain.md": "# Plain\n# Plain\n"}
	if err != nil || !reflect.DeepEqual(given, want) {
		t.Errorf("Map() = %v, giving %q; want each file by the path of the file it holds, %q, and no link's target", err, given, want)
	}
	for p, text := range map[string]string{"docs/page.md": "mapped # Spec\n", ".ledger/out.md": "mapped # Plain\n"} {
		if got, err := fs.ReadFile(mapped, p); err != nil || string(got) != text {
			t.Errorf("the mapped %s = %q, %v; want %q", p, got, err, text)
		}
	}
	if !reflect.DeepEqual(mapped.Links(), tree.Links()) || mapped.Target("docs/page.md") != ".ledger/spec.md" {
		t.Errorf("the mapped tree's links = %+v, docs/page.md leading to %q; want them as the tree's, %+v, and .ledger/spec.md",
			mapped.Links(), mapped.Target("docs/page.md"), tree.Links())
	}
}

func TestGlobalSettingsInARealGit(t *testing.T) {
	repo := realRepo(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	ctx := t.Context()

	if _, ok, err := r.GlobalSetting(ctx, "filter.ledger.required"); err != nil || ok {
		t.Fatalf("GlobalSetting(filter.ledger.required) unset = %v, %v; want none", ok, err)
	}
	for _, value := range []string{"false", "true"} {
		if err := r.SetGlobal(ctx, "filter.ledger.required", value); err != nil {
			t.Fatalf("SetGlobal(filter.ledger.required, %s) error = %v", value, err)
		}
	}
	if got, ok, err := r.GlobalSetting(ctx, "filter.ledger.required"); err != nil || !ok || got != "true" {
		t.Errorf("GlobalSetting(filter.ledger.required) = %q, %v, %v; want true, the value set last", got, ok, err)
	}
	if text, err := os.ReadFile(global); err != nil || !bytes.Contains(text, []byte("required = true")) {
		t.Errorf("the global config reads %q, %v; want it to hold the setting", text, err)
	}
	if res, err := (git.Exec{}).Run(ctx, git.Command{Dir: repo, Args: []string{"config", "--local", "--list"}}); err != nil || bytes.Contains(res.Stdout, []byte("filter.")) {
		t.Errorf("the repository's own config = %q, %v; want the setting only in the global config", res.Stdout, err)
	}
}

func TestGlobalSettingsAreReadInOneGo(t *testing.T) {
	repo := realRepo(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	ctx := t.Context()
	if held, err := r.GlobalSettings(ctx, `^filter\.ledger\.`); err != nil || len(held) != 0 {
		t.Fatalf("GlobalSettings() with no global config = %v, %v; want none", held, err)
	}
	for key, value := range map[string]string{"filter.ledger.process": "'/opt/my ledger' filter", "filter.ledger.required": "true", "diff.ledger.textconv": "cat"} {
		if err := r.SetGlobal(ctx, key, value); err != nil {
			t.Fatal(err)
		}
	}

	held, err := r.GlobalSettings(ctx, `^filter\.ledger\.`)

	want := map[string]string{"filter.ledger.process": "'/opt/my ledger' filter", "filter.ledger.required": "true"}
	if err != nil || !reflect.DeepEqual(held, want) {
		t.Errorf("GlobalSettings(^filter.ledger.) = %v, %v; want %v", held, err, want)
	}
	if err := os.WriteFile(global, []byte("[broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.GlobalSettings(ctx, `^filter\.ledger\.`); err == nil {
		t.Errorf("GlobalSettings() of a global config git can't read = no error, want one")
	}
}

func TestRenormalizeStagesATrackedFileAsItsFilterNowStoresIt(t *testing.T) {
	repo := realRepo(t)
	runGit(t, repo, "config", "filter.upper.clean", "tr a-z A-Z")
	writeFile(t, filepath.Join(repo, "notes", "a.txt"), "quiet\n")
	writeFile(t, filepath.Join(repo, "notes", "b.txt"), "unseen\n")
	runGit(t, repo, "add", "notes/a.txt")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
	writeFile(t, filepath.Join(repo, "notes", ".gitattributes"), "*.txt filter=upper\n")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}

	if err := r.Renormalize(t.Context(), []string{"notes"}); err != nil {
		t.Fatalf("Renormalize(notes) error = %v", err)
	}

	res, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"show", ":notes/a.txt"}})
	if err != nil || string(res.Stdout) != "QUIET\n" {
		t.Errorf("the index holds notes/a.txt as %q, %v; want QUIET, as the filter now stores it", res.Stdout, err)
	}
	listed, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"ls-files", "notes"}})
	if err != nil || string(listed.Stdout) != "notes/a.txt\n" {
		t.Errorf("the index lists %q under notes, %v; want only the file git tracked", listed.Stdout, err)
	}
}

func TestDefaultTipsCountTheRemoteBranchOnlyWhereItsHEADNamesIt(t *testing.T) {
	repo := realRepo(t)
	commitAll(t, repo, "one")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	local := commitOf(t, r, "HEAD")
	runGit(t, repo, "remote", "add", "origin", t.TempDir())
	runGit(t, repo, "checkout", "-q", "--orphan", "planted")
	commitAll(t, repo, "planted")
	remote := commitOf(t, r, "HEAD")
	runGit(t, repo, "update-ref", "refs/remotes/origin/main", remote)

	tips, err := r.DefaultTips(t.Context())
	if want := []git.Branch{{Name: "main", Commit: local}}; err != nil || !reflect.DeepEqual(tips, want) {
		t.Errorf("DefaultTips() with origin's HEAD unset = %+v, %v; want %+v, the local branch alone", tips, err, want)
	}

	runGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	tips, err = r.DefaultTips(t.Context())
	if want := []git.Branch{{Name: "origin/main", Commit: remote}, {Name: "main", Commit: local}}; err != nil || !reflect.DeepEqual(tips, want) {
		t.Errorf("DefaultTips() with origin's HEAD naming main = %+v, %v; want %+v", tips, err, want)
	}
}

func TestStageStagesAFileGitDoesntTrackYet(t *testing.T) {
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, "notes", "a.txt"), "new\n")
	writeFile(t, filepath.Join(repo, "notes", "b.txt"), "left\n")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}

	if err := r.Stage(t.Context(), []string{"notes/a.txt"}); err != nil {
		t.Fatalf("Stage(notes/a.txt) error = %v", err)
	}

	listed, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"ls-files", "notes"}})
	if err != nil || string(listed.Stdout) != "notes/a.txt\n" {
		t.Errorf("the index lists %q under notes, %v; want notes/a.txt alone", listed.Stdout, err)
	}
}

func TestStageRemovedStagesTheRemovalOfAFileGoneFromTheWorkingTree(t *testing.T) {
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, "notes", "a.txt"), "gone\n")
	writeFile(t, filepath.Join(repo, "notes", "b.txt"), "kept\n")
	commitAll(t, repo, "notes")
	if err := os.Remove(filepath.Join(repo, "notes", "a.txt")); err != nil {
		t.Fatal(err)
	}
	r := git.Repo{Runner: git.Exec{}, Dir: repo}

	if err := r.StageRemoved(t.Context(), []string{"notes/a.txt", "notes/never.txt"}); err != nil {
		t.Fatalf("StageRemoved(notes/a.txt, notes/never.txt) error = %v", err)
	}

	listed, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"ls-files", "notes"}})
	if err != nil || string(listed.Stdout) != "notes/b.txt\n" {
		t.Errorf("the index lists %q under notes, %v; want notes/b.txt alone, a.txt's removal staged and never.txt passed over", listed.Stdout, err)
	}
}

func TestStoredInARealRepositoryReadsTheIndexAsEachGitCommandLeavesIt(t *testing.T) {
	repo := realRepo(t)
	stored := git.Repo{Runner: git.Exec{}, Dir: repo}.StoredUnder(".ledger")
	now := filepath.Join(repo, ".ledger", "now.md")
	versions := func() []string {
		t.Helper()
		got, err := stored.Versions(t.Context(), ".ledger/now.md")
		if err != nil {
			t.Fatalf("Versions(.ledger/now.md) error = %v", err)
		}
		out := make([]string, len(got))
		for i, v := range got {
			out[i] = string(v)
		}
		return out
	}
	if got := versions(); len(got) != 0 {
		t.Errorf("Versions() before git stores anything = %q, want none", got)
	}
	writeFile(t, now, "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "checkout", "-q", "-b", "side")
	writeFile(t, now, "side\n")
	commitAll(t, repo, "side")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, now, "two\n")
	runGit(t, repo, "add", "-A")

	if got, want := versions(), []string{"two\n", "one\n"}; !slices.Equal(got, want) {
		t.Errorf("Versions() with a change staged = %q, want %q", got, want)
	}
	commitAll(t, repo, "two")
	_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"merge", "-q", "side"}}) // conflicts, as it means to
	if got, want := versions(), []string{"two\n", "side\n"}; !slices.Equal(got, want) {
		t.Errorf("Versions() in a merge's conflict = %q, want ours, then theirs, %q", got, want)
	}
}

func TestTipsHoldingInARealRepositoryReadsEachDifferentFolderOnce(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, ".ledger", "access", "lee"), "lee\n")
	commitAll(t, repo, "access")
	runGit(t, repo, "branch", "same")
	runGit(t, repo, "checkout", "-q", "-b", "side")
	writeFile(t, filepath.Join(repo, ".ledger", "access", "sam"), "sam\n")
	commitAll(t, repo, "sam")
	runGit(t, repo, "checkout", "-q", "-b", "bare")
	runGit(t, repo, "rm", "-rq", ".ledger")
	commitAll(t, repo, "no access folder")

	got, err := r.TipsHolding(t.Context(), ".ledger/access")

	if want := []string{commitOf(t, r, "main"), commitOf(t, r, "side")}; err != nil || !slices.Equal(got, want) {
		t.Errorf("TipsHolding(.ledger/access) = %q, %v; want main's and side's tips, %q", got, err, want)
	}
}

func TestRunsConfigHooksInARealGit(t *testing.T) {
	repo := realRepo(t)

	got, err := git.Repo{Runner: git.Exec{}, Dir: repo}.RunsConfigHooks(t.Context())

	if err != nil || !got {
		t.Errorf("RunsConfigHooks() in a real git = %v, %v; want true", got, err)
	}
}

func TestLocalSettingsInARealGitAreTheRepositorysOwnInEveryWorktree(t *testing.T) {
	repo := realRepo(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "wt")
	runGit(t, repo, "worktree", "add", "-q", worktree)
	command := `f() { printf '%s\n' "it's \"$1\"" >&2; }; f`
	r := git.Repo{Runner: git.Exec{}, Dir: worktree}
	ctx := t.Context()
	for _, s := range [][2]string{{"hook.ledger-pre-commit.command", command}, {"hook.ledger-pre-commit.event", "pre-commit"}} {
		if err := r.SetLocal(ctx, s[0], s[1]); err != nil {
			t.Fatalf("SetLocal(%s) error = %v", s[0], err)
		}
	}
	if err := r.SetGlobal(ctx, "hook.ledger-pre-push.event", "pre-push"); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"hook.ledger-pre-commit.command": command, "hook.ledger-pre-commit.event": "pre-commit"}
	for _, dir := range []string{repo, worktree} {
		held, err := git.Repo{Runner: git.Exec{}, Dir: dir}.LocalSettings(ctx, `^hook\.ledger-`)
		if err != nil || !reflect.DeepEqual(held, want) {
			t.Errorf("LocalSettings(^hook.ledger-) in %s = %q, %v; want %q, the global setting left out", dir, held, err, want)
		}
	}
	if text, err := os.ReadFile(filepath.Join(repo, ".git", "config")); err != nil || !bytes.Contains(text, []byte(`[hook "ledger-pre-commit"]`)) {
		t.Errorf("the repository's own config reads %q, %v; want it to hold the entry", text, err)
	}
}

func TestChangesSentAreTheCommitsTheRemoteLacksAndTheFilesEachChanged(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	writeFile(t, filepath.Join(repo, ".ledger", "record.jsonl"), "a\n")
	commitAll(t, repo, "pushed")
	runGit(t, repo, "push", "-q", "origin", "main")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	held := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, ".ledger", "sessions", "a day.md"), "b\n")
	writeFile(t, filepath.Join(repo, "README.md"), "c\n")
	commitAll(t, repo, "a session")
	session := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, "README.md"), "d\n")
	commitAll(t, repo, "beyond the record")
	runGit(t, repo, "rm", "-q", ".ledger/record.jsonl")
	writeFile(t, filepath.Join(repo, ".ledger", "now.md"), "e\n")
	commitAll(t, repo, "a deletion")
	tip := commitOf(t, r, "HEAD")
	const zeros = "0000000000000000000000000000000000000000"

	want := []git.Change{
		{Commit: session, Files: []string{".ledger/sessions/a day.md"}},
		{Commit: tip, Files: []string{".ledger/now.md"}},
	}
	for name, from := range map[string]string{"the ref the remote holds": held, "a ref the remote lacks": zeros} {
		got, err := r.ChangesSent(t.Context(), tip, from, "origin", []string{".ledger"})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ChangesSent() pushing to %s = %+v, %v; want %+v", name, got, err, want)
		}
	}
}

func TestChangingFollowsEveryRefButTheStashAndEverySideOfAMergeTheFileIsTheSameOnBothSidesOf(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 6\n")
	commitAll(t, repo, "root")
	root := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "other")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 7\n")
	commitAll(t, repo, "other moves on")
	other := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "feature", "main")
	writeFile(t, filepath.Join(repo, "README.md"), "feature\n")
	commitAll(t, repo, "before")
	before := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 7\n")
	commitAll(t, repo, "feature moves on")
	feature := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 7\n")
	commitAll(t, repo, "main moves on")
	main := commitOf(t, r, "HEAD")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-edit", "feature")
	merge := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 8\n")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "stash", "-q")
	byCommit := func(a, b git.Parented) int { return cmp.Compare(a.Commit, b.Commit) }

	got, err := r.Changing(t.Context(), merge, []string{main}, ".ledger.toml")

	want := []git.Parented{{Commit: feature, Parents: []string{before}}, {Commit: other, Parents: []string{root}}}
	slices.SortFunc(want, byCommit)
	if slices.SortFunc(got, byCommit); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Changing(the merge, not main) = %+v, %v; want %+v: the feature's change beyond main, though the merge takes .ledger.toml from both alike, and the other branch's, but not the stash's", got, err, want)
	}
	if got, err := r.Changing(t.Context(), merge, nil, ".ledger.toml"); err != nil || len(got) != 4 || got[len(got)-1].Commit != root {
		t.Errorf("Changing(the merge) = %+v, %v; want the four changes, the root's last", got, err)
	}
}

func TestChangesSentListsAMergesFilesByWhatItResolved(t *testing.T) {
	repo := realRepo(t)
	runGit(t, repo, "remote", "add", "origin", t.TempDir())
	writeFile(t, filepath.Join(repo, ".ledger", "a.md"), "a\n")
	commitAll(t, repo, "root")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	runGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, ".ledger", "a.md"), "a\nfeature\n")
	commitAll(t, repo, "feature")
	feature := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, filepath.Join(repo, ".ledger", "a.md"), "a\nmain\n")
	writeFile(t, filepath.Join(repo, ".ledger", "c.md"), "c\n")
	commitAll(t, repo, "main")
	main := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "feature")
	if res, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"merge", "-q", "main"}}); err == nil {
		t.Fatalf("git merge main = nil, %s; want the conflict in a.md", res.Stdout)
	}
	writeFile(t, filepath.Join(repo, ".ledger", "a.md"), "a\nfeature\nmain\n")
	commitAll(t, repo, "merge")
	merge := commitOf(t, r, "HEAD")

	got, err := r.ChangesSent(t.Context(), merge, "0000000000000000000000000000000000000000", "origin", []string{".ledger"})

	byCommit := make(map[string][]string)
	for _, c := range got {
		byCommit[c.Commit] = c.Files
	}
	want := map[string][]string{feature: {".ledger/a.md"}, main: {".ledger/a.md", ".ledger/c.md"}, merge: {".ledger/a.md"}}
	if err != nil || len(got) != 3 || !reflect.DeepEqual(byCommit, want) {
		t.Errorf("ChangesSent() of a merge resolving a.md and carrying c.md whole = %+v, %v; want %+v", got, err, want)
	}
}

func TestMergedBranchIsTheOneGitSaysForSure(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "a.md"), "feature\n")
	commitAll(t, repo, "feature")
	runGit(t, repo, "push", "-q", "origin", "feature")
	feature := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "main")
	runGit(t, repo, "tag", "v1", "feature")

	tests := []struct {
		action string
		want   string // "" where git says no branch for sure
	}{
		{"merge feature", "refs/heads/feature"},
		{"merge origin/feature", "refs/remotes/origin/feature"},
		{"merge v1", ""},
		{"merge " + feature, ""},
		{"merge feature main", ""},
		{"pull", "refs/remotes/origin/main"},
		{"pull --no-rebase --no-edit", "refs/remotes/origin/main"},
		{"pull origin feature", "refs/remotes/origin/feature"},
		{"pull --no-rebase origin feature", "refs/remotes/origin/feature"},
		{"pull origin nope", ""},
		{"pull origin", ""},
		{"rebase (pick)", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			if got, err := r.MergedBranch(t.Context(), tt.action); err != nil || got != tt.want {
				t.Errorf("MergedBranch(%q) = %q, %v; want %q", tt.action, got, err, tt.want)
			}
		})
	}

	writeFile(t, filepath.Join(repo, "a.md"), "main\n")
	commitAll(t, repo, "main")
	_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"merge", "-q", "feature"}}) // conflicts, as it means to
	for _, at := range []struct {
		name   string
		branch []string // run before asking, as git branch's arguments
		want   string
	}{
		{"local and remote at MERGE_HEAD", nil, "refs/heads/feature"},
		{"two local branches at MERGE_HEAD", []string{"also", "feature"}, ""},
		{"the remote alone at MERGE_HEAD", []string{"-D", "also", "feature"}, "refs/remotes/origin/feature"},
	} {
		if at.branch != nil {
			runGit(t, repo, append([]string{"branch", "-q"}, at.branch...)...)
		}
		if got, err := r.MergedBranch(t.Context(), "merge feature"); err != nil || got != at.want {
			t.Errorf("MergedBranch() with %s = %q, %v; want %q", at.name, got, err, at.want)
		}
	}
}

func TestTheCommitsAMergeUnderWayJoinsAreMergeHeadsOrThoseTheActionNames(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "a.md"), "feature\n")
	commitAll(t, repo, "feature")
	runGit(t, repo, "push", "-q", "origin", "feature")
	feature := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "other", "main")
	writeFile(t, filepath.Join(repo, "c.md"), "other\n")
	commitAll(t, repo, "other")
	other := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "ahead", "feature")
	writeFile(t, filepath.Join(repo, "e.md"), "ahead\n")
	commitAll(t, repo, "ahead")
	ahead := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "main")
	runGit(t, repo, "tag", "v1", "feature")
	writeFile(t, filepath.Join(repo, "d.md"), "main\n")
	commitAll(t, repo, "main's own")
	main := commitOf(t, r, "HEAD")

	tests := []struct {
		action string
		want   []string // none where git names no commit for sure
	}{
		{"merge feature", []string{feature}},
		{"merge feature ahead", []string{ahead}},
		{"merge v1", []string{feature}},
		{"merge " + feature, []string{feature}},
		{"merge origin/feature", []string{feature}},
		{"merge feature other", []string{feature, other}},
		{"merge feature nowhere", nil},
		{"pull origin feature", []string{feature}},
		{"pull", nil}, // origin/main is behind HEAD, so nothing is merged
		{"rebase (pick)", nil},
		{"", nil},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			got, ok, err := r.MergeSides(t.Context(), tt.action)
			joined := slices.Concat([]string{got.Theirs}, got.Others)
			if err != nil || ok != (tt.want != nil) || (ok && (got.Ours != main || !slices.Equal(joined, tt.want))) {
				t.Errorf("MergeSides(%q) = %+v, %t, %v; want HEAD joining %q", tt.action, got, ok, err, tt.want)
			}
		})
	}

	writeFile(t, filepath.Join(repo, "a.md"), "main\n")
	commitAll(t, repo, "main")
	_, _ = (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"merge", "-q", "feature"}}) // conflicts, as it means to
	if got, ok, err := r.MergeSides(t.Context(), ""); err != nil || !ok || got.Theirs != feature || len(got.Others) != 0 {
		t.Errorf("MergeSides() in a merge stopped in conflict = %+v, %t, %v; want MERGE_HEAD, %s", got, ok, err, feature)
	}
	runGit(t, repo, "merge", "--abort")
	runGit(t, repo, "reset", "-q", "--hard", main)
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-commit", "--no-ff", "v1", "other")
	if got, ok, err := r.MergeSides(t.Context(), ""); err != nil || !ok || got.Theirs != feature || !slices.Equal(got.Others, []string{other}) {
		t.Errorf("MergeSides() in a merge of two branches under way = %+v, %t, %v; want each line of MERGE_HEAD, %s and %s", got, ok, err, feature, other)
	}
}

func TestTheSidesOfAMergeAreHeadAndTheCommitsItJoinsOrAMergeCommitsParents(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	base := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(repo, "b.md"), "feature\n")
	commitAll(t, repo, "feature")
	feature := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "-b", "other", "main")
	writeFile(t, filepath.Join(repo, "c.md"), "other\n")
	commitAll(t, repo, "other")
	other := commitOf(t, r, "HEAD")
	runGit(t, repo, "checkout", "-q", "main")
	writeFile(t, filepath.Join(repo, "a.md"), "main\n")
	commitAll(t, repo, "main")
	main := commitOf(t, r, "HEAD")
	same := func(got, want git.Sides) bool {
		return got.Ours == want.Ours && got.Theirs == want.Theirs && got.Base == want.Base && slices.Equal(got.Others, want.Others)
	}

	if _, merging, err := r.MergeSides(t.Context(), ""); err != nil || merging {
		t.Errorf("MergeSides() with no merge under way = %t, %v; want none", merging, err)
	}
	if got, ok, err := r.MergeSides(t.Context(), "merge feature"); err != nil || !ok || !same(got, git.Sides{Ours: main, Theirs: feature, Base: base}) {
		t.Errorf("MergeSides(merge feature) as pre-merge-commit runs = %+v, %t, %v; want HEAD, feature and their base", got, ok, err)
	}
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-edit", "feature")
	merged := commitOf(t, r, "HEAD")
	if got, ok, err := r.ParentSides(t.Context(), merged); err != nil || !ok || !same(got, git.Sides{Ours: main, Theirs: feature, Base: base}) {
		t.Errorf("ParentSides(the merge) = %+v, %t, %v; want its parents and their base", got, ok, err)
	}
	if _, ok, err := r.ParentSides(t.Context(), main); err != nil || ok {
		t.Errorf("ParentSides(a commit of one parent) = %t, %v; want none", ok, err)
	}
	runGit(t, repo, "reset", "-q", "--hard", main)
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-edit", "feature", "other")
	octopus := commitOf(t, r, "HEAD")
	if got, ok, err := r.ParentSides(t.Context(), octopus); err != nil || !ok || !same(got, git.Sides{Ours: main, Theirs: feature, Others: []string{other}, Base: base}) {
		t.Errorf("ParentSides(an octopus merge) = %+v, %t, %v; want each parent, and where they all parted", got, ok, err)
	}

	baseTree, ours, theirs, err := r.SideTrees(t.Context(), git.Sides{Ours: main, Theirs: feature}, []string{"."})
	if err != nil || len(baseTree.Files()) != 0 || !slices.Equal(ours.Files(), []string{"a.md"}) || !slices.Equal(theirs.Files(), []string{"a.md", "b.md"}) {
		t.Errorf("SideTrees() of sides sharing no base = %q, %q, %q, %v; want none for the base, and each side's files", baseTree.Files(), ours.Files(), theirs.Files(), err)
	}
}

func TestMergesSentAreTheMergeCommitsNoRefOfTheRemoteHolds(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	merge := func(branch, file string) string {
		runGit(t, repo, "checkout", "-q", "-b", branch, "main~0")
		writeFile(t, filepath.Join(repo, file), branch+"\n")
		commitAll(t, repo, branch)
		runGit(t, repo, "checkout", "-q", "main")
		writeFile(t, filepath.Join(repo, "a.md"), branch+" on main\n")
		commitAll(t, repo, "main beside "+branch)
		runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-edit", branch)
		return commitOf(t, r, "HEAD")
	}
	writeFile(t, filepath.Join(repo, "a.md"), "one\n")
	commitAll(t, repo, "one")
	pushed := merge("first", "b.md")
	runGit(t, repo, "push", "-q", "-u", "origin", "main")
	second := merge("second", "c.md")
	third := merge("third", "d.md")
	writeFile(t, filepath.Join(repo, "a.md"), "on top\n")
	commitAll(t, repo, "on top")
	tip := commitOf(t, r, "HEAD")

	got, err := r.MergesSent(t.Context(), tip, pushed)

	if err != nil || !slices.Equal(got, []string{second, third}) {
		t.Errorf("MergesSent() = %q, %v; want the two merges no remote holds, oldest first, %q", got, err, []string{second, third})
	}
	runGit(t, repo, "push", "-q", "origin", "main")
	if got, err := r.MergesSent(t.Context(), tip, "0000000000000000000000000000000000000000"); err != nil || len(got) != 0 {
		t.Errorf("MergesSent() of what origin holds, pushed to a remote that holds nothing = %q, %v; want none, as a remote holds them", got, err)
	}
}

func TestRemoteFetchedIsWhetherTheRepositoryHoldsRefsOfIt(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	runGit(t, repo, "remote", "add", "origin2", remote)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	commitAll(t, repo, "one")
	runGit(t, repo, "push", "-q", "origin2", "main")

	for remote, want := range map[string]bool{"origin2": true, "origin": false, remote: false} {
		if got, err := r.RemoteFetched(t.Context(), remote); err != nil || got != want {
			t.Errorf("RemoteFetched(%s) = %t, %v; want %t", remote, got, err, want)
		}
	}
}

func TestRemoteHoldsWhatItsRefsReach(t *testing.T) {
	repo := realRepo(t)
	remote := realRepo(t)
	runGit(t, remote, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, repo, "remote", "add", "origin", remote)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	commitAll(t, repo, "one")
	one := commitOf(t, r, "HEAD")
	commitAll(t, repo, "two")
	runGit(t, repo, "push", "-q", "origin", "main")
	two := commitOf(t, r, "HEAD")
	commitAll(t, repo, "three")
	three := commitOf(t, r, "HEAD")

	tests := []struct {
		name, remote, commit string
		want                 bool
	}{
		{"a ref's commit", "origin", two, true},
		{"a commit before it", "origin", one, true},
		{"a commit after it", "origin", three, false},
		{"a remote by its URL", remote, one, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := r.RemoteHolds(t.Context(), tt.remote, tt.commit); err != nil || got != tt.want {
				t.Errorf("RemoteHolds(%s) = %t, %v; want %t", tt.name, got, err, tt.want)
			}
		})
	}
}

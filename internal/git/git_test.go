package git_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const locate = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"

func TestLocateReadsTheTopLevelAndTheCommonDir(t *testing.T) {
	fake := gittest.New().Seed(locate, git.Result{Stdout: sample(t, "rev-parse.stdout")}, nil)

	got, err := git.Repo{Runner: fake, Dir: "/work/shop/sub"}.Locate(t.Context())

	want := git.Checkout{TopLevel: "/work/shop", CommonDir: "/work/shop/.git"}
	if err != nil || got != want {
		t.Errorf("Locate() = %+v, %v; want %+v", got, err, want)
	}
	if ran, want := ran(fake), []string{"/work/shop/sub: " + locate}; !slices.Equal(ran, want) {
		t.Errorf("Locate() ran %q, want %q", ran, want)
	}
}

func TestLocateSaysWhenThereIsNoCheckout(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   string
		// inGitFolder is a repository found, but no working tree.
		inGitFolder bool
	}{
		{
			name:   "outside any repository",
			stderr: "not-a-repository.stderr",
			want:   "git rev-parse: fatal: not a git repository (or any of the parent directories): .git",
		},
		{
			name:        "inside a repository's git folder",
			stderr:      "inside-git-dir.stderr",
			want:        "git rev-parse: fatal: this operation must be run in a work tree",
			inGitFolder: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Seed(locate, git.Result{Stderr: sample(t, tt.stderr)}, &gittest.ExitError{Code: 128})

			_, err := git.Repo{Runner: fake}.Locate(t.Context())

			noWorkTree := errors.Is(err, git.ErrNoWorkTree)
			if !errors.Is(err, git.ErrNoCheckout) || noWorkTree != tt.inGitFolder || err.Error() != tt.want {
				t.Errorf("Locate() error = %v, matching git.ErrNoWorkTree %v; want git.ErrNoCheckout, matching git.ErrNoWorkTree %v, saying %q", err, noWorkTree, tt.inGitFolder, tt.want)
			}
		})
	}
}

func TestMainCheckout(t *testing.T) {
	const (
		list     = "worktree list --porcelain"
		worktree = "config --get core.worktree"
	)
	tests := []struct {
		name string
		git  func(fake *gittest.Runner)
		want git.Main
	}{
		{
			name: "an ordinary main checkout",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, string(sample(t, "worktree-list.stdout"))).GitFolder("/work/shop/.git")
			},
			want: git.Main{Path: "/work/shop", Branch: "main"},
		},
		{
			name: "a main checkout on no branch",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, "worktree /work/shop\nHEAD 9395448ecac83e8416ad0c133049aa817db72689\ndetached\n\n"+
					"worktree /work/wt\nHEAD 9395448ecac83e8416ad0c133049aa817db72689\nbranch refs/heads/wt\n").GitFolder("/work/shop/.git")
			},
			want: git.Main{Path: "/work/shop"},
		},
		{
			name: "a bare repository, which has none",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, string(sample(t, "worktree-list-bare.stdout"))).BareRepository("/work/shop.git")
			},
			want: git.Main{Bare: true},
		},
		{
			name: "a bare repository named .git, which git lists by the folder above it",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, "worktree /work/shop\nbare\n\n").BareRepository("/work/shop/.git")
			},
			want: git.Main{Bare: true},
		},
		{
			name: "a git folder listed, core.worktree naming the checkout from it",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, string(sample(t, "worktree-list-git-folder.stdout"))).GitFolder("/work/shop.git").Stdout(worktree, "../shop\n")
			},
			want: git.Main{Path: "/work/shop", Branch: "main"},
		},
		{
			name: "a git folder listed, and no core.worktree",
			git: func(fake *gittest.Runner) {
				fake.Stdout(list, string(sample(t, "worktree-list-git-folder.stdout"))).GitFolder("/work/shop.git").Exit(worktree, 1)
			},
			want: git.Main{Branch: "main"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New()
			tt.git(fake)

			got, err := git.Repo{Runner: fake, Dir: "/work/wt"}.MainCheckout(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("MainCheckout() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestWorktreeOnNamesTheWorktreeWithTheBranchCheckedOut(t *testing.T) {
	fake := gittest.New().Stdout("worktree list --porcelain", string(sample(t, "worktree-list-bare.stdout")))
	repo := git.Repo{Runner: fake, Dir: "/work/feature"}
	tests := []struct {
		branch string
		want   git.Worktree
		ok     bool
	}{
		{"main", git.Worktree{Path: "/work/main", Branch: "main"}, true},
		{"feat", git.Worktree{Path: "/work/feature", Branch: "feat"}, true},
		{"trunk", git.Worktree{}, false},
		{"", git.Worktree{}, false},
	}
	for _, tt := range tests {
		t.Run(cmp.Or(tt.branch, "no branch"), func(t *testing.T) {
			got, ok, err := repo.WorktreeOn(t.Context(), tt.branch)

			if err != nil || got != tt.want || ok != tt.ok {
				t.Errorf("WorktreeOn(%q) = %+v, %v, %v; want %+v, %v", tt.branch, got, ok, err, tt.want, tt.ok)
			}
		})
	}
}

func TestWorktreesReadEachKindGitLists(t *testing.T) {
	fake := gittest.New().Stdout("worktree list --porcelain", string(sample(t, "worktree-list-kinds.stdout")))

	got, err := git.Repo{Runner: fake, Dir: "/work/my shop"}.Worktrees(t.Context())

	want := []git.Worktree{
		{Path: "/work/shop.git", Bare: true},
		{Path: "/work/gone", Branch: "gone", Prunable: true},
		{Path: "/work/locked", Branch: "locked"},
		{Path: "/work/my shop", Branch: "main"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Worktrees() = %+v, %v;\nwant %+v", got, err, want)
	}
}

func TestWorktreesFailOnAListingThatNamesNone(t *testing.T) {
	fake := gittest.New().Stdout("worktree list --porcelain", "")

	if _, err := (git.Repo{Runner: fake}).Worktrees(t.Context()); err == nil {
		t.Error("Worktrees() of an empty listing = nil error, want one")
	}
}

func TestBranchIsTheShortNameOfWhatsCheckedOut(t *testing.T) {
	tests := []struct {
		name string
		git  func(fake *gittest.Runner)
		want string
	}{
		{"on a branch", func(fake *gittest.Runner) { fake.Stdout("symbolic-ref --quiet HEAD", "refs/heads/feature/x\n") }, "feature/x"},
		{"HEAD a commit alone", func(fake *gittest.Runner) { fake.Exit("symbolic-ref --quiet HEAD", 1) }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New()
			tt.git(fake)

			got, err := git.Repo{Runner: fake}.Branch(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Branch() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestLocateSaysWhenGitIsMissing(t *testing.T) {
	fake := gittest.New().Seed(locate, git.Result{}, fmt.Errorf(`exec: "git": %w`, exec.ErrNotFound))

	_, err := git.Repo{Runner: fake}.Locate(t.Context())

	if !errors.Is(err, git.ErrNoGit) {
		t.Errorf("Locate() error = %v, want git.ErrNoGit", err)
	}
}

func TestLocateStopsWhenTheContextHasEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	fake := gittest.New().Seed(locate, git.Result{Stdout: sample(t, "rev-parse.stdout")}, nil)

	_, err := git.Repo{Runner: fake}.Locate(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Locate(cancelled) error = %v, want context.Canceled", err)
	}
}

func TestLocateRefusesOutputItCannotRead(t *testing.T) {
	fake := gittest.New().Stdout(locate, "/work/shop\n")

	_, err := git.Repo{Runner: fake}.Locate(t.Context())

	want := `git rev-parse printed "/work/shop\n", not a checkout's top level and git folder`
	if err == nil || err.Error() != want {
		t.Errorf("Locate() error = %v, want %q", err, want)
	}
}

// ran is each command the fake ran, as its folder and its arguments.
func ran(fake *gittest.Runner) []string {
	var out []string
	for _, c := range fake.Ran() {
		out = append(out, c.Dir+": "+strings.Join(c.Args, " "))
	}
	return out
}

func sample(tb testing.TB, name string) []byte {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

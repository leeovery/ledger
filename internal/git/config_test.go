package git_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	userName     = "config --get user.name"
	setHooksPath = "config --local core.hooksPath .githooks"
	gitDirs      = "rev-parse --path-format=absolute --git-dir --git-common-dir"
)

func TestUserName(t *testing.T) {
	tests := []struct {
		name   string
		fake   *gittest.Runner
		want   string
		wantOK bool
	}{
		{"is user.name where it is set", gittest.New().Seed(userName, git.Result{Stdout: sample(t, "config-user-name.stdout")}, nil), "Lee Overy", true},
		{"is nothing where it is unset", gittest.New().Exit(userName, 1), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.UserName(t.Context())

			if err != nil || got != tt.want || ok != tt.wantOK {
				t.Errorf("UserName() = %q, %v, %v; want %q, %v", got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSetHooksPathSetsItInTheRepositorysOwnConfig(t *testing.T) {
	fake := gittest.New().Stdout(setHooksPath, "")

	err := git.Repo{Runner: fake, Dir: "/work/shop"}.SetHooksPath(t.Context(), ".githooks")

	if ran, want := ran(fake), []string{"/work/shop: " + setHooksPath}; err != nil || !slices.Equal(ran, want) {
		t.Errorf("SetHooksPath(.githooks) ran %q, %v; want %q", ran, err, want)
	}
}

func TestLinked(t *testing.T) {
	tests := []struct {
		name   string
		sample string
		want   bool
	}{
		{"is false in the main checkout", "rev-parse-git-dir.stdout", false},
		{"is true in a worktree git worktree add made", "rev-parse-git-dir-linked.stdout", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Seed(gitDirs, git.Result{Stdout: sample(t, tt.sample)}, nil)

			got, err := git.Repo{Runner: fake}.Linked(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Linked() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestLinkedRefusesOutputItCannotRead(t *testing.T) {
	fake := gittest.New().Stdout(gitDirs, "/work/shop/.git\n")

	_, err := git.Repo{Runner: fake}.Linked(t.Context())

	want := `git rev-parse printed "/work/shop/.git\n", not a checkout's git folder and the one its repository shares`
	if err == nil || err.Error() != want {
		t.Errorf("Linked() error = %v, want %q", err, want)
	}
}

func TestHooksDirIsTheFolderGitRunsHooksFrom(t *testing.T) {
	const gitPathHooks = "rev-parse --path-format=absolute --git-path hooks"
	fake := gittest.New().Seed(gitPathHooks, git.Result{Stdout: sample(t, "git-path-hooks.stdout")}, nil)

	got, err := git.Repo{Runner: fake, Dir: "/work/shop"}.HooksDir(t.Context())

	if err != nil || got != "/work/shop/.husky" {
		t.Errorf("HooksDir() = %q, %v; want /work/shop/.husky", got, err)
	}
}

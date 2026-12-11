package git_test

import (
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
	}{
		{
			name:   "outside any repository",
			stderr: "not-a-repository.stderr",
			want:   "git rev-parse: fatal: not a git repository (or any of the parent directories): .git",
		},
		{
			name:   "inside a repository's git folder",
			stderr: "inside-git-dir.stderr",
			want:   "git rev-parse: fatal: this operation must be run in a work tree",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Seed(locate, git.Result{Stderr: sample(t, tt.stderr)}, &gittest.ExitError{Code: 128})

			_, err := git.Repo{Runner: fake}.Locate(t.Context())

			if !errors.Is(err, git.ErrNoCheckout) || err.Error() != tt.want {
				t.Errorf("Locate() error = %v, want git.ErrNoCheckout saying %q", err, tt.want)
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

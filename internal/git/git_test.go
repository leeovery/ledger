package git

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
)

const locate = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"

func TestLocateReadsTheTopLevelAndTheCommonDir(t *testing.T) {
	fake := newFakeRunner().seed(locate, Result{Stdout: sample(t, "rev-parse.stdout")}, nil)

	got, err := Repo{Runner: fake, Dir: "/work/shop/sub"}.Locate(t.Context())

	want := Checkout{TopLevel: "/work/shop", CommonDir: "/work/shop/.git"}
	if err != nil || got != want {
		t.Errorf("Locate() = %+v, %v; want %+v", got, err, want)
	}
	if ran := []string{"/work/shop/sub: " + locate}; !slices.Equal(fake.ran, ran) {
		t.Errorf("Locate() ran %q, want %q", fake.ran, ran)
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
			fake := newFakeRunner().seed(locate, Result{Stderr: sample(t, tt.stderr)}, errExit128)

			_, err := Repo{Runner: fake}.Locate(t.Context())

			if !errors.Is(err, ErrNoCheckout) || err.Error() != tt.want {
				t.Errorf("Locate() error = %v, want ErrNoCheckout saying %q", err, tt.want)
			}
		})
	}
}

func TestLocateSaysWhenGitIsMissing(t *testing.T) {
	fake := newFakeRunner().seed(locate, Result{}, fmt.Errorf(`exec: "git": %w`, exec.ErrNotFound))

	_, err := Repo{Runner: fake}.Locate(t.Context())

	if !errors.Is(err, ErrNoGit) {
		t.Errorf("Locate() error = %v, want ErrNoGit", err)
	}
}

func TestLocateStopsWhenTheContextHasEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	fake := newFakeRunner().seed(locate, Result{Stdout: sample(t, "rev-parse.stdout")}, nil)

	_, err := Repo{Runner: fake}.Locate(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Locate(cancelled) error = %v, want context.Canceled", err)
	}
}

func TestLocateRefusesOutputItCannotRead(t *testing.T) {
	fake := newFakeRunner().seed(locate, Result{Stdout: []byte("/work/shop\n")}, nil)

	_, err := Repo{Runner: fake}.Locate(t.Context())

	want := `git rev-parse printed "/work/shop\n", not a checkout's top level and git folder`
	if err == nil || err.Error() != want {
		t.Errorf("Locate() error = %v, want %q", err, want)
	}
}

var errExit128 = errors.New("exit status 128")

// fakeRunner answers each git command with what was seeded for its
// arguments, and records each it was asked to run, with its folder.
type fakeRunner struct {
	answers map[string]fakeAnswer
	ran     []string
}

type fakeAnswer struct {
	res Result
	err error
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{answers: make(map[string]fakeAnswer)}
}

func (f *fakeRunner) seed(args string, res Result, err error) *fakeRunner {
	f.answers[args] = fakeAnswer{res: res, err: err}
	return f
}

func (f *fakeRunner) Run(ctx context.Context, dir string, args ...string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	key := strings.Join(args, " ")
	f.ran = append(f.ran, dir+": "+key)
	a, ok := f.answers[key]
	if !ok {
		return Result{}, fmt.Errorf("fake git: nothing seeded for %q", key)
	}
	return a.res, a.err
}

func sample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Package git asks git about the checkout Ledger runs in. It is the only code
// that starts a process.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrNoCheckout is returned, wrapped, when the folder is in no git checkout:
// outside any repository, or inside a repository's own git folder.
var ErrNoCheckout = errors.New("not in a git checkout")

// ErrNoGit is returned, wrapped, when there is no git on the PATH.
var ErrNoGit = errors.New("git is not installed, or not on the PATH")

// Result is what one run of git printed.
type Result struct {
	Stdout, Stderr []byte
}

// Runner runs git with args in dir, or in the process's own folder when dir
// is "". A run that exits other than 0 returns its error with what it printed.
type Runner interface {
	Run(ctx context.Context, dir string, args ...string) (Result, error)
}

// Exec runs the git binary.
type Exec struct{}

// Run runs git, its messages in English and never asking for a password, so
// what it prints reads the same on every machine and no run waits on a person.
func (Exec) Run(ctx context.Context, dir string, args ...string) (Result, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, err
}

// Repo is the checkout git finds from Dir.
type Repo struct {
	Runner Runner
	Dir    string // "" for the process's own folder
}

// Checkout is where a checkout is, and the git folder every worktree of its
// repository shares.
type Checkout struct {
	TopLevel  string
	CommonDir string
}

// Locate finds the checkout holding the folder, as absolute paths. Outside
// one, its error matches ErrNoCheckout.
func (r Repo) Locate(ctx context.Context) (Checkout, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if err != nil {
		return Checkout{}, err
	}
	top, common, _ := strings.Cut(strings.TrimRight(string(out), "\n"), "\n")
	if top == "" || common == "" {
		return Checkout{}, fmt.Errorf("git rev-parse printed %q, not a checkout's top level and git folder", out)
	}
	return Checkout{TopLevel: top, CommonDir: common}, nil
}

// git runs one git command and reads its failure into this package's errors.
func (r Repo) git(ctx context.Context, args ...string) ([]byte, error) {
	res, err := r.Runner.Run(ctx, r.Dir, args...)
	if err == nil {
		return res.Stdout, nil
	}
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), failed(args, res, err))
	}
	return nil, failed(args, res, err)
}

// Error is a git command that failed: what git said, and the run's error.
type Error struct {
	Args   []string
	Stderr string
	Err    error
	class  error // the sentinel the failure was read as, or nil
}

func (e *Error) Error() string {
	said := strings.TrimSpace(e.Stderr)
	if said == "" {
		said = e.Err.Error()
	}
	return fmt.Sprintf("git %s: %s", e.Args[0], said)
}

// Unwrap gives the class the failure was read as, and the run's own error.
func (e *Error) Unwrap() []error {
	if e.class == nil {
		return []error{e.Err}
	}
	return []error{e.class, e.Err}
}

// failed reads what git printed into the class a caller branches on.
func failed(args []string, res Result, err error) *Error {
	e := &Error{Args: args, Stderr: string(res.Stderr), Err: err}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		e.class = ErrNoGit
	case bytes.Contains(res.Stderr, []byte("not a git repository")),
		bytes.Contains(res.Stderr, []byte("must be run in a work tree")):
		e.class = ErrNoCheckout
	}
	return e
}

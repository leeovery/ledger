// Package git asks git about the checkout Ledger runs in. It is the only code
// that starts a process.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoCheckout is returned, wrapped, when the folder is in no git checkout:
// outside any repository, or inside a repository's own git folder.
var ErrNoCheckout = errors.New("not in a git checkout")

// ErrNoGit is returned, wrapped, when there is no git on the PATH.
var ErrNoGit = errors.New("git is not installed, or not on the PATH")

// Command is one run of git: its arguments, the folder it runs in, and what
// it reads on stdin.
type Command struct {
	Dir   string // "" for the process's own folder
	Args  []string
	Stdin []byte // piped afresh on every run; nil for none
}

// Result is what one run of git printed.
type Result struct {
	Stdout, Stderr []byte
}

// Runner runs git. A run that exits other than 0 returns its error with what
// it printed; the error gives the exit code as ExitCode.
type Runner interface {
	Run(ctx context.Context, cmd Command) (Result, error)
}

// Exec runs the git binary.
type Exec struct{}

// Run runs git, its messages in English and never asking for a password, so
// what it prints reads the same on every machine and no run waits on a person.
func (Exec) Run(ctx context.Context, c Command) (Result, error) {
	cmd := exec.CommandContext(ctx, "git", c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = bytes.NewReader(c.Stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, err
}

// Attached is one run of git whose output is the person's to read, such as
// git lfs pre-push's progress: stdin piped, and what it prints going
// straight to Stdout and Stderr as it comes.
type Attached struct {
	Dir            string // "" for the process's own folder
	Args           []string
	Stdin          []byte
	Stdout, Stderr io.Writer
}

// RunAttached runs git attached, in the environment as it is, so a
// credential helper or a prompt works as it would from the shell. Its error
// is git not running at all; a git that ran and failed gives its exit code.
func (Exec) RunAttached(ctx context.Context, a Attached) (int, error) {
	cmd := exec.CommandContext(ctx, "git", a.Args...)
	cmd.Dir = a.Dir
	cmd.Stdin = bytes.NewReader(a.Stdin)
	cmd.Stdout, cmd.Stderr = a.Stdout, a.Stderr
	err := cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 0, fmt.Errorf("git %s: %w", strings.Join(a.Args, " "), err)
	}
	return 0, nil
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

// Linked reports whether the checkout is a linked worktree, one git
// worktree add made, rather than the repository's main checkout.
func (r Repo) Linked(ctx context.Context) (bool, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--git-dir", "--git-common-dir")
	if err != nil {
		return false, err
	}
	own, common, _ := strings.Cut(strings.TrimRight(string(out), "\n"), "\n")
	if own == "" || common == "" {
		return false, fmt.Errorf("git rev-parse printed %q, not a checkout's git folder and the one its repository shares", out)
	}
	return filepath.Clean(own) != filepath.Clean(common), nil
}

// git runs one git command and reads its failure into this package's errors.
func (r Repo) git(ctx context.Context, args ...string) ([]byte, error) {
	return r.gitWith(ctx, nil, args...)
}

// gitWith runs one git command with stdin piped to it, and reads its failure
// into this package's errors.
func (r Repo) gitWith(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	res, err := r.Runner.Run(ctx, Command{Dir: r.Dir, Args: args, Stdin: stdin})
	if err == nil {
		return res.Stdout, nil
	}
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), failed(args, res, err))
	}
	return nil, failed(args, res, err)
}

// query runs a git command that answers no by exiting 1, as rev-parse
// --verify --quiet does: what it printed and true for yes, false for no.
func (r Repo) query(ctx context.Context, args ...string) ([]byte, bool, error) {
	return r.queryWith(ctx, nil, args...)
}

// queryWith is query, with stdin piped to the command.
func (r Repo) queryWith(ctx context.Context, stdin []byte, args ...string) ([]byte, bool, error) {
	out, err := r.gitWith(ctx, stdin, args...)
	if err != nil && ctx.Err() == nil && exitedWith(err, 1) {
		return nil, false, nil
	}
	return out, err == nil, err
}

// exitStatus is a run that ended with an exit code, as exec's ExitError is.
type exitStatus interface {
	error
	ExitCode() int
}

// exitedWith reports whether the run behind err exited with code.
func exitedWith(err error, code int) bool {
	e, ok := errors.AsType[exitStatus](err)
	return ok && e.ExitCode() == code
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

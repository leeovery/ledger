// Package gh asks GitHub's command line, gh, signed in as the person at the
// keyboard, to keep a repository's secrets. It is the only code that runs
// gh.
package gh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrMissing is returned, wrapped, when there is no gh on the PATH.
var ErrMissing = errors.New("gh, GitHub's command line, is not installed, or not on the PATH")

// ErrNoSecret is returned, wrapped, when the secret to delete isn't there.
var ErrNoSecret = errors.New("the repository has no such secret")

// ErrSignedOut is returned, wrapped, when gh is signed in to no account on
// github.com.
var ErrSignedOut = errors.New("gh is not signed in to GitHub")

// Command is one run of gh: its arguments, and what it reads on stdin.
type Command struct {
	Args  []string
	Stdin []byte // piped afresh on every run; nil for none
}

// Result is what one run of gh printed.
type Result struct {
	Stdout, Stderr []byte
}

// Runner runs gh. A run that exits other than 0 returns its error with what
// it printed; the error gives the exit code as ExitCode.
type Runner interface {
	Run(ctx context.Context, cmd Command) (Result, error)
}

// Exec runs the gh binary.
type Exec struct{}

// Run runs gh, its messages in English, never asking anything, and never
// checking for a newer gh, so what it prints reads the same on every
// machine and no run waits on a person.
func (Exec) Run(ctx context.Context, c Command) (Result, error) {
	cmd := exec.CommandContext(ctx, "gh", c.Args...)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	cmd.Stdin = bytes.NewReader(c.Stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, err
}

// CLI keeps a repository's secrets on github.com through gh.
type CLI struct {
	Runner Runner
}

// SignedIn refuses where gh can't be run, its error matching ErrMissing,
// or is signed in to no account on github.com, matching ErrSignedOut, as
// gh auth status exits 1 there.
func (c CLI) SignedIn(ctx context.Context) error {
	_, err := c.gh(ctx, nil, "auth", "status", "--hostname", "github.com")
	if e, ok := errors.AsType[*Error](err); ok && e.class == nil && exitedWith(e.Err, 1) {
		e.class = ErrSignedOut
	}
	return err
}

// SetSecret sets the secret name of repo, as owner/name, to value for
// GitHub Actions, feeding gh value on stdin, so it is never on a command
// line.
func (c CLI) SetSecret(ctx context.Context, repo, name string, value []byte) error {
	_, err := c.gh(ctx, value, "secret", "set", name, "--repo", repo)
	return err
}

// ListSecrets lists the secrets of repo, as owner/name, for GitHub
// Actions, refusing where gh can't, as for a repository it can't see.
func (c CLI) ListSecrets(ctx context.Context, repo string) error {
	_, err := c.gh(ctx, nil, "secret", "list", "--repo", repo)
	return err
}

// DeleteSecret deletes the secret name of repo, as owner/name, from GitHub
// Actions. Where repo has no such secret, its error matches ErrNoSecret, as
// gh exits 1 saying GitHub answered HTTP 404.
func (c CLI) DeleteSecret(ctx context.Context, repo, name string) error {
	_, err := c.gh(ctx, nil, "secret", "delete", name, "--repo", repo)
	if e, ok := errors.AsType[*Error](err); ok && e.class == nil && exitedWith(e.Err, 1) && strings.Contains(e.Stderr, ": HTTP 404: ") {
		e.class = ErrNoSecret
	}
	return err
}

// gh runs one gh command, stdin piped to it, and reads its failure into this
// package's errors.
func (c CLI) gh(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	res, err := c.Runner.Run(ctx, Command{Args: args, Stdin: stdin})
	if err == nil {
		return res.Stdout, nil
	}
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), failed(args, res, err))
	}
	return nil, failed(args, res, err)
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

// Error is a gh command that failed: what gh said, and the run's error.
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
	return fmt.Sprintf("gh %s: %s", strings.Join(e.Args[:2], " "), said)
}

// Unwrap gives the class the failure was read as, and the run's own error.
func (e *Error) Unwrap() []error {
	if e.class == nil {
		return []error{e.Err}
	}
	return []error{e.class, e.Err}
}

// failed reads a run of gh that failed into the class a caller branches on.
func failed(args []string, res Result, err error) *Error {
	e := &Error{Args: args, Stderr: string(res.Stderr), Err: err}
	if errors.Is(err, exec.ErrNotFound) {
		e.class = ErrMissing
	}
	return e
}

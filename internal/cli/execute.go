package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// usageError is a command line Ledger can't act on, found after it parsed.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// shownError is a failure the command has already written as its result,
// such as the problems a check found: Execute shows nothing more of it, and
// exits as for any failure.
type shownError struct{ err error }

func (e shownError) Error() string { return e.err.Error() }
func (e shownError) Unwrap() error { return e.err }

// blockedError is a tool call a Claude Code hook refuses. Claude Code reads
// exit 2 from a PreToolUse hook as blocking the tool, and shows Claude what
// the hook printed on stderr.
type blockedError struct{ err error }

func (e blockedError) Error() string { return e.err.Error() }
func (e blockedError) Unwrap() error { return e.err }

// exitedError is a command Ledger ran on another's behalf failing, having
// said why itself: Ledger exits with its code, as the hook it stands in for
// would have.
type exitedError struct {
	what string
	code int
}

func (e exitedError) Error() string { return fmt.Sprintf("%s exited %d", e.what, e.code) }

// Execute runs root on args, shows any error as the run asks, as JSON on
// stdout with --json or as text on stderr, and returns the process's exit
// code.
func Execute(ctx context.Context, root *cobra.Command, args []string, stdout, stderr io.Writer) int {
	if args == nil {
		args = []string{} // given nil, cobra parses the process's own arguments
	}
	root.SetArgs(args)
	// The parse marker: cobra checks the command, flags and argument count
	// before the root's persistent hook runs, so an error before it is the
	// caller's typing.
	var parsed *cobra.Command
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		parsed = cmd
		return nil
	}
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	// Once the flags parsed, they say whether --json was given: args as
	// written can't tell the flag from a value another flag takes, as in
	// list --area --json.
	asJSON := asksForJSON(args)
	if parsed != nil {
		asJSON = jsonFlag(parsed)
	} else {
		err = usageError{err}
	}
	if ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
		err = errors.Join(ctx.Err(), err) // whatever failed, the run was interrupted
	}
	if _, shown := errors.AsType[shownError](err); shown && ctx.Err() == nil {
		return exitCode(err)
	}
	if asJSON {
		showJSON(stdout, err)
	} else {
		showText(stderr, err)
	}
	return exitCode(err)
}

// exitCode is the one mapping from a run's error to its exit code: 130 for
// an interrupt, 2 for a usage error or a tool a hook blocks, the code of a
// command run on another's behalf that failed, 1 for any other failure. kindOf words the same classes, read in the same order.
func exitCode(err error) int {
	if errors.Is(err, context.Canceled) {
		return 130
	}
	if _, ok := errors.AsType[usageError](err); ok {
		return 2
	}
	if _, ok := errors.AsType[blockedError](err); ok {
		return 2
	}
	if e, ok := errors.AsType[exitedError](err); ok {
		return e.code
	}
	return 1
}

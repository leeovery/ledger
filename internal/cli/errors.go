package cli

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// jsonFlag reports whether the command, its flags parsed, was given --json.
func jsonFlag(cmd *cobra.Command) bool {
	asked, err := cmd.Flags().GetBool("json")
	return err == nil && asked
}

// asksForJSON reads --json from args as written, for a run whose flags
// didn't parse: as true alone, or with "=" and a value strconv.ParseBool
// reads, the last given winning, and nothing after "--". A value it can't
// read leaves the answer as the flags before it left it, so the parser's
// refusal of that value is shown as JSON after an earlier --json, and as
// text otherwise.
func asksForJSON(args []string) bool {
	asked := false
	for _, a := range args {
		if a == "--" {
			break
		}
		name, value, hasValue := strings.Cut(a, "=")
		if name != "--json" {
			continue
		}
		if !hasValue {
			asked = true
			continue
		}
		if b, err := strconv.ParseBool(value); err == nil {
			asked = b
		}
	}
	return asked
}

// showText is the one renderer of errors in text: each line of the message
// as "ledger: <line>", then the fix the error carries on a line of its own.
func showText(w io.Writer, err error) {
	// A failed write to stderr has nowhere left to go.
	for line := range strings.SplitSeq(messageOf(err), "\n") {
		_, _ = fmt.Fprintf(w, "ledger: %s\n", line)
	}
	if fix := fixOf(err); fix != "" {
		_, _ = fmt.Fprintf(w, "fix: %s\n", fix)
	}
}

// showJSON is the one renderer of errors with --json: the run's document,
// holding its failure, on stdout.
func showJSON(w io.Writer, err error) {
	b, _ := json.Marshal(errorDocument{Error: errorBody{ // a struct of strings always encodes
		Kind:    kindOf(err),
		Message: messageOf(err),
		Fix:     fixOf(err),
	}})
	_, _ = fmt.Fprintf(w, "%s\n", b) // a failed write to stdout has nowhere left to go
}

type errorDocument struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// kindOf is the class a script branches on, the exit code's in words, read
// in the exit code's order.
func kindOf(err error) string {
	if errors.Is(err, context.Canceled) {
		return "interrupted"
	}
	if _, ok := errors.AsType[usageError](err); ok {
		return "usage"
	}
	if _, ok := errors.AsType[blockedError](err); ok {
		return "blocked"
	}
	return "failed"
}

// messageOf is the error's words. An interrupt is said as the person did it,
// unless the error words it, with what it left.
func messageOf(err error) string {
	if s, ok := errors.AsType[interruptSayer](err); ok && s.SaysInterrupt() {
		return s.Error()
	}
	if errors.Is(err, context.Canceled) {
		return "interrupted"
	}
	return err.Error()
}

// interruptSayer is an error that can word the interrupt that ended a
// command, with what it left, as a grant taken back.
type interruptSayer interface {
	error
	SaysInterrupt() bool
}

// fixer is an error that says what the person does about it.
type fixer interface {
	error
	Fix() string
}

// fixOf is what the error says to do about it, if anything.
func fixOf(err error) string {
	if f, ok := errors.AsType[fixer](err); ok {
		return f.Fix()
	}
	if unknown, ok := errors.AsType[*record.UnknownNameError](err); ok {
		return unknownNameFix(unknown)
	}
	return ""
}

// unknownNameFix is the command that adds whom unknown names: a contact by
// contact add, the name one shell word, and a person by joining.
func unknownNameFix(unknown *record.UnknownNameError) string {
	if unknown.Contact {
		return "where they're someone outside Ledger whose answer or word the record carries, add them with ledger contact add " + shellword.Quote(unknown.Word)
	}
	return "a person joins with ledger join --name NAME, on their own machine; someone outside Ledger is a contact, added with ledger contact add NAME, and named in ask or from"
}

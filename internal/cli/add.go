package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

// errNoInput is add given nothing on stdin.
var errNoInput = errors.New("add reads one entry, a JSON object, on stdin, and stdin was empty")

func newAddCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Append one entry, read as a JSON object on stdin",
		Long: "Append one entry to the record, read as a JSON object on stdin. Ledger gives it today's date " +
			"and, where it makes one, a new id of its kind, checks it against the record, and prints the new id. " +
			"It takes each person and contact by name or id, in by, for, agreed, ask and from, and stores their ids; " +
			"gives each of Claude's entries this machine's person in with, and a question that names no one this machine's person in for. " +
			"It refuses a name that matches no one, and refuses while this machine's person isn't one of the people: ledger join joins them.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if err := ensureUnlocked(cmd.Context(), deps, p, "add"); err != nil {
				return err
			}
			if err := checker(deps, p).WorkingBeforeFormat7(cmd.Context(), p); err != nil {
				return err
			}
			input, err := io.ReadAll(cmd.InOrStdin())
			if err != nil {
				return fmt.Errorf("read the entry from stdin: %w", err)
			}
			if len(bytes.TrimSpace(input)) == 0 {
				return usageError{errNoInput}
			}
			if err := p.Writable(); err != nil {
				return err
			}
			keyboard, _, err := p.Keyboard(cmd.Context(), deps.Git)
			if err != nil {
				return err
			}
			e, err := p.Adder(deps.Git, deps.Now, deps.NewID, keyboard).Add(cmd.Context(), input)
			if errors.Is(err, record.ErrNotAnObject) {
				return usageError{err}
			}
			if err != nil {
				return err
			}
			if asJSON {
				return writeAddedJSON(deps.Out, e)
			}
			return writeAdded(deps.Out, e, p.Rules().Kinds)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entry as the record holds it, as JSON")
	return cmd
}

// writeAdded prints the id an entry made, or its type and the ids it
// changed.
func writeAdded(w io.Writer, e record.Entry, kinds record.Kinds) error {
	if _, made := kinds.MadeBy(e.Type); made {
		_, err := fmt.Fprintln(w, e.ID)
		return err
	}
	words := []string{string(e.Type)}
	for _, id := range e.About() {
		words = append(words, string(id))
	}
	_, err := fmt.Fprintln(w, strings.Join(words, " "))
	return err
}

func writeAddedJSON(w io.Writer, e record.Entry) error {
	entry, err := record.Encode(e)
	if err != nil {
		return err
	}
	return writeJSON(w, AddResult{Entry: entry})
}

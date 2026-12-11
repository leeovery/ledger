// Package cli is Ledger's command line: each command parses its arguments,
// calls one operation on the record, and writes what it found.
package cli

import (
	"context"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
)

// Deps is what the commands need, built once by run.
type Deps struct {
	// Open finds the project the working folder is in, refusing where it
	// isn't set up; each command but init opens it first.
	Open func(ctx context.Context) (project.Project, error)
	Now  func() time.Time
	Out  io.Writer // data: what a pipe or a script reads
}

// NewRootCommand builds the command tree.
func NewRootCommand(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:   "ledger",
		Short: "Keep a project's design record: its decisions, questions, findings and experiments",
		// Execute's one renderer prints every error, so cobra prints none, and
		// no usage, which would bury the error under it.
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	root.AddCommand(newAddCommand(deps), newShowCommand(deps))
	root.AddCommand(newOverviewCommand(deps))
	root.AddCommand(newAreaCommand(deps))
	root.AddCommand(newListCommand(deps))
	root.AddCommand(newAffectedCommand(deps))
	root.AddCommand(newSearchCommand(deps))
	return root
}

// Package cli is Ledger's command line: each command parses its arguments,
// calls one operation on the record, and writes what it found.
package cli

import (
	"context"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/renumber"
	"github.com/leeovery/ledger/internal/setup"
)

// Deps is what the commands need, built once by run.
type Deps struct {
	// Version is what --version prints: the release's, stamped in by its
	// build.
	Version string
	// Open finds the project the working folder is in, refusing where it
	// isn't set up; each command but setup and init opens it first, but a
	// check of the index or a commit, which locates it.
	Open func(ctx context.Context) (project.Project, error)
	// Locate finds the checkout the working folder is in, reading no
	// settings: a check of the index or a commit reads them from there.
	Locate func(ctx context.Context) (project.Project, error)
	Now    func() time.Time
	Out    io.Writer // data: what a pipe or a script reads
	// ReadFile reads a file a command line names, from the working folder.
	ReadFile    func(name string) ([]byte, error)
	Checker     check.Checker
	Renumberer  renumber.Renumberer
	Initialiser setup.Initialiser
	Guard       claudehooks.Guard
	// Git runs git, for a command that asks it something no operation owns.
	Git git.Runner
	// GitLFS runs Git LFS's commands that git's hooks hand on, such as git
	// lfs pre-push, with their output the person's.
	GitLFS   GitLFS
	Migrator migrate.Migrator
}

// GitLFS runs Git LFS's commands: a run of git attached to the person's
// streams, giving the code it exited with.
type GitLFS interface {
	RunAttached(ctx context.Context, cmd git.Attached) (int, error)
}

// NewRootCommand builds the command tree.
func NewRootCommand(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:   "ledger",
		Short: "Keep a project's design record: its decisions, questions, findings and experiments",
		Long: "Keep a project's design record: its decisions, questions, findings and experiments. " +
			"To start, run ledger setup in the project: it prints the guide Claude follows to set Ledger up.",
		Version: deps.Version,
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
	root.AddCommand(newCheckCommand(deps))
	root.AddCommand(newRefsCommand(deps))
	root.AddCommand(newRenumberCommand(deps))
	root.AddCommand(newSetupCommand(deps))
	root.AddCommand(newInitCommand(deps))
	root.AddCommand(newMigrateCommand(deps))
	root.AddCommand(newAgentCommand(deps))
	root.AddCommand(newHookCommand(deps))
	return root
}

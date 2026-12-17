package cli

import (
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// newFilterCommand is what git runs, through the global git config, to
// store an encrypted record and check it out. Its stdout is git's, so it
// takes no --json, and says why it refuses a file on stderr alone.
func newFilterCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "filter",
		Short: "Seal and open an encrypted record's lines as git stores and checks them out: what git's filter runs",
		Long: "Speak git's long-running filter protocol on stdin and stdout, one process for each git command, as " +
			"filter.ledger.process runs it. Smudge opens each line a key on this machine opens, and leaves the rest as they are, " +
			"never failing: where finding a key fails, it says so once, with the fix, after which any ledger command checks " +
			"the lines out again. " +
			"Clean keeps the ciphertext of each line git already stores, and seals each other plain line with the newest key " +
			"that may seal, refusing a plain line where there is none, so git fails rather than store it.",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Locate(cmd.Context())
			if err != nil {
				return err
			}
			warn := func(err error) { showText(deps.Err, err) }
			process := filter.Process{In: cmd.InOrStdin(), Out: deps.Out, Failed: warn}
			stored := p.Git(deps.Git).StoredUnder(record.Dir)
			return process.Serve(cmd.Context(), &filter.Record{Keys: keyring(deps, p), Stored: stored, Warn: warn,
				AccessFix: project.AccessFix{Older: project.Older(workingFormat(p), p.Writes())}})
		},
	}
}

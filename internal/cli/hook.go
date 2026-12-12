package cli

import (
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
)

// errGuarded is an edit of the record's log, which only ledger add writes.
var errGuarded = errors.New("the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit " + project.LogPath)

func newHookCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Run what Ledger's Claude Code hooks run",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newSessionStartCommand(deps), newGuardCommand(deps))
	return cmd
}

func newSessionStartCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "session-start",
		Short: "Print what ledger agent prints, saying so where the record can't be read, and nothing outside a project set up for Ledger",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			err := writeBriefing(cmd.Context(), deps)
			if errors.Is(err, project.ErrNotSetUp) {
				return nil // the hook never troubles a session in a project without Ledger
			}
			return err
		},
	}
}

func newGuardCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "guard",
		Short: "Refuse a Claude Code tool that would write .ledger/record.jsonl, read from the hook's JSON on stdin",
		Long: "Read Claude Code's PreToolUse JSON on stdin, and exit 2, saying to use ledger add, where the tool's file is a " +
			".ledger/record.jsonl, unless it is being mended by hand: a rebase, merge, cherry-pick or revert under way in its " +
			"repository, the log unmerged in the index, or the log not loading for a reason other than two entries with one id, " +
			"which ledger renumber mends. Otherwise, and for input or a repository it can't read, exit 0 and print nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Input it can't read guards nothing, so the guard's own trouble never blocks a tool.
			input, _ := io.ReadAll(cmd.InOrStdin())
			if deps.Guard.Blocks(cmd.Context(), input) {
				return blockedError{errGuarded}
			}
			return nil
		},
	}
}

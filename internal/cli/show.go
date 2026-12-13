package cli

import (
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newShowCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show ID",
		Short: "Show an entry and its history",
		Long: "Show a decision, question, finding or experiment, and what has happened to it since: " +
			"what replaced or updated it, its agreement, its notes and answer, its keeps, its progress, what relies on it, " +
			"and the specs, live or built, that cite it.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := record.ParseID(args[0])
			if err != nil {
				return usageError{err}
			}
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := p.Rules().Kinds.EntryOf(id); err != nil {
				return usageError{err}
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			h, err := state.History(id)
			if err != nil {
				return err
			}
			specs, err := p.Specs()
			if err != nil {
				return err
			}
			if asJSON {
				r, err := showResult(h)
				if err != nil {
					return err
				}
				r.Specs = specs.Citing(id)
				r.Parts = partIDs(h)
				return writeJSON(deps.Out, r)
			}
			return writeHistory(deps.Out, h, specs.Citing(id))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entry and its history as JSON")
	return cmd
}

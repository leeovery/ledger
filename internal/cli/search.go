package cli

import (
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newSearchCommand(deps Deps) *cobra.Command {
	var asJSON, all bool
	cmd := &cobra.Command{
		Use:   "search WORDS",
		Short: "List the entries in force or open whose text holds every word, in any case",
		Long: "List the entries in force or open whose text holds every word, in any case. " +
			"An entry's text is its prose, with its notes, its answer and its progress. " +
			"With --all, entries replaced, answered, dropped, done or withdrawn are searched too.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			words, err := record.ParseWords(args)
			if err != nil {
				return usageError{err}
			}
			state, err := loadRecord(cmd, deps)
			if err != nil {
				return err
			}
			hs := state.Search(record.Query{Words: words, All: all})
			if asJSON {
				enc := historyEncoder{moves: state.Moves()}
				r := SearchResult{Entries: enc.all(hs)}
				if enc.err != nil {
					return enc.err
				}
				return writeJSON(deps.Out, r)
			}
			out := &lines{w: deps.Out, people: state.Rules().People}
			writeListed(out, hs)
			return out.err
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "search every entry, not only those in force or open")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entries as JSON")
	return cmd
}

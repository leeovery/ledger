package cli

import (
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newListCommand(deps Deps) *cobra.Command {
	var (
		asJSON         bool
		area, who, st  string
		live, unagreed bool
	)
	cmd := &cobra.Command{
		Use:   "list [KIND]",
		Short: "List entries, filtered by kind, area, standing, who answers, status or agreement",
		Long: "List the entries of a kind (decision, question, finding or experiment), or of every kind. " +
			"Filters combine: each one given narrows the list.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := record.Filter{Area: record.Area(area), Live: live, For: record.Person(who), Unagreed: unagreed}
			if len(args) == 1 {
				kind, err := record.DefaultKinds().Parse(args[0])
				if err != nil {
					return usageError{err}
				}
				f.Kind = kind.Prefix
			}
			if st != "" {
				status, err := record.ParseStatus(st)
				if err != nil {
					return usageError{err}
				}
				f.Status = status
			}
			state, err := loadRecord(cmd, deps)
			if err != nil {
				return err
			}
			hs, err := state.List(f)
			if err != nil {
				return err
			}
			if asJSON {
				var enc historyEncoder
				r := ListResult{Entries: enc.all(hs)}
				if enc.err != nil {
					return enc.err
				}
				return writeJSON(deps.Out, r)
			}
			out := &lines{w: deps.Out}
			writeListed(out, hs)
			return out.err
		},
	}
	cmd.Flags().StringVar(&area, "area", "", "only entries in this area")
	cmd.Flags().BoolVar(&live, "open", false, "only what's in force or open: decisions and findings in force, open questions, experiments planned or running")
	cmd.Flags().StringVar(&who, "for", "", "only questions this person answers")
	cmd.Flags().StringVar(&st, "status", "", "only experiments with this status: planned, running, done or dropped")
	cmd.Flags().BoolVar(&unagreed, "unagreed", false, "only Claude's calls in force that the owner hasn't agreed")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entries as JSON")
	return cmd
}

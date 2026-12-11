package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newOverviewCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "overview",
		Short: "Show each area with what's in force, open and running, and what waits on the owner",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			state, err := loadRecord(cmd, deps)
			if err != nil {
				return err
			}
			o := state.Overview()
			if asJSON {
				return writeJSON(deps.Out, overviewResult(o))
			}
			return writeOverview(deps.Out, o)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the overview as JSON")
	return cmd
}

// writeOverview shows a line for each area, counting what stands in it, a
// blank line, then what waits on the owner, by id.
func writeOverview(w io.Writer, o record.Overview) error {
	out := &lines{w: w}
	if len(o.Areas) == 0 {
		out.say("no entries yet")
	}
	for _, a := range o.Areas {
		counts := make([]string, len(a.Parts))
		for i, p := range a.Parts {
			counts[i] = count(len(p.IDs), p.Kind.Name) + " " + summaryHolds(p.Kind)
		}
		out.say("%s: %s", a.Area, strings.Join(counts, ", "))
	}
	waiting := o.Waiting
	out.say("")
	out.say("waiting on %s:", waiting.Owner)
	out.say("open questions for %s: %s", waiting.Owner, idList(record.IDsOf(waiting.Questions)))
	out.say("Claude's calls not agreed: %s", idList(record.IDsOf(waiting.Calls)))
	out.say("affected: %s", idList(record.AffectedIDs(waiting.Affected)))
	return out.err
}

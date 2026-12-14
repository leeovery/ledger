package cli

import (
	"fmt"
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
		out.say("%s: %s", a.Area, summaryCounts(a.Parts))
	}
	out.say("")
	writeWaiting(out, o.Waiting, questionIDs)
	return out.err
}

// summaryCounts words what a summary counts of each kind: "1 decision in
// force, 0 questions open".
func summaryCounts(parts []record.SummaryPart) string {
	counts := make([]string, len(parts))
	for i, p := range parts {
		counts[i] = count(len(p.IDs), p.Kind.Name) + " " + summaryHolds(p.Kind)
	}
	return strings.Join(counts, ", ")
}

// firstWaiting is how many of Claude's calls, and of the affected entries,
// the summary and the overview list by id, so neither line runs to hundreds.
const firstWaiting = 10

// writeWaiting shows what waits on the owner: their open questions, as
// questions words them, then Claude's calls and what is affected, by id.
func writeWaiting(out *lines, w record.Waiting, questions func(*lines, record.Waiting)) {
	out.say("waiting on %s:", w.Owner)
	questions(out, w)
	out.say("Claude's calls not agreed: %s", firstIDs(record.IDsOf(w.Calls), "ledger list --unagreed"))
	out.say("affected: %s", firstIDs(record.AffectedIDs(w.Affected), "ledger affected"))
}

// firstIDs words ids as a list, or none; past firstWaiting of them, as their
// count, the first of them, and the command that lists them all.
func firstIDs(list []record.ID, command string) string {
	if len(list) <= firstWaiting {
		return idList(list)
	}
	return fmt.Sprintf("%d, the first %d: %s; %s lists them all",
		len(list), firstWaiting, strings.Join(ids(list[:firstWaiting]), ", "), command)
}

// questionIDs words the owner's open questions by id.
func questionIDs(out *lines, w record.Waiting) {
	out.say("open questions for %s: %s", w.Owner, idList(record.IDsOf(w.Questions)))
}

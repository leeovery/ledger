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
		Short: "Show each area with what's in force, open and running, and what waits on the person at the keyboard",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			me, known, err := p.Keyboard(cmd.Context(), deps.Git)
			if err != nil {
				return err
			}
			if !known {
				me = ""
			}
			o := state.Overview(me)
			if asJSON {
				return writeJSON(deps.Out, overviewResult(o))
			}
			return writeOverview(deps.Out, o, state.Rules().People)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the overview as JSON")
	return cmd
}

// writeOverview shows a line for each area, counting what stands in it, a
// blank line, then what waits on the person at the keyboard, by id, naming
// them by their current name in people.
func writeOverview(w io.Writer, o record.Overview, people record.People) error {
	out := &lines{w: w, people: people}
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

// writeWaiting shows what waits on the person at the keyboard: their open
// questions, as questions words them, then the calls their sessions made and
// what is affected, by id. Where the machine's person isn't one of the
// people, it says nothing waits on anyone, and how they join.
func writeWaiting(out *lines, w record.Waiting, questions func(*lines, record.Waiting)) {
	if w.On == "" {
		out.say("waiting on: no one, as this machine's person isn't one of the people; ledger join --name NAME joins them")
		out.say("affected: %s", firstIDs(record.AffectedIDs(w.Affected), "ledger affected"))
		return
	}
	out.say("waiting on %s:", out.name(string(w.On)))
	questions(out, w)
	out.say("Claude's calls from their sessions, not agreed: %s", firstIDs(record.IDsOf(w.Calls), "ledger list --unagreed"))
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

// questionIDs words the open questions for the person at the keyboard by
// id.
func questionIDs(out *lines, w record.Waiting) {
	out.say("open questions for %s: %s", out.name(string(w.On)), idList(record.IDsOf(w.Questions)))
}

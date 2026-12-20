package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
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
			me, err := keyboardOf(cmd.Context(), deps, p)
			if err != nil {
				return err
			}
			o := state.Overview(me.waitsOn())
			if asJSON {
				return writeJSON(deps.Out, overviewResult(o))
			}
			return writeOverview(deps.Out, o, state.Rules().People, joining(p))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the overview as JSON")
	return cmd
}

// writeOverview shows a line for each area, counting what stands in it, a
// blank line, then what waits on the person at the keyboard, by id, naming
// them by their current name in people, or, where the machine's person
// isn't one of the people, how they join, as joining says.
func writeOverview(w io.Writer, o record.Overview, people record.People, joining string) error {
	out := &lines{w: w, people: people}
	if len(o.Areas) == 0 {
		out.say("no entries yet")
	}
	for _, a := range o.Areas {
		out.say("%s: %s", a.Area, summaryCounts(a.Parts))
	}
	out.say("")
	writeWaiting(out, o.Waiting, questionIDs, joining, firstListed)
	return out.err
}

// joining is how the machine's person, where they aren't one of the people,
// joins p's record: with ledger join, which, of a record at an older
// format, as a reader opens only one locked here, waits on its migration.
func joining(p project.Project) string {
	if p.Older() {
		return project.JoinWaits
	}
	return "ledger join --name NAME joins them"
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

// firstListed is how many of each long list the summary and the overview
// show: the open questions for the person at the keyboard, Claude's calls
// and the affected entries, so the summary stays under about a page and no
// line runs to hundreds.
const firstListed = 10

// writeWaiting shows what waits on the person at the keyboard, by their bare
// name, even where they have left, which the summary says: their open
// questions, as questions words them, then the calls their sessions made and
// what is affected, by id, the first of each by first. Where the machine's
// person isn't one of the people, it says nothing waits on anyone, and then
// joining, how they join, where it is given; "" where that is said already.
func writeWaiting(out *lines, w record.Waiting, questions func(*lines, record.Waiting), joining string, first int) {
	if w.On == "" {
		noOne := "waiting on: no one, as this machine's person isn't one of the people"
		if joining != "" {
			noOne += "; " + joining
		}
		out.say("%s", noOne)
		out.say("affected: %s", firstIDs(record.AffectedIDs(w.Affected), first, "ledger affected"))
		return
	}
	out.say("waiting on %s:", out.people.Label(string(w.On)))
	questions(out, w)
	out.say("Claude's calls from their sessions, not agreed: %s", firstIDs(record.IDsOf(w.Calls), first, "ledger list --unagreed"))
	out.say("affected: %s", firstIDs(record.AffectedIDs(w.Affected), first, "ledger affected"))
}

// firstIDs words ids as a list, or none; past first of them, as their
// count, the first of them, if any, and the command that lists them all.
func firstIDs(list []record.ID, first int, command string) string {
	switch {
	case len(list) <= first:
		return idList(list)
	case first == 0:
		return fmt.Sprintf("%d; %s lists them all", len(list), command)
	}
	return fmt.Sprintf("%s: %s; %s lists them all", firstOf(len(list), first), strings.Join(ids(list[:first]), ", "), command)
}

// firstOf words how many of a list of total are shown, first of them, at
// least one: "19, the first 10", or "19, the first" where it is one.
func firstOf(total, first int) string {
	if first == 1 {
		return fmt.Sprintf("%d, the first", total)
	}
	return fmt.Sprintf("%d, the first %d", total, first)
}

// questionIDs words the open questions for the person at the keyboard by
// id.
func questionIDs(out *lines, w record.Waiting) {
	out.say("open questions for %s: %s", out.people.Label(string(w.On)), idList(record.IDsOf(w.Questions)))
}

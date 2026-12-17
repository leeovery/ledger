package cli

import (
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

// loadRecord opens the project and replays its record, for a command that
// reads it.
func loadRecord(cmd *cobra.Command, deps Deps) (*record.State, error) {
	p, err := deps.Open(cmd.Context())
	if err != nil {
		return nil, err
	}
	return p.Loader().Load(cmd.Context())
}

// entryLine is an entry as the reads list it, on one line: its id, the mark
// of Claude's call where it is one, its date, then the details given, then
// what it is called.
func entryLine(h record.History, details ...string) string {
	line := string(h.Entry.ID)
	if a := h.Agreement; a != nil && a.ClaudesCall {
		line += " " + record.ClaudesCall
	}
	line += " " + strings.Join(append([]string{string(h.Entry.Date)}, details...), ", ")
	return line + ": " + oneLine(h.Entry.Label())
}

// listedLine is an entry as a list across areas shows it: with its area,
// the contact whose word it records, where it has one, and where it stands.
func (l *lines) listedLine(h record.History) string {
	return entryLine(h, slices.Concat([]string{string(h.Area)}, l.from(h), l.standing(h))...)
}

// from words the contact whose word an entry records, by their current
// name; nothing where it records no one's.
func (l *lines) from(h record.History) []string {
	if from := h.Entry.From; from != "" {
		return []string{"from " + l.name(string(from))}
	}
	return nil
}

// standing words where an entry stands: withdrawn; in force, or what
// replaced it; open and for whom, by their current names, answered, or
// dropped; or its status.
func (l *lines) standing(h record.History) []string {
	switch {
	case h.Withdrawal != nil:
		return []string{"withdrawn"}
	case h.Force != nil:
		return force(h.Force)
	case h.Answering != nil:
		return l.answering(h.Answering)
	case h.Trial != nil:
		return []string{string(h.Trial.Status)}
	}
	return nil
}

func force(f *record.Force) []string {
	if f.ReplacedBy != nil {
		return []string{replacement(f.ReplacedBy.ID, f.Head)}
	}
	out := []string{"in force"}
	if len(f.UpdatedBy) > 0 {
		updaters := make([]string, len(f.UpdatedBy))
		for i, u := range f.UpdatedBy {
			updaters[i] = changed(u.ID, u.Head)
		}
		out = append(out, "updated by "+strings.Join(updaters, ", "))
	}
	return out
}

func (l *lines) answering(a *record.Answering) []string {
	switch {
	case a.Open:
		return []string{"open", l.forWhom(a.For, a.Ask)}
	case a.Answer.Dropped != "":
		return []string{"dropped"}
	}
	return []string{"answered by " + strings.Join(ids(a.Answer.Answered()), ", ")}
}

// forWhom words whom a question is for, and the contact they ask, if any, by
// their current names: "for Lee", "for Lee, ask counsel".
func (l *lines) forWhom(who record.Person, ask record.Contact) string {
	words := "for " + l.name(string(who))
	if ask != "" {
		words += ", ask " + l.name(string(ask))
	}
	return words
}

// replacement words what replaced an entry, and what stands in its place now
// where that is another.
func replacement(by, head record.ID) string {
	return "replaced by " + changed(by, head)
}

// changed words the entry that changed another, and what stands in its
// place now where that is another: "D4", "D4, now D5".
func changed(by, head record.ID) string {
	if head == by {
		return string(by)
	}
	return string(by) + ", now " + string(head)
}

// oneLine is text on one line, each run of spaces and line breaks one space.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// count words a number of things: "1 finding", "3 findings".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// idList words ids as a list, or none.
func idList(list []record.ID) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(ids(list), ", ")
}

// summaryHolds words what an overview counts of a kind.
func summaryHolds(k record.Kind) string {
	switch k.Stands {
	case record.StandingForce:
		return "in force"
	case record.StandingAnswer:
		return "open"
	case record.StandingStatus:
		return "running"
	case record.StandingUnknown:
	}
	return ""
}

// viewHolds words what an area's view shows of a kind.
func viewHolds(k record.Kind) string {
	if k.Stands == record.StandingStatus {
		return "at any status"
	}
	return summaryHolds(k)
}

// writeListed writes each entry on its line, or says none matched.
func writeListed(out *lines, hs []record.History) {
	if len(hs) == 0 {
		out.say("no entries match")
	}
	for _, h := range hs {
		out.say("%s", out.listedLine(h))
	}
}

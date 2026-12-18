package record

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// ResearchDir holds the research reports, from .ledger/.
const ResearchDir = "research"

// ReportNumber reads a research report's number from the start of its file
// name: two digits or more, then a hyphen.
func ReportNumber(name string) (int, bool) {
	digits, _, ok := strings.Cut(name, "-")
	if !ok || len(digits) < 2 || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil && n > 0
}

// ReportID is the id of research report n.
func ReportID(n int) ID {
	return ID(fmt.Sprintf("%s%d", ResearchPrefix, n))
}

// DrawingOn are the histories of the entries that draw on the research
// report with id, in the order made: each naming it in its sources, or with
// evidence a move made it (D4rrfd), and each experiment one of whose
// progress entries does.
func (s *State) DrawingOn(report ID) []History {
	names := func(at int) bool {
		e := s.lines[at].Entry
		return slices.Contains(e.Sources, report) ||
			slices.ContainsFunc(s.moves.Evidence(e), func(v Moved) bool { return v.Changed() && v.Now == string(report) })
	}
	return s.histories(s.pick(func(id ID) bool {
		return names(s.made[id]) || slices.ContainsFunc(s.progress[id], names)
	}))
}

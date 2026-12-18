package record

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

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
// report with id, in the order made: each naming it in its sources, and each
// experiment one of whose progress entries does.
func (s *State) DrawingOn(report ID) []History {
	names := func(at int) bool { return slices.Contains(s.lines[at].Entry.Sources, report) }
	return s.histories(s.pick(func(id ID) bool {
		return names(s.made[id]) || slices.ContainsFunc(s.progress[id], names)
	}))
}

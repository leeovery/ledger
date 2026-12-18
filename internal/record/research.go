package record

import "slices"

// DrawingOn are the histories of the entries that draw on the research
// report with id, in the order made: each naming it in its sources, and each
// experiment one of whose progress entries does.
func (s *State) DrawingOn(report ID) []History {
	names := func(at int) bool { return slices.Contains(s.lines[at].Entry.Sources, report) }
	return s.histories(s.pick(func(id ID) bool {
		return names(s.made[id]) || slices.ContainsFunc(s.progress[id], names)
	}))
}

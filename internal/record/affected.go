package record

// Affected is an entry in force or open that relies on entries since
// replaced.
type Affected struct {
	History History
	Lapsed  []Lapsed // what it relies on that was replaced, in its relies_on's order
}

// Lapsed is an entry relied on that has been replaced: by what, and what
// stands in its place now.
type Lapsed struct {
	ID         ID
	ReplacedBy ID
	Head       ID
}

// Affected are the entries in force or open that rely on something since
// replaced, in the order made.
func (s *State) Affected() []Affected {
	var out []Affected
	for _, id := range s.pick(s.Live) {
		if lapsed := s.lapsed(id); len(lapsed) > 0 {
			out = append(out, Affected{History: s.history(id), Lapsed: lapsed})
		}
	}
	return out
}

// lapsed are the entries id relies on that have been replaced by something
// other than id itself: an entry replacing what it relies on, at once or at
// the end of a line of replacements, stands in its place.
func (s *State) lapsed(id ID) []Lapsed {
	e, _ := s.entry(id)
	var out []Lapsed
	for _, r := range e.ReliesOn {
		if by, ok := s.ReplacedBy(r); ok && s.Head(r) != id {
			out = append(out, Lapsed{ID: r, ReplacedBy: by.ID, Head: s.Head(r)})
		}
	}
	return out
}

// AffectedIDs are the ids of the entries affected.
func AffectedIDs(list []Affected) []ID {
	out := make([]ID, len(list))
	for i, a := range list {
		out[i] = a.History.Entry.ID
	}
	return out
}

package record

// Affected is an entry in force or open that relies on entries since
// replaced.
type Affected struct {
	History History
	Lapsed  []Lapsed // what it rests on now that was replaced, in the order its grounds name them
}

// Lapsed is an entry relied on that has been replaced: by what, and what
// stands in its place now.
type Lapsed struct {
	ID         ID
	ReplacedBy ID
	Head       ID
}

// Affected are the entries in force or open that rest on something since
// replaced, in the order made. What an entry rests on is its latest keep's
// relies_on, else its own.
func (s *State) Affected() []Affected {
	var out []Affected
	for _, id := range s.pick(s.Live) {
		if lapsed := s.lapsed(id); len(lapsed) > 0 {
			out = append(out, Affected{History: s.history(id), Lapsed: lapsed})
		}
	}
	return out
}

// lapsed are the entries id rests on now that have been replaced by
// something other than id itself: an entry replacing what it relies on, at
// once or at the end of a line of replacements, stands in its place.
func (s *State) lapsed(id ID) []Lapsed {
	var out []Lapsed
	for _, r := range s.grounds(id) {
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

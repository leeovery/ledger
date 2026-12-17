package record

// Filter picks the entries List shows. Each field set narrows the list; the
// zero Filter picks every entry but those withdrawn, which no list shows.
type Filter struct {
	Kind     Prefix // only entries of the kind with this prefix
	Area     Area
	Live     bool    // only what is in force or open
	For      Person  // only questions this person answers now
	Ask      Contact // only questions whose person asks this contact now
	Status   Status  // only experiments with this status now
	Unagreed bool    // only Claude's calls in force no one has agreed
}

// List are the entries f picks, in the order made. It refuses an area the
// record doesn't know.
func (s *State) List(f Filter) ([]History, error) {
	matches, err := s.matches(f)
	if err != nil {
		return nil, err
	}
	return s.histories(s.pick(func(id ID) bool {
		for _, match := range matches {
			if !match(id) {
				return false
			}
		}
		return true
	})), nil
}

// matches are a test of an id for each field f sets.
func (s *State) matches(f Filter) ([]func(ID) bool, error) {
	out := []func(ID) bool{func(id ID) bool { return !s.Withdrawn(id) }}
	if f.Kind != "" {
		out = append(out, func(id ID) bool { return id.Prefix() == f.Kind })
	}
	if f.Area != "" {
		if err := s.ensureArea(f.Area); err != nil {
			return nil, err
		}
		out = append(out, func(id ID) bool { return s.area[id] == f.Area })
	}
	if f.For != "" {
		out = append(out, func(id ID) bool { return s.forWho[id] == f.For })
	}
	if f.Ask != "" {
		out = append(out, func(id ID) bool { return s.askWho[id] == f.Ask })
	}
	if f.Status != "" {
		out = append(out, func(id ID) bool { return s.status[id] == f.Status })
	}
	if f.Live {
		out = append(out, s.Live)
	}
	if f.Unagreed {
		out = append(out, s.Unagreed)
	}
	return out, nil
}

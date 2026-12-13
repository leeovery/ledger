package record

import "slices"

// grounds are what id rests on now: its latest keep's relies_on, else its
// own. Every read of what an entry rests on asks it.
func (s *State) grounds(id ID) []ID {
	if keeps := s.keeps[id]; len(keeps) > 0 {
		return s.lines[keeps[len(keeps)-1]].Entry.ReliesOn
	}
	e, _ := s.entry(id)
	return e.ReliesOn
}

// rely lists id among the reliants of each entry it rests on now, in the
// order made.
func (s *State) rely(id ID) {
	for _, r := range s.grounds(id) {
		list := s.reliedOnBy[r]
		at := slices.IndexFunc(list, func(other ID) bool { return s.made[other] > s.made[id] })
		if at < 0 {
			at = len(list)
		}
		s.reliedOnBy[r] = slices.Insert(list, at, id)
	}
}

// unrely takes id from the reliants of each entry it rests on now.
func (s *State) unrely(id ID) {
	for _, r := range s.grounds(id) {
		s.reliedOnBy[r] = slices.DeleteFunc(s.reliedOnBy[r], func(other ID) bool { return other == id })
	}
}

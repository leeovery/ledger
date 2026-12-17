package record

import "slices"

// SignedOff is the decision that signs off the spec at file, a path from
// .ledger/, live or built: the latest decision in force naming it, by its
// name, in its specs (D2raru). The decision's own words say at which commit
// and whether it was read; this reads neither.
func (s *State) SignedOff(file string) (ID, bool) {
	name, ok := SpecNameOf(file)
	if !ok {
		return "", false
	}
	signing := s.pick(func(id ID) bool {
		e, _ := s.entry(id)
		return e.Type == TypeDecision && s.InForce(id) && slices.Contains(e.Specs, name)
	})
	if len(signing) == 0 {
		return "", false
	}
	return signing[len(signing)-1], true
}

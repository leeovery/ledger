package record

import "slices"

// SignedOff is the decision that signs off the spec at file, a path from
// .ledger/: the latest decision in force naming it in its evidence. The
// decision's own words say at which commit and whether the owner read it;
// this reads neither.
func (s *State) SignedOff(file string) (ID, bool) {
	at, ok := EvidencePath(file)
	if !ok {
		return "", false
	}
	signing := s.pick(func(id ID) bool {
		e, _ := s.entry(id)
		return e.Type == TypeDecision && s.InForce(id) && slices.ContainsFunc(e.Evidence, func(ev string) bool {
			p, ok := EvidencePath(ev)
			return ok && p == at
		})
	})
	if len(signing) == 0 {
		return "", false
	}
	return signing[len(signing)-1], true
}

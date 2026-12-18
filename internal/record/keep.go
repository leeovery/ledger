package record

import "fmt"

// ensureKeep holds a keep to its rules, in order: it keeps an entry in force
// or open, and rests it on entries in force or open, never on itself. Who
// may keep that entry is judged by Speaks.
func (s *State) ensureKeep(e Entry) error {
	if err := s.ensureChanges(e.Type, "keeping", e.ID); err != nil {
		return err
	}
	if !s.Live(e.ID) {
		return fmt.Errorf("keeping %s, which %s: a keep names an entry in force or open", e.ID, s.gone(e.ID))
	}
	for _, r := range e.ReliesOn {
		if err := s.ensureGround(e.ID, r); err != nil {
			return err
		}
	}
	return nil
}

// ensureGround holds what a keep of id rests on, r, to an entry in force or
// open other than id.
func (s *State) ensureGround(id, r ID) error {
	if r == id {
		return fmt.Errorf("relies on %s, the entry it keeps: no entry rests on itself", r)
	}
	if err := s.refersTo(reference{what: "relies on", kinds: s.rules.Kinds.All()}, r); err != nil {
		return err
	}
	if !s.Live(r) {
		return fmt.Errorf("relies on %s, which %s: a keep rests on entries in force or open", r, s.gone(r))
	}
	return nil
}

// gone words why id, an entry the record made, is no longer in force or
// open.
func (s *State) gone(id ID) string {
	if s.Withdrawn(id) {
		return "is withdrawn"
	}
	kind, _ := s.rules.Kinds.Of(id)
	switch kind.Stands {
	case StandingForce:
		by, _ := s.ReplacedBy(id)
		return "is no longer in force, replaced by " + string(by.ID)
	case StandingAnswer:
		return "is answered"
	case StandingStatus:
		return "is " + string(s.status[id])
	case StandingUnknown:
	}
	return "no longer stands"
}

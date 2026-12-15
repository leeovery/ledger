package record

import "fmt"

// ensureKeep holds a keep to its rules, in order: it keeps an entry in force
// or open, by someone who may make that entry, and rests it on entries in
// force or open, never on itself.
func (s *State) ensureKeep(e Entry) error {
	if err := s.ensureChanges(e.Type, "keeping", e.ID); err != nil {
		return err
	}
	if !s.Live(e.ID) {
		return fmt.Errorf("keeping %s, which %s: a keep names an entry in force or open", e.ID, s.gone(e.ID))
	}
	if err := s.ensureKeeper(e); err != nil {
		return err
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

// ensureKeeper holds a keep to the rule on who may replace or update a
// decision, where only Claude's own call is barred: so Claude keeps a
// decision only while it is Claude's call, and anyone else keeps any
// entry. Anyone keeps a question, finding or experiment, as anyone may make
// one.
func (s *State) ensureKeeper(e Entry) error {
	kept, _ := s.entry(e.ID)
	if e.By != Claude || kept.Type != TypeDecision || s.claudesCall(kept) {
		return nil
	}
	whose := kept.By + "'s"
	if kept.By == Claude {
		whose = "agreed by " + s.rules.Owner
	}
	return fmt.Errorf("a keep by Claude names only a call of Claude's own, and %s is %s: someone other than Claude keeps it", e.ID, whose)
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

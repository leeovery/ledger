package record

import (
	"fmt"
	"maps"
	"slices"
)

// Live reports whether id is in force or open: a decision or finding in
// force, a question not yet answered, or an experiment planned or running,
// and none of them withdrawn. Every read that leaves out what no longer
// stands asks it.
func (s *State) Live(id ID) bool {
	if _, made := s.made[id]; !made {
		return false
	}
	kind, _ := s.rules.Kinds.Of(id)
	switch kind.Stands {
	case StandingForce:
		return s.InForce(id)
	case StandingAnswer:
		return s.Open(id)
	case StandingStatus:
		return s.status[id].Ongoing() && !s.Withdrawn(id)
	case StandingUnknown:
	}
	return false
}

// summed reports whether an overview counts id, of kind k: what is in force
// or open, or an experiment running, and never what is withdrawn.
func (s *State) summed(k Kind, id ID) bool {
	if k.Stands == StandingStatus {
		return s.status[id] == StatusRunning && !s.Withdrawn(id)
	}
	return s.Live(id)
}

// shown reports whether an area's view shows id, of kind k: what is in
// force or open, or an experiment at any status, and never what is
// withdrawn.
func (s *State) shown(k Kind, id ID) bool {
	return !s.Withdrawn(id) && (k.Stands == StandingStatus || s.Live(id))
}

// Unagreed reports whether id is Claude's call still in force, so waits on
// the agreement of the person whose session made it, and a page citing it
// marks it.
func (s *State) Unagreed(id ID) bool {
	return s.InForce(id) && s.ClaudesCall(id)
}

// with is whose session made the entry that made id, where it is Claude's.
func (s *State) with(id ID) Person {
	e, _ := s.entry(id)
	return e.With
}

// madeIDs are the ids the record made, in the order made.
func (s *State) madeIDs() []ID {
	var out []ID
	for _, l := range s.lines {
		if l.Entry.makes(s.rules.Kinds) {
			out = append(out, l.Entry.ID)
		}
	}
	return out
}

// pick are the ids the record made that match, in the order made.
func (s *State) pick(match func(ID) bool) []ID {
	var out []ID
	for _, id := range s.madeIDs() {
		if match(id) {
			out = append(out, id)
		}
	}
	return out
}

// Areas are the areas the record's entries are under now, after any retag,
// sorted.
func (s *State) Areas() []Area {
	return slices.Compact(slices.Sorted(maps.Values(s.area)))
}

// ensureArea refuses an area no entry is under.
func (s *State) ensureArea(a Area) error {
	areas := s.Areas()
	if slices.Contains(areas, a) {
		return nil
	}
	if len(areas) == 0 {
		return fmt.Errorf("no entry is in area %q: the record has no entries", a)
	}
	names := make([]string, len(areas))
	for i, area := range areas {
		names[i] = string(area)
	}
	return fmt.Errorf("no entry is in area %q: the areas are %s", a, AndList(names))
}

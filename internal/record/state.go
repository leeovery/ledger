package record

import (
	"fmt"
	"slices"
)

// State is the record replayed: every entry in order, and where each id
// stands. Every read and check asks it, so each rule about where an entry
// stands has this one owner.
type State struct {
	rules      Rules
	lines      []Line
	made       map[ID]int // each id's making entry, by its index in lines
	highest    map[Prefix]int
	replacedBy map[ID]int // the entry that replaced each, by index
	updatedBy  map[ID][]ID
	agreements map[ID][]int // the agree entries naming each, by index
	area       map[ID]Area
	retags     map[ID][]int
	forWho     map[ID]Person
	notes      map[ID][]int
	answers    map[ID]answering
	status     map[ID]Status
	progress   map[ID][]int
	keeps      map[ID][]int
	withdrawn  map[ID]int  // the withdraw entry that took each out, by index
	reliedOnBy map[ID][]ID // the entries resting on each now, in the order made
	parts      map[ID][]ID // the questions naming each in part_of, in the order made
}

// answering is a question's answer, and whom the question was for when it
// came.
type answering struct {
	line   int
	forWho Person
}

func newState(rules Rules) *State {
	return &State{
		rules:      rules,
		made:       make(map[ID]int),
		highest:    make(map[Prefix]int),
		replacedBy: make(map[ID]int),
		updatedBy:  make(map[ID][]ID),
		agreements: make(map[ID][]int),
		area:       make(map[ID]Area),
		retags:     make(map[ID][]int),
		forWho:     make(map[ID]Person),
		notes:      make(map[ID][]int),
		answers:    make(map[ID]answering),
		status:     make(map[ID]Status),
		progress:   make(map[ID][]int),
		keeps:      make(map[ID][]int),
		withdrawn:  make(map[ID]int),
		reliedOnBy: make(map[ID][]ID),
		parts:      make(map[ID][]ID),
	}
}

// Rules are the rules the record was replayed by.
func (s *State) Rules() Rules { return s.rules }

// Lines are every entry, in the order made.
func (s *State) Lines() []Line {
	out := make([]Line, len(s.lines))
	for i, l := range s.lines {
		out[i] = Line{Num: l.Num, Entry: l.Entry.clone()}
	}
	return out
}

// Entry is the entry that made id.
func (s *State) Entry(id ID) (Entry, bool) {
	e, ok := s.entry(id)
	return e.clone(), ok
}

// entry is the entry that made id, sharing its lists with the record: for
// reading inside the package only.
func (s *State) entry(id ID) (Entry, bool) {
	i, ok := s.made[id]
	if !ok {
		return Entry{}, false
	}
	return s.lines[i].Entry, true
}

// NextID is the id the next entry of kind k takes: one past the highest
// its kind has used, so no id is ever used twice. Past the highest an id may
// be, there is none.
func (s *State) NextID(k Kind) (ID, error) {
	highest := s.highest[k.Prefix]
	next := newID(k.Prefix, highest+1)
	if _, err := ParseID(string(next)); err != nil {
		return "", fmt.Errorf("no %s id is left: %s is the highest an id may be", k.Name, newID(k.Prefix, highest))
	}
	return next, nil
}

// InForce reports whether id was made and nothing has replaced or
// withdrawn it.
func (s *State) InForce(id ID) bool {
	_, made := s.made[id]
	_, replaced := s.replacedBy[id]
	return made && !replaced && !s.Withdrawn(id)
}

// Withdrawn reports whether a withdraw entry took id out of force or open.
func (s *State) Withdrawn(id ID) bool {
	_, ok := s.withdrawn[id]
	return ok
}

// Withdrawal is the withdraw entry that took id out, if one did.
func (s *State) Withdrawal(id ID) (Entry, bool) {
	i, ok := s.withdrawn[id]
	if !ok {
		return Entry{}, false
	}
	return s.lines[i].Entry.clone(), true
}

// ReplacedBy is the entry that replaced id, if one did.
func (s *State) ReplacedBy(id ID) (Entry, bool) {
	i, ok := s.replacedBy[id]
	if !ok {
		return Entry{}, false
	}
	return s.lines[i].Entry.clone(), true
}

// Head is what stands in id's place now: the end of its line of
// replacements, or id itself where nothing replaced it, as while it is in
// force or once it is withdrawn.
func (s *State) Head(id ID) ID {
	for {
		i, ok := s.replacedBy[id]
		if !ok {
			return id
		}
		id = s.lines[i].Entry.ID
	}
}

// Agreed reports whether the owner agreed decision id: on the decision, or
// in a later agree entry.
func (s *State) Agreed(id ID) bool {
	e, ok := s.entry(id)
	return ok && s.agreed(e)
}

// agreed is the one rule for whether the owner agreed decision e: on it, or
// in an agree entry, which replay allows only after the decision.
func (s *State) agreed(e Entry) bool {
	return s.agreedOn(e) || len(s.agreements[e.ID]) > 0
}

// agreedOn reports whether the decision's own agreed names the owner.
func (s *State) agreedOn(e Entry) bool {
	return slices.Contains(e.Agreed, s.rules.Owner)
}

// ClaudesCall reports whether id is a decision of Claude's the owner hasn't
// agreed.
func (s *State) ClaudesCall(id ID) bool {
	e, ok := s.entry(id)
	return ok && s.claudesCall(e)
}

// claudesCall is the one rule for whether e is Claude's call: a decision of
// Claude's the owner hasn't agreed.
func (s *State) claudesCall(e Entry) bool {
	return e.Type == TypeDecision && e.By == Claude && !s.agreed(e)
}

// ownersOrAgreed reports whether decision id is the owner's, or agreed.
func (s *State) ownersOrAgreed(id ID) bool {
	e, ok := s.entry(id)
	return ok && (e.By == s.rules.Owner || s.Agreed(id))
}

// For is who answers question id now.
func (s *State) For(id ID) Person { return s.forWho[id] }

// Open reports whether id is a question not yet answered, nor withdrawn.
func (s *State) Open(id ID) bool {
	e, ok := s.entry(id)
	_, answered := s.answers[id]
	return ok && e.Type == TypeQuestion && !answered && !s.Withdrawn(id)
}

// Answer is the answer that closed question id, if one did.
func (s *State) Answer(id ID) (Entry, bool) {
	a, ok := s.answers[id]
	if !ok {
		return Entry{}, false
	}
	return s.lines[a.line].Entry.clone(), true
}

// entries are the entries at these indexes of lines.
func (s *State) entries(at []int) []Entry {
	out := make([]Entry, len(at))
	for i, n := range at {
		out[i] = s.lines[n].Entry.clone()
	}
	return out
}

// lineOf is the line id was made on.
func (s *State) lineOf(id ID) int {
	return s.lines[s.made[id]].Num
}

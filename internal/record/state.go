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
	replacedBy map[ID]int // the entry that replaced each, by index
	updatedBy  map[ID][]ID
	agreements map[ID][]int // the agree entries naming each, by index
	area       map[ID]Area
	retags     map[ID][]int
	forWho     map[ID]Person
	askWho     map[ID]Contact
	notes      map[ID][]int
	assigns    map[ID][]int // the assign entries naming each, by index
	answers    map[ID]answering
	status     map[ID]Status
	progress   map[ID][]int
	keeps      map[ID][]int
	withdrawn  map[ID]int  // the withdraw entry that took each out, by index
	reliedOnBy map[ID][]ID // the entries resting on each now, in the order made
	parts      map[ID][]ID // the questions naming each in part_of, in the order made
	moves      Moves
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
		replacedBy: make(map[ID]int),
		updatedBy:  make(map[ID][]ID),
		agreements: make(map[ID][]int),
		area:       make(map[ID]Area),
		retags:     make(map[ID][]int),
		forWho:     make(map[ID]Person),
		askWho:     make(map[ID]Contact),
		notes:      make(map[ID][]int),
		assigns:    make(map[ID][]int),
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

// Moves are where the paths and commits entries name have moved to.
func (s *State) Moves() Moves { return s.moves.clone() }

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

// drawsForAnID is how many ids add draws for a new entry before it gives
// up: with millions of ids a kind, a source that keeps giving ids the log
// holds is broken, and drawing on would never end.
const drawsForAnID = 100

// freshID is an id for a new entry of kind k that the record doesn't hold,
// drawn from source, again while it gives one the record holds.
func (s *State) freshID(k Kind, source func(Prefix) ID) (ID, error) {
	for range drawsForAnID {
		if id := source(k.Prefix); !s.holds(id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("no %s id is free after %d draws: each was one the record holds", k.Name, drawsForAnID)
}

// holds reports whether an entry made id.
func (s *State) holds(id ID) bool {
	_, ok := s.made[id]
	return ok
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

// Agreed reports whether someone agreed decision id: on the decision, or in
// a later agree entry.
func (s *State) Agreed(id ID) bool {
	e, ok := s.entry(id)
	return ok && s.agreed(e)
}

// agreed is the one rule for whether someone agreed decision e: on it, or
// in an agree entry, which replay allows only after the decision.
func (s *State) agreed(e Entry) bool {
	return s.agreedBefore(e, len(s.lines))
}

// agreedBefore reports whether someone agreed e before the entry at index
// at: on it, or in an agree entry before at.
func (s *State) agreedBefore(e Entry, at int) bool {
	return s.agreedOn(e) || len(s.agreementsBefore(e.ID, at)) > 0
}

// agreementsBefore are the agree entries naming id before the entry at
// index at, by index.
func (s *State) agreementsBefore(id ID, at int) []int {
	all := s.agreements[id]
	if n := slices.IndexFunc(all, func(i int) bool { return i >= at }); n >= 0 {
		return all[:n]
	}
	return all
}

// agreedOn reports whether the decision's own agreed names anyone.
func (s *State) agreedOn(e Entry) bool {
	return len(e.Agreed) > 0
}

// ClaudesCall reports whether id is a decision of Claude's no one has
// agreed.
func (s *State) ClaudesCall(id ID) bool {
	e, ok := s.entry(id)
	return ok && s.claudesCall(e)
}

// claudesCall is the one rule for whether e is Claude's call: a decision of
// Claude's no one has agreed. It waits on the person whose session made it,
// in its with (D2gns6), though anyone may agree it.
func (s *State) claudesCall(e Entry) bool {
	return e.Type == TypeDecision && s.claudesOwn(e, len(s.lines))
}

// claudesOwn is the one rule for whether e, of any kind, is Claude's own
// before the entry at index at: made by Claude, and agreed by no one before
// it. Only such an entry may Claude keep or withdraw on its own (D8ueut).
func (s *State) claudesOwn(e Entry, at int) bool {
	return e.By == Claude && !s.agreedBefore(e, at)
}

// For is who answers question id now.
func (s *State) For(id ID) Person { return s.forWho[id] }

// Ask is the contact whom question id's person asks now, if any.
func (s *State) Ask(id ID) Contact { return s.askWho[id] }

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

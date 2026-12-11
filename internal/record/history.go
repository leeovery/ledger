package record

import (
	"errors"
	"fmt"
)

// ErrNoEntry is returned, wrapped, for an id that names no entry.
var ErrNoEntry = errors.New("no such entry")

// History is an entry and what has happened to it since. Each part that
// doesn't apply to the entry's kind is nil.
type History struct {
	Entry      Entry
	Kind       Kind
	Area       Area    // where it is now, after any retag
	Retags     []Entry // the retags that moved it, in order
	Force      *Force
	Agreement  *Agreement
	Answering  *Answering
	Trial      *Trial
	ReliedOnBy []Reliant
}

// Force is whether a decision or finding is in force.
type Force struct {
	InForce    bool
	ReplacedBy *Entry // the entry that replaced it, if one did
	Head       ID     // what stands in its place now: itself while in force
	UpdatedBy  []ID   // decisions that update it, and leave it in force
}

// Agreement is whether the owner agreed a decision that isn't theirs.
type Agreement struct {
	Owner       Person
	Agreed      bool    // on the decision or in an agree entry
	OnDecision  bool    // the decision's own agreed names the owner
	Agrees      []Entry // later agree entries naming it
	ClaudesCall bool    // Claude's, and not agreed
}

// Answering is who answers a question, and what has been said and done
// about it.
type Answering struct {
	For    Person
	Open   bool
	Notes  []Entry
	Answer *Entry // nil while it is open
}

// Trial is where an experiment stands, and the progress that brought it
// there.
type Trial struct {
	Status   Status
	Progress []Entry
}

// Reliant is an entry that relies on another.
type Reliant struct {
	ID          ID
	ClaudesCall bool
}

// History is the entry id names, with what has happened to it.
func (s *State) History(id ID) (History, error) {
	if id.Prefix() == ResearchPrefix {
		return History{}, fmt.Errorf("%s is a research report, in research/, not an entry", id)
	}
	e, made := s.Entry(id)
	if !made {
		return History{}, fmt.Errorf("%s: %w", id, ErrNoEntry)
	}
	kind, _ := s.rules.Kinds.Of(id)
	h := History{
		Entry:  e,
		Kind:   kind,
		Area:   s.area[id],
		Retags: s.entries(s.retags[id]),
	}
	if kind.changedBy(kind.MadeBy) {
		h.Force = s.force(id)
	}
	if kind.changedBy(TypeAgree) && e.By != s.rules.Owner {
		h.Agreement = &Agreement{
			Owner:       s.rules.Owner,
			Agreed:      s.agreed(e),
			OnDecision:  s.agreedOn(e),
			Agrees:      s.entries(s.agreements[id]),
			ClaudesCall: s.ClaudesCall(id),
		}
	}
	if kind.changedBy(TypeAnswer) {
		h.Answering = s.answering(id)
	}
	if kind.changedBy(TypeProgress) {
		h.Trial = &Trial{Status: s.status[id], Progress: s.entries(s.progress[id])}
	}
	for _, r := range s.reliedOnBy[id] {
		h.ReliedOnBy = append(h.ReliedOnBy, Reliant{ID: r, ClaudesCall: s.ClaudesCall(r)})
	}
	return h, nil
}

func (s *State) force(id ID) *Force {
	f := &Force{InForce: s.InForce(id), Head: s.Head(id), UpdatedBy: s.UpdatedBy(id)}
	if by, ok := s.ReplacedBy(id); ok {
		f.ReplacedBy = &by
	}
	return f
}

func (s *State) answering(id ID) *Answering {
	a := &Answering{For: s.For(id), Open: s.Open(id), Notes: s.entries(s.notes[id])}
	if answer, ok := s.Answer(id); ok {
		a.Answer = &answer
	}
	return a
}

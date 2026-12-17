package record

import (
	"errors"
	"fmt"
	"slices"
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
	Notes      []Entry // on a decision; a question's are in its Answering
	Keeps      []Entry // the keeps restating what it rests on, in order
	Withdrawal *Entry  // the withdraw entry that took it out, if one did
	Force      *Force
	Agreement  *Agreement
	Answering  *Answering
	Trial      *Trial
	ReliedOnBy []Reliant
	Parts      []ID // the questions part of it, in the order made
}

// Force is whether a decision or finding is in force.
type Force struct {
	InForce    bool
	ReplacedBy *Entry    // the entry that replaced it, if one did
	Head       ID        // what stands in its place now: itself while in force, or once withdrawn
	UpdatedBy  []Updater // decisions that update it, and leave it in force
}

// Updater is a decision that updates another, and what stands in its place
// now: itself while in force.
type Updater struct {
	ID   ID
	Head ID
}

// Agreement is who agreed a decision, when it was made or after; and, for
// one of Claude's, whose session made it, on whom it waits while no one has
// agreed it (D2gns6). A decision of a person's no one agreed has none.
type Agreement struct {
	With           Person   // whose session made it, in its with: Claude's alone
	Agreed         bool     // on the decision or in an agree entry
	AgreedWhenMade []Person // who the decision's own agreed names
	Agrees         []Entry  // later agree entries naming it
	ClaudesCall    bool     // Claude's, and not agreed
}

// Answering is who answers a question, whom they ask, and what has been
// said and done about it.
type Answering struct {
	For     Person
	Ask     Contact // a contact the person asks, if any
	Open    bool
	Notes   []Entry
	Assigns []Entry // the assign entries naming it, oldest first
	Answer  *Entry  // nil while it is open, or once withdrawn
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
	if _, err := s.rules.Kinds.EntryOf(id); err != nil {
		return History{}, err
	}
	if _, made := s.made[id]; !made {
		return History{}, fmt.Errorf("%s: %w", id, ErrNoEntry)
	}
	return s.history(id), nil
}

// WithOldID are the histories of the entries whose old id is old, in the
// order made.
func (s *State) WithOldID(old string) []History {
	return s.histories(s.pick(func(id ID) bool {
		e, _ := s.entry(id)
		return e.OldID() == old
	}))
}

// history is the history of id, an id the record made.
func (s *State) history(id ID) History {
	e, _ := s.Entry(id)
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
	if kind.changedBy(TypeAgree) && (e.By == Claude || s.agreed(e)) {
		h.Agreement = &Agreement{
			With:           e.With,
			Agreed:         s.agreed(e),
			AgreedWhenMade: slices.Clone(e.Agreed),
			Agrees:         s.entries(s.agreements[id]),
			ClaudesCall:    s.ClaudesCall(id),
		}
	}
	if kind.changedBy(TypeAnswer) {
		h.Answering = s.answering(id)
	} else if kind.changedBy(TypeNote) {
		h.Notes = s.entries(s.notes[id])
	}
	if kind.changedBy(TypeKeep) {
		h.Keeps = s.entries(s.keeps[id])
	}
	if w, ok := s.Withdrawal(id); ok {
		h.Withdrawal = &w
	}
	if kind.changedBy(TypeProgress) {
		h.Trial = &Trial{Status: s.status[id], Progress: s.entries(s.progress[id])}
	}
	h.Parts = slices.Clone(s.parts[id])
	for _, r := range s.reliedOnBy[id] {
		h.ReliedOnBy = append(h.ReliedOnBy, Reliant{ID: r, ClaudesCall: s.ClaudesCall(r)})
	}
	return h
}

// histories are the histories of ids, ids the record made.
func (s *State) histories(ids []ID) []History {
	out := make([]History, len(ids))
	for i, id := range ids {
		out[i] = s.history(id)
	}
	return out
}

func (s *State) force(id ID) *Force {
	f := &Force{InForce: s.InForce(id), Head: s.Head(id)}
	for _, u := range s.updatedBy[id] {
		f.UpdatedBy = append(f.UpdatedBy, Updater{ID: u, Head: s.Head(u)})
	}
	if by, ok := s.ReplacedBy(id); ok {
		f.ReplacedBy = &by
	}
	return f
}

func (s *State) answering(id ID) *Answering {
	a := &Answering{For: s.For(id), Ask: s.Ask(id), Open: s.Open(id), Notes: s.entries(s.notes[id]), Assigns: s.entries(s.assigns[id])}
	if answer, ok := s.Answer(id); ok {
		a.Answer = &answer
	}
	return a
}

package record

import (
	"cmp"
	"fmt"
	"slices"
)

// Replay replays the log's lines in order, holding each entry to the rules
// as it comes, and stops at the first that breaks one. What an entry names
// in its references is judged afterwards, on the whole record: References.
func Replay(lines []Line, rules Rules) (*State, error) {
	s := newState(rules)
	for _, l := range lines {
		if err := s.Apply(l); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Apply replays one more line. It refuses an entry that breaks a rule, and
// then changes nothing.
func (s *State) Apply(l Line) error {
	if err := s.ensure(l.Entry); err != nil {
		return l.refuse(err)
	}
	s.record(l)
	return nil
}

// ensure checks an entry against the rules that hold in order, on the
// record before it.
func (s *State) ensure(e Entry) error {
	if err := s.ensureNewID(e); err != nil {
		return err
	}
	if err := s.ensureNotSelf(e); err != nil {
		return err
	}
	if err := ensureNoRepeats(e); err != nil {
		return err
	}
	switch e.Type {
	case TypeDecision:
		return s.ensureDecision(e)
	case TypeFinding:
		return s.ensureReplacing(e)
	case TypeNote:
		return s.ensureChanges(e.Type, "a note on", e.ID)
	case TypeAnswer:
		return s.ensureAnswer(e)
	case TypeAssign:
		return s.ensureEach(e.Type, "assigning", e.IDs)
	case TypeAgree:
		return s.ensureAgree(e)
	case TypeExperiment:
		return ensureMove(e.Status, e, e)
	case TypeProgress:
		return s.ensureProgress(e)
	case TypeRetag:
		return s.ensureEach(e.Type, "retag of", e.IDs)
	case TypeKeep:
		return s.ensureKeep(e)
	case TypeWithdraw:
		return s.ensureWithdraw(e)
	case TypeQuestion:
	}
	return nil
}

// ensureNotSelf refuses an entry that names the id it makes.
func (s *State) ensureNotSelf(e Entry) error {
	if !e.makes(s.rules.Kinds) {
		return nil
	}
	refs := append(s.references(e), reference{what: "replaces", ids: e.Replaces}, reference{what: "updates", ids: e.Updates})
	for _, ref := range refs {
		if slices.Contains(ref.ids, e.ID) {
			return fmt.Errorf("%s %s, its own id: no entry names itself", ref.what, e.ID)
		}
	}
	return nil
}

// ensureNoRepeats refuses a list of ids that names one id twice.
func ensureNoRepeats(e Entry) error {
	for _, list := range e.idLists() {
		seen := make(map[ID]bool, len(*list.ids))
		for _, id := range *list.ids {
			if seen[id] {
				return fmt.Errorf("%s names %s twice", list.field, id)
			}
			seen[id] = true
		}
	}
	return nil
}

// ensureNewID refuses an entry that makes an id not of its kind, or one
// already made.
func (s *State) ensureNewID(e Entry) error {
	kind, ok := s.rules.Kinds.MadeBy(e.Type)
	if !ok {
		return nil
	}
	if e.ID.Prefix() != kind.Prefix {
		return fmt.Errorf("%s's id starts %s, so %s is not one", article(kind.Name), kind.Prefix, e.ID)
	}
	if _, taken := s.made[e.ID]; taken {
		return &DuplicateIDError{ID: e.ID, First: s.lineOf(e.ID)}
	}
	return nil
}

// DuplicateIDError is an entry making an id an entry before it made.
type DuplicateIDError struct {
	ID    ID
	First int // the line that made it first
}

func (e *DuplicateIDError) Error() string {
	return fmt.Sprintf("%s is already the id of line %d; after a rebase, ledger renumber gives the branch's own entries the next free ids", e.ID, e.First)
}

// ensureChanges refuses an entry of type t that changes id, where id was
// never made or is of a kind t doesn't change. what words the change.
func (s *State) ensureChanges(t Type, what string, id ID) error {
	if _, made := s.made[id]; !made {
		return fmt.Errorf("%s %s, which does not exist", what, id)
	}
	if kind, _ := s.rules.Kinds.Of(id); !kind.changedBy(t) {
		return fmt.Errorf("%s %s, which is not %s", what, id, names(s.rules.Kinds.changedBy(t)))
	}
	return nil
}

func (s *State) ensureEach(t Type, what string, ids []ID) error {
	for _, id := range ids {
		if err := s.ensureChanges(t, what, id); err != nil {
			return err
		}
	}
	return nil
}

// record applies an entry that passed ensure.
func (s *State) record(l Line) {
	i := len(s.lines)
	s.lines = append(s.lines, l)
	e := l.Entry
	if kind, ok := s.rules.Kinds.MadeBy(e.Type); ok {
		s.made[e.ID] = i
		s.highest[kind.Prefix] = max(s.highest[kind.Prefix], e.ID.Number())
		s.area[e.ID] = e.Area
		s.rely(e.ID)
	}
	for _, r := range e.Replaces {
		s.replacedBy[r] = i
	}
	switch e.Type {
	case TypeDecision:
		for _, u := range e.Updates {
			s.updatedBy[u] = append(s.updatedBy[u], e.ID)
		}
	case TypeQuestion:
		s.forWho[e.ID] = cmp.Or(e.For, s.rules.Owner)
		if e.PartOf != "" {
			s.parts[e.PartOf] = append(s.parts[e.PartOf], e.ID)
		}
	case TypeNote:
		s.notes[e.ID] = append(s.notes[e.ID], i)
	case TypeAnswer:
		s.answers[e.ID] = answering{line: i, forWho: s.forWho[e.ID]}
	case TypeAssign:
		for _, id := range e.IDs {
			s.forWho[id] = e.For
		}
	case TypeAgree:
		for _, id := range e.IDs {
			s.agreements[id] = append(s.agreements[id], i)
		}
	case TypeExperiment:
		s.status[e.ID] = e.Status
	case TypeProgress:
		s.progress[e.ID] = append(s.progress[e.ID], i)
		if e.Status != "" {
			s.status[e.ID] = e.Status
		}
	case TypeRetag:
		for _, id := range e.IDs {
			s.area[id] = e.Area
			s.retags[id] = append(s.retags[id], i)
		}
	case TypeKeep:
		s.unrely(e.ID)
		s.keeps[e.ID] = append(s.keeps[e.ID], i)
		s.rely(e.ID)
	case TypeWithdraw:
		s.withdraw(e.ID, i)
	case TypeFinding:
	}
}

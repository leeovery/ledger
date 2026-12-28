package record

import (
	"errors"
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
	if err := s.ensureWith(e); err != nil {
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
	case TypeRead:
		return ensureSince(e)
	case TypeQuestion, TypeMoved:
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

// ensureWith refuses with on an entry not by Claude: it names whose session
// made one of Claude's entries (D8vx7x). Where the rules require it, it
// refuses one of Claude's entries without it.
func (s *State) ensureWith(e Entry) error {
	switch {
	case e.With != "" && e.By != Claude:
		return fmt.Errorf("with names whose session made an entry of Claude's, and this one is by %s", e.By)
	case e.With == "" && e.By == Claude && s.rules.WithRequired:
		return errors.New("with is missing: each of Claude's entries names the person whose session made it, as ledger add gives it")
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
	if s.holds(e.ID) {
		return &DuplicateIDError{ID: e.ID, First: s.lineOf(e.ID)}
	}
	return nil
}

// DuplicateIDError is an entry making an id an entry before it made: a
// clash, as two branches each giving an entry one id make, once merged.
type DuplicateIDError struct {
	ID    ID
	First int // the line that made it first
}

func (e *DuplicateIDError) Error() string {
	return fmt.Sprintf("%s is already the id of line %d: two entries have one id", e.ID, e.First)
}

// Fix is how a clash is mended, by hand (D121): the entry the default
// branch doesn't hold takes a new id, and its branch's mentions of it in the
// log and the pages go with it. A session file is history, and keeps its
// lines.
func (*DuplicateIDError) Fix() string {
	return "mend the log by hand: give the entry the default branch doesn't hold " + idShape +
		", and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are"
}

// HeldFix is how a clash the default branch holds both entries of is
// mended, as one that reached it past the hooks: either entry takes a new
// id, and the mend, which changes what the default branch holds, skips the
// hooks too.
func (*DuplicateIDError) HeldFix() string {
	return "mend the log by hand: give one of the two " + idShape +
		", change its mentions in the log and the pages to match, leaving each session file's lines as they are, " +
		"and commit and push the mend with --no-verify, because it changes what the default branch holds"
}

// idShape is the id a mend gives an entry, as a fix says it.
const idShape = "an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of " + randomChars

// Makers are, for each id the log's text makes, the lines that make it,
// each without its line break, as ParseLog reads them.
func Makers(text []byte, ks Kinds) (map[ID][]string, error) {
	lines, err := ParseLog(text, ks)
	if err != nil {
		return nil, err
	}
	texts := LineTexts(text)
	made := make(map[ID][]string)
	for _, l := range lines {
		if l.Entry.makes(ks) {
			made[l.Entry.ID] = append(made[l.Entry.ID], texts[l.Num-1])
		}
	}
	return made, nil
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
	if e.makes(s.rules.Kinds) {
		s.made[e.ID] = i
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
		s.forWho[e.ID], s.askWho[e.ID] = e.For, e.Ask
		if e.PartOf != "" {
			s.parts[e.PartOf] = append(s.parts[e.PartOf], e.ID)
		}
	case TypeNote:
		s.notes[e.ID] = append(s.notes[e.ID], i)
	case TypeAnswer:
		s.answers[e.ID] = answering{line: i, forWho: s.forWho[e.ID]}
	case TypeAssign:
		for _, id := range e.IDs {
			s.forWho[id], s.askWho[id] = e.For, e.Ask
			s.assigns[id] = append(s.assigns[id], i)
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
	case TypeMoved:
		s.moves.add(l)
	case TypeFinding, TypeRead:
	}
}

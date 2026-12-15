package record

import (
	"fmt"
	"slices"
)

// ensureWithdraw holds a withdraw to its rules, in order: it names an entry
// in force or open, and is by someone who may take that entry out.
func (s *State) ensureWithdraw(e Entry) error {
	if err := s.ensureChanges(e.Type, "withdrawing", e.ID); err != nil {
		return err
	}
	if !s.Live(e.ID) {
		return fmt.Errorf("withdrawing %s, which %s: a withdraw names an entry in force or open", e.ID, s.gone(e.ID))
	}
	return s.ensureWithdrawer(e)
}

// ensureWithdrawer holds a withdraw of a decision to who may make it: the
// owner's decision, or one the owner agreed, only the owner; another's,
// anyone but Claude; and Claude's own call, anyone. Anyone withdraws a
// question, finding or experiment.
func (s *State) ensureWithdrawer(e Entry) error {
	withdrawn, _ := s.entry(e.ID)
	owner := s.rules.Owner
	if withdrawn.Type != TypeDecision || e.By == owner {
		return nil
	}
	switch {
	case withdrawn.By == owner:
		return fmt.Errorf("only %s withdraws %s, which is %s's, not %s", owner, e.ID, owner, e.By)
	case s.agreed(withdrawn):
		return fmt.Errorf("only %s withdraws %s, which is agreed by %s, not %s", owner, e.ID, owner, e.By)
	case e.By == Claude && withdrawn.By != Claude:
		return fmt.Errorf("a withdrawal by Claude names only a call of Claude's own, and %s is %s's: someone other than Claude withdraws it",
			e.ID, withdrawn.By)
	}
	return nil
}

// withdraw takes id out of force or open by the withdraw entry at index at,
// as if it had never been recorded: what it replaced is in force again, its
// updates no longer apply, and a question it answered opens again.
func (s *State) withdraw(id ID, at int) {
	s.withdrawn[id] = at
	e, _ := s.entry(id)
	for _, r := range e.Replaces {
		delete(s.replacedBy, r)
	}
	for _, u := range e.Updates {
		s.updatedBy[u] = slices.DeleteFunc(s.updatedBy[u], func(other ID) bool { return other == id })
	}
	s.reopen(id)
}

// reopen opens again each question whose answer named decision d, once
// every decision that answer named is withdrawn. An answer that dropped its
// question names none, so stands.
func (s *State) reopen(d ID) {
	for q, a := range s.answers {
		named := s.lines[a.line].Entry.Answered()
		if slices.Contains(named, d) && !slices.ContainsFunc(named, func(id ID) bool { return !s.Withdrawn(id) }) {
			delete(s.answers, q)
		}
	}
}

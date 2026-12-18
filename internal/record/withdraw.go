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

// ensureWithdrawer holds a withdraw by Claude to an entry of Claude's own
// that no one agreed: a person may withdraw any entry, by their own name
// (D8ueut), and Claude withdraws a person's entry, of any kind, or one a
// person agreed, only on their word, as that person's withdrawal.
func (s *State) ensureWithdrawer(e Entry) error {
	withdrawn, _ := s.entry(e.ID)
	if e.By != Claude || (withdrawn.By == Claude && !s.agreed(withdrawn)) {
		return nil
	}
	return fmt.Errorf("a withdrawal by Claude names only an entry of Claude's own, and %s is %s: someone other than Claude withdraws it",
		e.ID, s.whose(withdrawn))
}

// whose words whose entry e is: by whom, or who agreed it, where it is
// Claude's and agreed.
func (s *State) whose(e Entry) string {
	if e.By == Claude && s.agreed(e) {
		return "agreed by " + AndList(s.names(s.agreers(e)))
	}
	return s.rules.People.Name(string(e.By)) + "'s"
}

// agreers are those who agreed decision e, each once, in order: those its
// own agreed names, then those of each agree entry naming it.
func (s *State) agreers(e Entry) []Person {
	out := slices.Clone(e.Agreed)
	for _, agree := range s.entries(s.agreements[e.ID]) {
		if !slices.Contains(out, agree.By) {
			out = append(out, agree.By)
		}
	}
	return out
}

// names are the current names of who.
func (s *State) names(who []Person) []string {
	out := make([]string, len(who))
	for i, p := range who {
		out[i] = s.rules.People.Name(string(p))
	}
	return out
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

package record

import (
	"fmt"
	"slices"
)

// ensureWithdraw holds a withdraw to its rules: it names an entry in force
// or open. Who may take that entry out is judged by Speaks.
func (s *State) ensureWithdraw(e Entry) error {
	if err := s.ensureChanges(e.Type, "withdrawing", e.ID); err != nil {
		return err
	}
	if !s.Live(e.ID) {
		return fmt.Errorf("withdrawing %s, which %s: a withdraw names an entry in force or open", e.ID, s.gone(e.ID))
	}
	return nil
}

// whose words whose entry e was before the entry at index at: by whom, or
// who agreed it, where it is Claude's and agreed.
func (s *State) whose(e Entry, at int) string {
	if e.By == Claude && s.agreedBefore(e, at) {
		return "agreed by " + AndList(s.names(s.agreers(e, at)))
	}
	return s.rules.People.Name(string(e.By)) + "'s"
}

// agreers are those who agreed decision e before the entry at index at,
// each once, in order: those its own agreed names, then those of each
// agree entry naming it.
func (s *State) agreers(e Entry, at int) []Person {
	out := slices.Clone(e.Agreed)
	for _, agree := range s.entries(s.agreementsBefore(e.ID, at)) {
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

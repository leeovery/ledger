package record

import (
	"fmt"
)

// ensureAnswer holds an answer to a question that exists, isn't withdrawn
// and is open: one answer closes it, until a withdrawal opens it again. It
// names no decision withdrawn before it; once every decision it names is
// withdrawn after it, the question opens again. What else it names is
// judged on the whole record, by References, and who answers it by Speaks.
func (s *State) ensureAnswer(e Entry) error {
	if err := s.ensureChanges(e.Type, "an answer to", e.ID); err != nil {
		return err
	}
	if s.Withdrawn(e.ID) {
		return fmt.Errorf("an answer to %s, which %s: an answer closes an open question", e.ID, s.gone(e.ID))
	}
	if _, answered := s.answers[e.ID]; answered {
		return fmt.Errorf("%s is already answered", e.ID)
	}
	for _, d := range e.Answered() {
		if s.Withdrawn(d) {
			return fmt.Errorf("answered by %s, which %s, with nothing in its place", d, s.gone(d))
		}
	}
	return nil
}

// claudeAgreesNothing is why an agree by Claude is refused (D2gns6).
const claudeAgreesNothing = "Claude agrees nothing, as a person agrees Claude's calls"

// Speaks are the problems with who speaks in the entry on line l, judged on
// the record replayed: Claude answers only a question for Claude, as the
// person a question is for answers it, and agrees nothing, as a person
// agrees Claude's calls (D2gns6). Only a new entry is held to them: one
// already in the record, from before format 7, keeps what it says.
func (s *State) Speaks(l Line) []error {
	e := l.Entry
	if e.By != Claude {
		return nil
	}
	if e.Type == TypeAgree {
		return []error{l.refuse(fmt.Errorf("an agree by Claude: %s", claudeAgreesNothing))}
	}
	if a, ok := s.answers[e.ID]; ok && e.Type == TypeAnswer && s.lines[a.line].Num == l.Num && a.forWho != Claude {
		whose := s.rules.People.Name(string(a.forWho))
		return []error{l.refuse(fmt.Errorf("an answer by Claude to %s, which is for %s: Claude answers only a question for Claude, so %s answers it, or assigns it to Claude",
			e.ID, whose, whose))}
	}
	return nil
}

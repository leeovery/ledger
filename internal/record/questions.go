package record

import (
	"fmt"
	"slices"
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
// agrees Claude's calls (D2gns6); it keeps or withdraws only an entry of its
// own that no one agreed, as a person keeps or withdraws any (D8ueut). Only
// a new entry is held to them: one already in the record, from before the
// rule, keeps what it says.
func (s *State) Speaks(l Line) []error {
	rule, ok := claudesRules[l.Entry.Type]
	if l.Entry.By != Claude || !ok {
		return nil
	}
	if err := rule(s, l); err != nil {
		return []error{l.refuse(err)}
	}
	return nil
}

// claudesRules hold what Claude says to who may say it, by the type of
// Claude's entry: an entry of any other type Claude says freely.
var claudesRules = map[Type]func(*State, Line) error{
	TypeAgree:    func(*State, Line) error { return fmt.Errorf("an agree by Claude: %s", claudeAgreesNothing) },
	TypeAnswer:   (*State).claudesAnswer,
	TypeKeep:     (*State).claudesChange,
	TypeWithdraw: (*State).claudesChange,
}

// claudesAnswer refuses Claude's answer on line l to a question for
// someone else.
func (s *State) claudesAnswer(l Line) error {
	e := l.Entry
	a, ok := s.answers[e.ID]
	if !ok || s.lines[a.line].Num != l.Num || a.forWho == Claude {
		return nil
	}
	whose := s.rules.People.Name(string(a.forWho))
	return fmt.Errorf("an answer by Claude to %s, which is for %s: Claude answers only a question for Claude, so %s answers it, or assigns it to Claude",
		e.ID, whose, whose)
}

// claudesChanges word Claude's keep and withdrawal in a refusal.
var claudesChanges = map[Type]struct{ change, verb string }{
	TypeKeep:     {"a keep", "keeps"},
	TypeWithdraw: {"a withdrawal", "withdraws"},
}

// claudesChange refuses Claude's keep or withdrawal on line l of an entry
// that wasn't Claude's own, unagreed, when l was made: Claude keeps or
// withdraws a person's entry, or one a person agreed, only on their word,
// as that person's.
func (s *State) claudesChange(l Line) error {
	at := s.index(l)
	changed, _ := s.entry(l.Entry.ID)
	if s.claudesOwn(changed, at) {
		return nil
	}
	words := claudesChanges[l.Entry.Type]
	return fmt.Errorf("%s by Claude names only an entry of Claude's own that no one agreed, and %s is %s: someone other than Claude %s it",
		words.change, l.Entry.ID, s.whose(changed, at), words.verb)
}

// index is where line l stands in the record replayed, found by its
// number: not by number less one, as replay skips the log's blank and
// repeated lines. A new entry add has applied is numbered 0, and is found
// as the last; a line not replayed stands past the last.
func (s *State) index(l Line) int {
	for i, made := range slices.Backward(s.lines) {
		if made.Num == l.Num {
			return i
		}
	}
	return len(s.lines)
}

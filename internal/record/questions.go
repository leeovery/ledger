package record

import "fmt"

// ensureAnswer holds an answer to a question that exists, isn't withdrawn
// and is open: one answer closes it, until a withdrawal opens it again. It
// names no decision withdrawn before it; once every decision it names is
// withdrawn after it, the question opens again. What else it names, and
// whether its question was its author's to close, are judged on the whole
// record, by References.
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

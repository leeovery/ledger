package record

import "fmt"

// ensureAnswer holds an answer to a question that exists and isn't
// withdrawn, and closes it once. What it names, and whether its question was
// its author's to close, are judged on the whole record, by References.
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
	return nil
}

package record

import "fmt"

// ensureQuestion holds a question's for to the people the rules know.
func (s *State) ensureQuestion(e Entry) error {
	if e.For != "" && !s.rules.knows(e.For) {
		return s.rules.unknown("for", e.For)
	}
	return nil
}

// ensureAnswer holds an answer to a question that exists, and closes it
// once. What it names, and whether its question was its author's to close,
// are judged on the whole record, by References.
func (s *State) ensureAnswer(e Entry) error {
	if err := s.ensureChanges(e.Type, "an answer to", e.ID); err != nil {
		return err
	}
	if _, answered := s.answers[e.ID]; answered {
		return fmt.Errorf("%s is already answered", e.ID)
	}
	return nil
}

// ensureAssign holds an assign to questions that exist, and to someone the
// rules know.
func (s *State) ensureAssign(e Entry) error {
	if !s.rules.knows(e.For) {
		return s.rules.unknown("for", e.For)
	}
	return s.ensureEach(e.Type, "assigning", e.IDs)
}

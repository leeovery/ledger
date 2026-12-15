package record

import (
	"errors"
	"fmt"
)

// ensureDecision holds a decision to the rules on replacing and updating,
// and on who agrees it.
func (s *State) ensureDecision(e Entry) error {
	if err := s.ensureReplacing(e); err != nil {
		return err
	}
	for _, u := range e.Updates {
		if err := s.ensureUpdatable(u); err != nil {
			return err
		}
	}
	if err := s.ensureAgreedByOwner(e); err != nil {
		return err
	}
	if s.claudesCall(e) && (len(e.Replaces) > 0 || len(e.Updates) > 0) {
		return claudesReplacing(e, s.rules.Owner)
	}
	return nil
}

// claudesReplacing is the refusal of a call of Claude's own that replaces
// or updates a decision, saying to give what it rests on as relies_on,
// where it gives none.
func claudesReplacing(e Entry, owner Person) error {
	refused := fmt.Sprintf("a call of Claude's own can't replace or update a decision until %s agrees it", owner)
	if len(e.ReliesOn) > 0 {
		return errors.New(refused)
	}
	return errors.New(refused + "; give the ids it rests on as relies_on")
}

// ensureReplacing holds an entry's replaces to the rules: each names an
// entry of its own kind still in force, and a reason says why.
func (s *State) ensureReplacing(e Entry) error {
	kind, _ := s.rules.Kinds.MadeBy(e.Type)
	for _, r := range e.Replaces {
		if err := s.ensureInForce("replaces", "replace", kind, r); err != nil {
			return err
		}
	}
	switch {
	case len(e.Replaces) > 0 && e.Reason == "":
		return fmt.Errorf("replaces %s without a reason: give reason, %s", andList(idStrings(e.Replaces)), oneOf(reasonNames()))
	case len(e.Replaces) == 0 && e.Reason != "":
		return errors.New("reason is given without replaces: a reason says why an entry replaces another")
	}
	return nil
}

func (s *State) ensureUpdatable(id ID) error {
	decision, _ := s.rules.Kinds.MadeBy(TypeDecision)
	return s.ensureInForce("updates", "update", decision, id)
}

// ensureInForce refuses a replaces or updates naming id, where id is not an
// entry of kind still in force. field and verb word what the entry does.
func (s *State) ensureInForce(field, verb string, kind Kind, id ID) error {
	if _, made := s.made[id]; !made {
		return fmt.Errorf("%s %s, which does not exist", field, id)
	}
	if k, _ := s.rules.Kinds.Of(id); k.Prefix != kind.Prefix {
		return fmt.Errorf("%s %s, which is not %s", field, id, article(kind.Name))
	}
	switch {
	case s.Withdrawn(id):
		return fmt.Errorf("%s %s, which %s, with nothing in its place", field, id, s.gone(id))
	case !s.InForce(id):
		return fmt.Errorf("%s %s, which %s; %s %s instead", field, id, s.gone(id), verb, s.Head(id))
	}
	return nil
}

// ensureAgreedByOwner holds a decision's agreed to the rule that only the
// owner agrees, and never their own decision.
func (s *State) ensureAgreedByOwner(e Entry) error {
	for _, p := range e.Agreed {
		if p != s.rules.Owner {
			return fmt.Errorf("agreed names %s, but only %s agrees a decision", p, s.rules.Owner)
		}
		if e.By == s.rules.Owner {
			return fmt.Errorf("agreed names %s, whose decision it is", p)
		}
	}
	return nil
}

// ensureAgree holds an agree entry to its rules, in order: only the owner
// agrees, and each id it names is a decision already recorded and not the
// owner's own. An agree is always later than what it agrees, so the agrees
// a decision has are those after it.
func (s *State) ensureAgree(e Entry) error {
	if e.By != s.rules.Owner {
		return fmt.Errorf("only %s agrees a decision, not %s", s.rules.Owner, e.By)
	}
	ref := reference{what: "agreeing", kinds: s.rules.Kinds.changedBy(TypeAgree)}
	for _, id := range e.IDs {
		kind, known := s.rules.Kinds.Of(id)
		if !known || !ref.takes(kind) {
			return fmt.Errorf("agreeing %s, which is not %s", id, ref.names())
		}
		decision, made := s.entry(id)
		if !made {
			return fmt.Errorf("agreeing %s, which isn't recorded yet: an agree comes after the decisions it agrees", id)
		}
		if decision.By == e.By {
			return fmt.Errorf("agreeing %s, which is %s's own decision", id, e.By)
		}
	}
	return nil
}

func reasonNames() []string {
	var out []string
	for _, r := range Reasons() {
		out = append(out, string(r))
	}
	return out
}

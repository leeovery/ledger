package record

import (
	"errors"
	"fmt"
)

// ensureProgress holds a progress entry to an experiment that exists. With
// a status it moves the experiment forward, unless it is withdrawn; without,
// it is a note.
func (s *State) ensureProgress(e Entry) error {
	if err := s.ensureChanges(e.Type, "progress on", e.ID); err != nil {
		return err
	}
	if e.Status == "" {
		return ensureNote(e)
	}
	if s.Withdrawn(e.ID) {
		return fmt.Errorf("%s %s, so it can't become %s", e.ID, s.gone(e.ID), e.Status)
	}
	if now := s.status[e.ID]; !now.CanBecome(e.Status) {
		return fmt.Errorf("%s is %s, so it can't become %s", e.ID, now, e.Status)
	}
	experiment, _ := s.entry(e.ID)
	return ensureMove(e.Status, e, experiment)
}

// ensureMove holds an experiment's move to next, made by the entry move: done
// gives its results and dropped says why, and an experiment runs only once
// its prediction and its rule are on it.
func ensureMove(next Status, move, experiment Entry) error {
	switch {
	case next == StatusDone && move.Results == "":
		return errors.New("a done experiment gives its results")
	case next == StatusDropped && move.Why == "":
		return errors.New("a dropped experiment says why")
	case next.NeedsDesign() && (experiment.Prediction == "" || experiment.Rule == ""):
		return fmt.Errorf("an experiment runs only once it has its prediction and its rule, so %s can't be %s", experiment.ID, next)
	}
	return nil
}

// ensureNote holds a progress entry without a status, a note, to saying why,
// and to giving no results, which come only with done.
func ensureNote(e Entry) error {
	if e.Why == "" {
		return fmt.Errorf("a progress on %s without a status is a note, and says why", e.ID)
	}
	if e.Results != "" {
		return fmt.Errorf("a note on %s gives no results: they come only with done", e.ID)
	}
	return nil
}

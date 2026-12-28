package record

import (
	"fmt"
	"time"
)

type (
	// Area is a free label grouping entries by what they're about.
	Area string
	// Date is the day an entry was added, as 2026-12-11.
	Date string
)

// DateOf is the day t falls on, where t is.
func DateOf(t time.Time) Date {
	return Date(t.Format(time.DateOnly))
}

// ParseDate reads a date written as 2026-12-11.
func ParseDate(s string) (Date, error) {
	return parseDate("date", s)
}

// parseDate reads s as ParseDate does, naming field when it isn't a day.
func parseDate(field, s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Format(time.DateOnly) != s {
		return "", fmt.Errorf("%s must be a day, such as 2026-12-11, not %q", field, s)
	}
	return Date(s), nil
}

// Type is what an entry is. It's stored, so each value is its stored form.
type Type string

// The entry types.
const (
	TypeDecision   Type = "decision"
	TypeQuestion   Type = "question"
	TypeNote       Type = "note"
	TypeAnswer     Type = "answer"
	TypeAssign     Type = "assign"
	TypeAgree      Type = "agree"
	TypeFinding    Type = "finding"
	TypeExperiment Type = "experiment"
	TypeProgress   Type = "progress"
	TypeRetag      Type = "retag"
	TypeKeep       Type = "keep"
	TypeWithdraw   Type = "withdraw"
	TypeMoved      Type = "moved"
	TypeRead       Type = "read"
)

// Types are the entry types.
func Types() []Type {
	return []Type{
		TypeDecision, TypeQuestion, TypeNote, TypeAnswer, TypeAssign, TypeAgree,
		TypeFinding, TypeExperiment, TypeProgress, TypeRetag, TypeKeep, TypeWithdraw, TypeMoved, TypeRead,
	}
}

// ParseType reads an entry type, refusing any other text.
func ParseType(s string) (Type, error) {
	return parseEnum("type", s, Types())
}

// Reason is why an entry replaces another.
type Reason string

// The reasons for a replacement.
const (
	ReasonNewFact         Reason = "new-fact"
	ReasonAnotherDecision Reason = "another-decision"
	ReasonChangedMind     Reason = "changed-mind"
	ReasonWasWrong        Reason = "was-wrong"
)

// Reasons are the reasons for a replacement.
func Reasons() []Reason {
	return []Reason{ReasonNewFact, ReasonAnotherDecision, ReasonChangedMind, ReasonWasWrong}
}

// Known is how a finding is known.
type Known string

// The ways a finding is known.
const (
	KnownRead       Known = "read"
	KnownDocumented Known = "documented"
	KnownMeasured   Known = "measured"
	KnownSpike      Known = "spike"
)

// Knowns are the ways a finding is known.
func Knowns() []Known {
	return []Known{KnownRead, KnownDocumented, KnownMeasured, KnownSpike}
}

// Status is where an experiment stands.
type Status string

// The statuses an experiment moves through.
const (
	StatusPlanned Status = "planned"
	StatusRunning Status = "running"
	StatusDone    Status = "done"
	StatusDropped Status = "dropped"
)

// Statuses are an experiment's statuses, in the order it moves through them.
func Statuses() []Status {
	return []Status{StatusPlanned, StatusRunning, StatusDone, StatusDropped}
}

// ParseStatus reads an experiment's status, refusing any other text.
func ParseStatus(s string) (Status, error) {
	return parseEnum("status", s, Statuses())
}

// Ongoing reports whether an experiment in s is yet to finish: planned or
// running.
func (s Status) Ongoing() bool {
	switch s {
	case StatusPlanned, StatusRunning:
		return true
	case StatusDone, StatusDropped:
		return false
	}
	return false
}

// CanBecome reports whether an experiment may move from s to next: forward
// only, planned to running to done, or dropped before it's done.
func (s Status) CanBecome(next Status) bool {
	switch s {
	case StatusPlanned:
		return next == StatusRunning || next == StatusDone || next == StatusDropped
	case StatusRunning:
		return next == StatusDone || next == StatusDropped
	case StatusDone, StatusDropped:
		return false
	}
	return false
}

// NeedsDesign reports whether an experiment in s has run, so must have had
// its prediction and its rule before it did.
func (s Status) NeedsDesign() bool {
	switch s {
	case StatusRunning, StatusDone:
		return true
	case StatusPlanned, StatusDropped:
		return false
	}
	return false
}

// parseEnum reads s as one of members, naming field when it isn't.
func parseEnum[E ~string](field, s string, members []E) (E, error) {
	names := make([]string, len(members))
	for i, m := range members {
		if string(m) == s {
			return m, nil
		}
		names[i] = string(m)
	}
	return "", fmt.Errorf("%s must be %s, not %q", field, oneOf(names), s)
}

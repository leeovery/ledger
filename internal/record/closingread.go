package record

import (
	"fmt"
	"slices"
)

// closingReadEvery is how many decisions bring a closing read of the whole
// record due. It is a judgement, from one project's read and seven
// projects' counts, and goes up where reads come back nearly empty (D68mwt).
const closingReadEvery = 100

// ClosingRead is a closing read of the whole record that is due.
type ClosingRead struct {
	Decisions int  // how many were recorded since the last read, or in all where there is none
	First     bool // whether the record holds no read yet
	// Since is the day to read from: the last read's own, or, for the first,
	// the day the earliest of the last closingReadEvery decisions was
	// recorded.
	Since Date
}

// ClosingReadDue is the closing read of the whole record that is due, and
// whether one is: once closingReadEvery decisions follow the last read
// entry in the log, whoever made it, or the log's start where there is
// none. One since replaced or withdrawn counts, as it was recorded; one
// with an origin, as a migration or an import brings, doesn't.
func (s *State) ClosingReadDue() (ClosingRead, bool) {
	due := ClosingRead{First: true}
	var days []Date
	for _, l := range s.lines {
		switch e := l.Entry; {
		case e.Type == TypeRead:
			due, days = ClosingRead{Since: e.Date}, nil
		case e.Type == TypeDecision && len(e.Origin) == 0:
			days = append(days, e.Date)
		}
	}
	if len(days) < closingReadEvery {
		return ClosingRead{}, false
	}
	due.Decisions = len(days)
	if due.First {
		// A merge can leave the log's days out of order. Dates written as
		// 2026-12-11 sort as the days do.
		due.Since = slices.Min(days[len(days)-closingReadEvery:])
	}
	return due, true
}

// ensureSince refuses a read entry that read from a day after its own.
func ensureSince(e Entry) error {
	if e.Since > e.Date {
		return fmt.Errorf("since %s is later than the entry's own date, %s: it is the day the closing read read from", e.Since, e.Date)
	}
	return nil
}

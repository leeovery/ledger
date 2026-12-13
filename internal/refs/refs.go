// Package refs finds the ids a text cites, and where each stands in the
// record, so a plan or a task list learns what has moved.
package refs

import "github.com/leeovery/ledger/internal/record"

// Ref is an id a text names, and where it stands: its entry's history, or
// whether its research report exists. An id the record doesn't hold has
// neither.
type Ref struct {
	ID      record.ID
	History *record.History // the entry's, where the record holds it
	Report  bool            // a research report that exists
}

// Found reports whether the record holds the entry, or research/ the report.
func (r Ref) Found() bool { return r.History != nil || r.Report }

// Find are the ids text cites, as a check of a page reads them, each once,
// in the order first cited, with where each stands in the record s.
func Find(text string, ks record.Kinds, s *record.State, reports record.Reports) []Ref {
	var found []Ref
	for _, id := range ks.Scanner().Cites(text).IDs() {
		found = append(found, stands(id, s, reports))
	}
	return found
}

// stands is where id stands in the record s, or among the research reports.
func stands(id record.ID, s *record.State, reports record.Reports) Ref {
	r := Ref{ID: id}
	if id.Prefix() == record.ResearchPrefix {
		r.Report = reports.Has(id.Number())
		return r
	}
	if h, err := s.History(id); err == nil {
		r.History = &h
	}
	return r
}

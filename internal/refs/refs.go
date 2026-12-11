// Package refs finds the ids a text names, and where each stands in the
// record, so a plan or a task list learns what has moved.
package refs

import "github.com/leeovery/ledger/internal/record"

// Ref is an id a text names, and where it stands: its entry's history, or
// whether its research report exists. An id the record doesn't hold has
// neither, and nor does one named where the record doesn't replay, which is
// Unjudged.
type Ref struct {
	ID       record.ID
	History  *record.History // the entry's, where the record holds it
	Report   bool            // a research report that exists
	Unjudged bool            // an entry's id, named where the record doesn't replay
}

// Found reports whether the record holds the entry, or research/ the report.
func (r Ref) Found() bool { return r.History != nil || r.Report }

// Find are the ids text names, each once, in the order first named, with
// where each stands in the record s. Where s is nil, the record doesn't
// replay: research reports are still judged, as they are files, and every
// other id is Unjudged.
func Find(text string, ks record.Kinds, s *record.State, reports record.Reports) []Ref {
	var found []Ref
	seen := make(map[record.ID]bool)
	for _, m := range ks.Scanner().Mentions(text) {
		if seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		found = append(found, stands(m.ID, s, reports))
	}
	return found
}

// stands is where id stands in the record s, or among the research reports.
func stands(id record.ID, s *record.State, reports record.Reports) Ref {
	r := Ref{ID: id}
	switch {
	case id.Prefix() == record.ResearchPrefix:
		r.Report = reports.Has(id.Number())
	case s == nil:
		r.Unjudged = true
	default:
		if h, err := s.History(id); err == nil {
			r.History = &h
		}
	}
	return r
}

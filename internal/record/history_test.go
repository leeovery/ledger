package record

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestHistoryOfADecisionReplacedInTurn(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("by", "Claude"),
		dec("replaces", ids("D1"), "reason", "changed-mind"),
		dec("replaces", ids("D2"), "reason", "was-wrong"),
		dec("by", "Claude", "relies_on", ids("D1")),
		dec("relies_on", ids("D1")),
	)

	h, err := w.state().History("D1")

	if err != nil || h.Force == nil || h.Force.ReplacedBy == nil {
		t.Fatalf("History(D1) = %+v, %v; want it replaced", h, err)
	}
	if h.Force.ReplacedBy.ID != "D2" || h.Force.Head != "D3" {
		t.Errorf("History(D1) replaced by %s, now %s; want D2, now D3", h.Force.ReplacedBy.ID, h.Force.Head)
	}
	if want := []Reliant{{ID: "D4", ClaudesCall: true}, {ID: "D5"}}; !slices.Equal(h.ReliedOnBy, want) {
		t.Errorf("History(D1) relied on by %+v, want %+v", h.ReliedOnBy, want)
	}
	if h.Agreement == nil || !h.Agreement.ClaudesCall || h.Answering != nil || h.Trial != nil {
		t.Errorf("History(D1) = %+v, want a Claude's call, with no answering or trial", h)
	}
}

func TestHistoryHoldsOnlyWhatAppliesToTheKind(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), question(), finding(), exp())
	s := w.state()

	tests := []struct {
		id                                 ID
		force, agreement, answering, trial bool
	}{
		{id: "D1", force: true},
		{id: "Q1", answering: true},
		{id: "F1", force: true},
		{id: "E1", trial: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			h, err := s.History(tt.id)
			if err != nil {
				t.Fatalf("History(%s) error = %v", tt.id, err)
			}
			got := [4]bool{h.Force != nil, h.Agreement != nil, h.Answering != nil, h.Trial != nil}
			if want := [4]bool{tt.force, tt.agreement, tt.answering, tt.trial}; got != want {
				t.Errorf("History(%s) has force, agreement, answering, trial = %v, want %v", tt.id, got, want)
			}
		})
	}
}

func TestHistoryOfAPersonsDecisionNamesWhoAgreedIt(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("by", "Lee", "agreed", ids("Dalia")),
		dec("by", "Lee"),
		change("agree", "by", string(dalia), "ids", ids("D2")),
		dec("by", "Lee"),
	)
	s := w.state()

	for _, tt := range []struct {
		id       ID
		whenMade []Person
		agrees   int
	}{
		{"D1", []Person{dalia}, 0},
		{"D2", nil, 1},
	} {
		h, err := s.History(tt.id)
		if err != nil || h.Agreement == nil {
			t.Fatalf("History(%s) = %+v, %v; want who agreed it", tt.id, h, err)
		}
		a := h.Agreement
		if !a.Agreed || !slices.Equal(a.AgreedWhenMade, tt.whenMade) || len(a.Agrees) != tt.agrees || a.ClaudesCall || a.With != "" {
			t.Errorf("History(%s).Agreement = %+v; want agreed, by %v when made and %d agree entries, and no Claude's call", tt.id, a, tt.whenMade, tt.agrees)
		}
	}
	if h, err := s.History("D3"); err != nil || h.Agreement != nil {
		t.Errorf("History(D3), a person's decision no one agreed = %+v, %v; want no agreement", h.Agreement, err)
	}
}

func TestHistoryOfAQuestionAndAnExperiment(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec(), question(), change("note", "by", "Claude", "id", "Q1", "text", "leaning"),
		change("assign", "ids", ids("Q1"), "for", "Dalia"), change("answer", "by", "Dalia", "id", "Q1", "decision", "D1"),
		designed(), progress("running"), progress("done", "results", "heard"),
		retag("ids", ids("Q1")),
	)
	s := w.state()

	q, err := s.History("Q1")
	if err != nil || q.Answering == nil || q.Answering.Answer == nil {
		t.Fatalf("History(Q1) = %+v, %v; want it answered", q, err)
	}
	if q.Answering.For != dalia || len(q.Answering.Notes) != 1 || q.Area != "engine" || len(q.Retags) != 1 {
		t.Errorf("History(Q1) = for %s, %d notes, area %s, %d retags; want Dalia, 1, engine, 1",
			q.Answering.For, len(q.Answering.Notes), q.Area, len(q.Retags))
	}
	if as := q.Answering.Assigns; len(as) != 1 || as[0].Type != TypeAssign || as[0].For != dalia {
		t.Errorf("History(Q1) assigns = %+v, want the one assigning it to Dalia", as)
	}
	e, err := s.History("E1")
	if err != nil || e.Trial == nil || e.Trial.Status != StatusDone || len(e.Trial.Progress) != 2 {
		t.Errorf("History(E1) = %+v, %v; want done after 2 progress entries", e.Trial, err)
	}
}

func TestHistoryRefusesWhatIsNoEntry(t *testing.T) {
	s := newWorld(t).state()

	if _, err := s.History("D9"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("History(D9) error = %v, want ErrNoEntry", err)
	}
	_, err := s.History("R6")
	if want := "R6 is a research report, in research/, not an entry"; err == nil || err.Error() != want {
		t.Errorf("History(R6) error = %v, want %q", err, want)
	}
}

// What the record hands out is the caller's own: changing it changes
// nothing in the record.
func TestTheRecordHandsOutItsOwnCopies(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("rules_out", ids("a menu"), "origin", obj{"id": "d-1"}),
		question("relies_on", ids("D1")),
		dec("replaces", ids("D1"), "reason", "was-wrong", "relies_on", ids("Q1")),
		retag("ids", ids("D1", "Q1")),
	)
	s := w.state()
	want := w.state().Lines() // a replay of its own, sharing nothing with s

	e, _ := s.Entry("D1")
	e.RulesOut[0], e.Origin[0] = "changed", '['
	lines := s.Lines()
	lines[0].Entry.RulesOut[0] = "changed"
	d, _ := s.History("D1")
	d.Force.ReplacedBy.ReliesOn[0], d.Force.ReplacedBy.Replaces[0] = "X9", "X9"
	d.Retags[0].IDs[0] = "X9"
	q, _ := s.History("Q1")
	q.Entry.ReliesOn[0] = "X9"

	if got := s.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("Lines() = %+v after its copies changed, want %+v", got, want)
	}
}

func TestHistoryOfADecisionHoldsItsNotesInTheOrderMade(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec(), question(),
		change("note", "by", "Claude", "id", "D1", "text", "built in keys.go"),
		change("note", "id", "Q1", "text", "leaning"),
		change("note", "id", "D1", "text", "kept"),
	)
	s := w.state()

	d, q := w.history(s, "D1"), w.history(s, "Q1")

	var texts []string
	for _, n := range d.Notes {
		texts = append(texts, n.Text)
	}
	if want := []string{"built in keys.go", "kept"}; !slices.Equal(texts, want) {
		t.Errorf("History(D1).Notes = %v, want %v", texts, want)
	}
	if q.Notes != nil || len(q.Answering.Notes) != 1 {
		t.Errorf("History(Q1) notes = %v, answering's %v; want none, and one in its answering", q.Notes, q.Answering.Notes)
	}
}

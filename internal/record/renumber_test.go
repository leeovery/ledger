package record

import (
	"reflect"
	"slices"
	"testing"
)

func TestRenumberGivesEachIDTheNextFreeOneOfItsKindInOrder(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec(), question(), dec("replaces", ids("D2"), "reason", "changed-mind"))

	got, err := w.state().Renumber([]ID{"D2", "Q1", "D3", "F1", "Q2"})

	want := []Renumbered{{"D2", "D4"}, {"Q1", "Q2"}, {"D3", "D5"}, {"F1", "F1"}, {"Q2", "Q3"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Renumber() = %v, %v; want %v", got, err, want)
	}
}

func TestRenumberLeavesARandomIDAsItIs(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01"))
	w.must(dec())

	got, err := w.state().Renumber([]ID{"D3abcd", "D1", "Q9zzzz"})

	want := []Renumbered{{"D3abcd", "D3abcd"}, {"D1", "D2"}, {"Q9zzzz", "Q9zzzz"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Renumber() = %v, %v; want %v: a random id never moves, nor counts as a number", got, err, want)
	}
}

func TestRenumberRefusesAnIDPastTheHighest(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D999999999", "date", "2026-12-01"))

	_, err := w.state().Renumber([]ID{"D1"})

	if want := "no id is left for D1: D1000000000 is past the highest an id may be"; err == nil || err.Error() != want {
		t.Errorf("Renumber() error = %v, want %q", err, want)
	}
}

func TestRenumberedChangesEveryFieldThatNamesIDs(t *testing.T) {
	to := map[ID]ID{"D4": "D6", "D6": "D8", "Q1": "Q3", "E1": "E2"}
	e := Entry{
		Type: TypeDecision, ID: "D4", Said: "sessions/2026-12-01.md#d4", Area: "a", By: "Lee",
		IDs: []ID{"Q1"}, Replaces: []ID{"D6"}, Updates: []ID{"D2"}, ReliesOn: []ID{"E1", "D6"},
		PartOf: "Q1", Decision: "D6", Decisions: []ID{"D4"}, Sources: []ID{"R4"}, Related: []ID{"Q1"},
		Title: "D4 then D6", Text: "Rests on E1.", Why: "Q1 asked.", RulesOut: []string{"D6's way"},
		Evidence: []string{"experiments/E1/data.json"}, Cites: []string{"history/x.md#d4"},
	}

	got, changed := e.Renumbered(to, DefaultKinds().Scanner())

	want := e.clone()
	want.ID, want.IDs, want.Replaces, want.ReliesOn = "D6", []ID{"Q3"}, []ID{"D8"}, []ID{"E2", "D8"}
	want.PartOf, want.Decision, want.Decisions, want.Related = "Q3", "D8", []ID{"D6"}, []ID{"Q3"}
	want.Title, want.Text, want.Why, want.RulesOut = "D6 then D8", "Rests on E2.", "Q3 asked.", []string{"D8's way"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Renumbered() =\n%+v\nwant\n%+v", got, want)
	}
	if wantChanged := []ID{"D4", "D6", "E1", "Q1"}; !slices.Equal(slices.Sorted(slices.Values(changed)), wantChanged) {
		t.Errorf("Renumbered() changed %v, want %v", changed, wantChanged)
	}
}

func TestRenumberedLeavesTheEntryItCameFromAlone(t *testing.T) {
	e := Entry{Type: TypeDecision, ID: "D4", ReliesOn: []ID{"D4"}}

	_, _ = e.Renumbered(map[ID]ID{"D4": "D5"}, DefaultKinds().Scanner())

	if e.ReliesOn[0] != "D4" {
		t.Errorf("after Renumbered, the original relies on %v, want D4", e.ReliesOn)
	}
}

func TestButForIDsMakesEntriesOneUnderOneRenamingOfTheirOwnIDsEqual(t *testing.T) {
	sc := DefaultKinds().Scanner()
	own := func(id ID) bool { return slices.Contains([]ID{"D2", "D4", "D5", "Q1", "Q2"}, id) }
	stale := Entry{Type: TypeDecision, ID: "D2", Title: "After D1", ReliesOn: []ID{"D1"}, Why: "Q1 asked.", Date: "2026-12-01"}
	tests := []struct {
		name  string
		other Entry
		same  bool
	}{
		{"its own ids renamed", Entry{Type: TypeDecision, ID: "D4", Title: "After D1", ReliesOn: []ID{"D1"}, Why: "Q2 asked.", Date: "2026-12-01"}, true},
		{"another id it names differs", Entry{Type: TypeDecision, ID: "D4", Title: "After D3", ReliesOn: []ID{"D3"}, Why: "Q2 asked.", Date: "2026-12-01"}, false},
		{"an own id where it names another", Entry{Type: TypeDecision, ID: "D4", Title: "After D5", ReliesOn: []ID{"D5"}, Why: "Q2 asked.", Date: "2026-12-01"}, false},
		{"one own id for two of its own", Entry{Type: TypeDecision, ID: "D4", Title: "After D1", ReliesOn: []ID{"D1"}, Why: "D4 asked.", Date: "2026-12-01"}, false},
		{"its words differ", Entry{Type: TypeDecision, ID: "D4", Title: "Before D1", ReliesOn: []ID{"D1"}, Why: "Q2 asked.", Date: "2026-12-01"}, false},
		{"its date differs", Entry{Type: TypeDecision, ID: "D4", Title: "After D1", ReliesOn: []ID{"D1"}, Why: "Q2 asked.", Date: "2026-12-02"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reflect.DeepEqual(stale.ButForIDs(sc, own), tt.other.ButForIDs(sc, own)); got != tt.same {
				t.Errorf("ButForIDs() of %+v and %+v equal = %v, want %v", stale, tt.other, got, tt.same)
			}
		})
	}
}

package record

import (
	"encoding/json/jsontext"
	"slices"
	"testing"
)

func TestOldIDIsTheWasOfAnOriginObject(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		want   string
	}{
		{"was beside other fields", `{"from":"fumi","was":"B22"}`, "B22"},
		{"no origin", ``, ""},
		{"an object without was", `{"id":"d-5"}`, ""},
		{"a was that isn't a string", `{"was":22}`, ""},
		{"a list", `["B22"]`, ""},
		{"a string", `"B22"`, ""},
		{"was in another case", `{"Was":"B22"}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Entry{Origin: jsontext.Value(tt.origin)}

			if got := e.OldID(); got != tt.want {
				t.Errorf("OldID() with origin %s = %q, want %q", tt.origin, got, tt.want)
			}
		})
	}
}

// oldIDs is a record in which D1 and Q1 were both B22 before a move, D2 was
// C3, and D3 was D1, an id the record has now.
func oldIDs(t *testing.T) *State {
	t.Helper()
	w := newWorld(t)
	w.must(
		dec("title", "One key", "origin", obj{"was": "B22"}),
		dec("title", "Hold it", "origin", obj{"was": "C3", "from": "fumi"}),
		dec("title", "Toggle it", "origin", obj{"was": "D1"}),
		question("text", "Which key?", "origin", obj{"was": "B22"}),
		dec("title", "Any key", "replaces", ids("D2"), "reason", "new-fact"),
	)
	return w.state()
}

func TestWithOldIDIsEachEntryCarryingIt(t *testing.T) {
	s := oldIDs(t)
	tests := []struct {
		old  string
		want []ID
	}{
		{"B22", ids2("D1", "Q1")},
		{"C3", ids2("D2")},
		{"D1", ids2("D3")},
		{"b22", nil},
		{"B2", nil},
	}
	for _, tt := range tests {
		t.Run(tt.old, func(t *testing.T) {
			if got := IDsOf(s.WithOldID(tt.old)); !slices.Equal(got, tt.want) {
				t.Errorf("WithOldID(%s) = %v, want %v", tt.old, got, tt.want)
			}
		})
	}
}

// Once a record's numbered ids are moved to random ones, each keeps its old
// id in origin.was, and is found by it.
func TestWithOldIDFindsARandomIDByTheNumberedOneItWas(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01", "origin", obj{"was": "D12"}))

	if got := IDsOf(w.state().WithOldID("D12")); !slices.Equal(got, ids2("D7k2mx")) {
		t.Errorf("WithOldID(D12) = %v, want D7k2mx, which was D12", got)
	}
}

func TestSearchMatchesAWordEqualToAnOldID(t *testing.T) {
	s := oldIDs(t)
	tests := []struct {
		name  string
		words []string
		all   bool
		want  []ID
	}{
		{"an old id, in any case", []string{"b22"}, false, ids2("D1", "Q1")},
		{"an old id with a word of the text", []string{"B22", "which"}, false, ids2("Q1")},
		{"an old id of an entry no longer in force", []string{"C3"}, false, nil},
		{"an old id of an entry no longer in force, with all", []string{"C3"}, true, ids2("D2")},
		{"part of an old id", []string{"B2"}, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			words, err := ParseWords(tt.words)
			if err != nil {
				t.Fatalf("ParseWords(%q) error = %v", tt.words, err)
			}

			got := s.Search(Query{Words: words, All: tt.all})

			if !slices.Equal(IDsOf(got), tt.want) {
				t.Errorf("Search(%q, all %v) = %v, want %v", tt.words, tt.all, IDsOf(got), tt.want)
			}
		})
	}
}

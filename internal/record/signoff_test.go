package record

import "testing"

// signings is a record of sign-offs: specs/keys.md signed off by D1, then
// by D2, and D2 replaced by D3; specs/old.md signed off only by D4, since
// replaced and its spec scrapped; and specs/notes.md named only by a
// finding, and by D6, a decision resting on it, which signs nothing off.
func signings(t *testing.T) *State {
	t.Helper()
	w := newWorld(t)
	for _, f := range []string{"specs/keys.md", "specs/old.md", "specs/notes.md"} {
		w.files.text[f] = "# Spec\n"
	}
	w.must(
		dec("title", "Sign off specs/keys.md", "specs", ids("keys")),
		dec("title", "Sign off specs/keys.md again", "specs", ids("keys")),
		dec("title", "Sign off specs/keys.md once more", "specs", ids("keys"), "replaces", ids("D2"), "reason", "changed-mind"),
		dec("title", "Sign off specs/old.md", "specs", ids("old")),
		dec("title", "Old scrapped", "replaces", ids("D4"), "reason", "changed-mind"),
		finding("text", "The notes say so.", "specs", ids("notes")),
		dec("title", "Notes read at start", "specs", ids("notes")),
	)
	delete(w.files.text, "specs/old.md")
	return w.state()
}

func TestSignedOffIsTheLatestDecisionInForceNamingTheSpec(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		want   ID
		wantOK bool
	}{
		{"the latest of several", "specs/keys.md", "D3", true},
		{"one whose sign-off was replaced", "specs/old.md", "", false},
		{"one only a finding and a decision resting on it name", "specs/notes.md", "", false},
		{"one nothing names", "specs/none.md", "", false},
	}
	s := signings(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := s.SignedOff(tt.file)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("SignedOff(%q) = %q, %v, want %q, %v", tt.file, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestTheSpecsOfAnEntryOutOfForceAreHistory(t *testing.T) {
	s := signings(t)
	w := newWorld(t)
	scrapped, _ := s.Entry("D4")

	if got := s.Missing(t.Context(), Line{Entry: scrapped}, w.files, w.files.reports); len(got) != 0 {
		t.Errorf("Missing(D4, signing off a spec since scrapped, itself replaced) = %v, want none", got)
	}
	if got := Missing(t.Context(), Line{Entry: scrapped}, w.files, w.files.reports, Moves{}); len(got) != 1 {
		t.Errorf("the package's Missing(D4) = %v, want its spec reported", got)
	}
}

func TestSignsOffReadsASignOffOrAScrappingOfOneOfTheDecisionsOwnSpecs(t *testing.T) {
	keys := []SpecName{"keys"}
	tests := []struct {
		name  string
		entry Entry
		want  bool
	}{
		{"a sign-off by its title", Entry{Type: TypeDecision, Title: "Sign off specs/keys.md", Text: "Lee read it.", Specs: keys}, true},
		{"a sign-off by its text", Entry{Type: TypeDecision, Title: "Keys", Text: "Lee signed off specs/keys.md, having read it.", Specs: keys}, true},
		{"a scrapping", Entry{Type: TypeDecision, Title: "No keys", Text: "Nothing is keyed. specs/keys.md is scrapped.", Specs: keys}, true},
		{"a decision resting on its spec", Entry{Type: TypeDecision, Title: "Keys at start", Text: "Keys are read at start.", Specs: keys}, false},
		{"a sign-off as a word alone", Entry{Type: TypeDecision, Title: "Commits", Text: "A sign-off gives its commit.", Specs: keys}, false},
		{"a scrap as a word alone", Entry{Type: TypeDecision, Title: "Words", Text: "The window scraps any word.", Specs: keys}, false},
		{"a sign-off of a spec it doesn't name", Entry{Type: TypeDecision, Title: "Sign off specs/other.md", Specs: keys}, false},
		{"a scrapping naming no spec", Entry{Type: TypeDecision, Title: "No keys", Text: "specs/keys.md is scrapped."}, false},
		{"a finding saying so", Entry{Type: TypeFinding, Text: "Lee signed off specs/keys.md.", Specs: keys}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SignsOff(tt.entry); got != tt.want {
				t.Errorf("SignsOff(%q, %q) = %v, want %v", tt.entry.Title, tt.entry.Text, got, tt.want)
			}
		})
	}
}

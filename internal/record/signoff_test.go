package record

import "testing"

// signings is a record of sign-offs: specs/keys.md signed off by D1, then
// by D2, and D2 replaced by D3; specs/old.md signed off only by D4, since
// replaced and its spec scrapped; and specs/notes.md named only by a
// finding.
func signings(t *testing.T) *State {
	t.Helper()
	w := newWorld(t)
	for _, f := range []string{"specs/keys.md", "specs/old.md", "specs/notes.md"} {
		w.files.text[f] = "# Spec\n"
	}
	w.must(
		dec("title", "Keys signed off", "specs", ids("keys")),
		dec("title", "Keys signed off again", "specs", ids("keys")),
		dec("title", "Keys signed off once more", "specs", ids("keys"), "replaces", ids("D2"), "reason", "changed-mind"),
		dec("title", "Old signed off", "specs", ids("old")),
		dec("title", "Old scrapped", "replaces", ids("D4"), "reason", "changed-mind"),
		finding("text", "The notes say so.", "specs", ids("notes")),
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
		{"one only a finding names", "specs/notes.md", "", false},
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

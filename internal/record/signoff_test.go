package record

import "testing"

// signings is a record of sign-offs: specs/keys.md signed off by D1, then
// by D2, and D2 replaced by D3, which names it as ./specs/keys.md;
// specs/old.md signed off only by D4, since replaced; and specs/notes.md
// named only by a finding.
func signings(t *testing.T) *State {
	t.Helper()
	w := newWorld(t)
	for _, f := range []string{"specs/keys.md", "specs/old.md", "specs/notes.md"} {
		w.files.text[f] = "# Spec\n"
	}
	w.must(
		dec("title", "Keys signed off", "evidence", ids("specs/keys.md")),
		dec("title", "Keys signed off again", "evidence", ids("specs/keys.md")),
		dec("title", "Keys signed off once more", "evidence", ids("./specs/keys.md"), "replaces", ids("D2"), "reason", "changed-mind"),
		dec("title", "Old signed off", "evidence", ids("specs/old.md")),
		dec("title", "Old scrapped", "replaces", ids("D4"), "reason", "changed-mind"),
		finding("text", "The notes say so.", "evidence", ids("specs/notes.md")),
	)
	return w.state()
}

func TestSignedOffIsTheLatestDecisionInForceNamingTheSpec(t *testing.T) {
	tests := []struct {
		name   string
		file   string
		want   ID
		wantOK bool
	}{
		{"the latest of several, a path written another way among them", "specs/keys.md", "D3", true},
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

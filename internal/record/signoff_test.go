package record

import (
	"reflect"
	"testing"
)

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

// A sign-off is titled as the practice writes one, and signs off the spec
// its title names, which its specs names; any other wording is no sign-off.
func TestSignOffIsADecisionTitledAsThePracticeWritesOne(t *testing.T) {
	tests := []struct {
		name   string
		entry  Entry
		want   SpecName
		wantOK bool
	}{
		{"the practice's sign-off", Entry{Type: TypeDecision, Title: "Sign off specs/billing.md", Text: "Sam signed off specs/billing.md, having read it.",
			Specs: []SpecName{"billing"}}, "billing", true},
		{"a sign-off of one of two specs", Entry{Type: TypeDecision, Title: "Sign off specs/keys.md", Specs: []SpecName{"billing", "keys"}}, "keys", true},
		{"a sign-off of a spec it doesn't name", Entry{Type: TypeDecision, Title: "Sign off specs/other.md", Specs: []SpecName{"keys"}}, "", false},
		{"a sign-off worded otherwise", Entry{Type: TypeDecision, Title: "Pages and specs signed off, unread",
			Text: "The spec specs/keys.md is signed off as it stands.", Specs: []SpecName{"keys"}}, "", false},
		{"a decision resting on its spec", Entry{Type: TypeDecision, Title: "Keys at start", Specs: []SpecName{"keys"}}, "", false},
		{"a finding so titled", Entry{Type: TypeFinding, Title: "Sign off specs/keys.md", Specs: []SpecName{"keys"}}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := SignOff(tt.entry); got != tt.want || ok != tt.wantOK {
				t.Errorf("SignOff(%q) = %q, %v, want %q, %v", tt.entry.Title, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// A sign-off's commits hold the spec it signs off; a scrapping's, a
// decision with commits replacing a sign-off, one of the specs that
// sign-off signs off; no other entry's are held to a spec.
func TestSpecsTestedAreASignOffsAndAScrappingsAlone(t *testing.T) {
	commits := []Commit{code}
	lines := []Line{
		NewLine(1, Entry{Type: TypeDecision, ID: "D1", Title: "Sign off specs/billing.md", Specs: []SpecName{"billing"}, Commits: commits}),
		NewLine(2, Entry{Type: TypeDecision, ID: "D2", Title: "No billing", Text: "The product is free; nothing is billed. specs/billing.md is scrapped.",
			Replaces: []ID{"D7", "D1"}, Commits: commits}),
		NewLine(3, Entry{Type: TypeDecision, ID: "D3", Title: "Sign off specs/keys.md", Specs: []SpecName{"billing", "keys"}, Commits: commits}),
		NewLine(4, Entry{Type: TypeDecision, ID: "D4", Title: "No keys", Replaces: []ID{"D3"}}),
		NewLine(5, Entry{Type: TypeDecision, ID: "D5", Title: "Keys at start", Specs: []SpecName{"keys"}, Commits: commits}),
		NewLine(6, Entry{Type: TypeDecision, ID: "D6", Title: "Keys at the end", Replaces: []ID{"D5"}, Commits: commits}),
		NewLine(7, Entry{Type: TypeDecision, ID: "D8", Title: "Keys", Text: "specs/keys.md stays; the old draft is scrapped.", Specs: []SpecName{"keys"}, Commits: commits}),
	}

	got := SpecsTested(lines)

	want := map[int][]SpecName{1: {"billing"}, 2: {"billing"}, 3: {"keys"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SpecsTested() = %v, want %v: the sign-offs, and the scrapping with commits, alone", got, want)
	}
}

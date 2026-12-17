package migrate

import (
	"testing"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// The migration rewrites a line of the log exactly where BeforeFormat7 tells
// it from before format 7, and leaves no such part in what it writes: a line
// format 7 writes is never touched, so a check refusing such lines wherever
// they sit never refuses a log the migration wrote.
func TestTheMigrationRewritesExactlyTheLinesBeforeFormat7Tells(t *testing.T) {
	const (
		said7 = `"said":{"day":"2026-12-01","person":"p4tq8n","heading":"keys"}`
		said6 = `"said":"sessions/2026-12-01.md#keys"`
	)
	tests := []struct {
		name string
		line string
		old  bool
	}{
		{"a decision by a person's id", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x"}`, false},
		{"Claude's entry with its person", `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","with":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x","agreed":["p7dxw2"]}`, false},
		{"a question for a person, asking a contact", `{"type":"question","id":"Q1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","for":"p4tq8n","ask":"c7hw2d","text":"q"}`, false},
		{"a question for Claude", `{"type":"question","id":"Q1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","for":"Claude","text":"q"}`, false},
		{"a section's person by name, which no Ledger wrote", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n","said":{"day":"2026-12-01","person":"Lee","heading":"keys"},"area":"a","title":"t","text":"x"}`, false},
		{"a person by name in agreed, which no Ledger wrote", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x","agreed":["Lee"]}`, false},
		{"a frozen file's heading, code and another file as evidence", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n","said":"history/old.md#a","area":"a","title":"t","text":"x",` +
			`"evidence":["../src/keys.go","sessions/notes.md"],"cites":["sessions/notes.md#a"]}`, false},
		{"a person by name in by", `{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee",` + said7 + `,"area":"a","title":"t","text":"x"}`, true},
		{"a contact by name in by", `{"type":"note","id":"Q1","date":"2026-12-01","by":"Dalia",` + said7 + `,"text":"n"}`, true},
		{"a person by name in for", `{"type":"question","id":"Q1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","for":"Lee","text":"q"}`, true},
		{"a question for no one", `{"type":"question","id":"Q1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","text":"q"}`, true},
		{"Claude's entry with no one in with, nor a session file in said", `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","said":"history/old.md#a","area":"a","title":"t","text":"x"}`, true},
		{"a session file's heading by its path in said", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said6 + `,"area":"a","title":"t","text":"x"}`, true},
		{"a session file's heading by its path in cites", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x","cites":["sessions/2026-11-30.md#keys"]}`, true},
		{"a spec's path in evidence", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x","evidence":["specs/keys.md"]}`, true},
		{"a session file's path in evidence, gone since", `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n",` + said7 + `,"area":"a","title":"t","text":"x","evidence":["sessions/2026-11-30.md"]}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, err := record.ParseLine([]byte(tt.line), record.DefaultKinds())
			if err != nil {
				t.Fatal(err)
			}
			used, err := namesIn([]byte(tt.line + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			m := newPeopleMove(settings.Former{Owner: "Lee", People: []string{"Dalia"}}, used)

			out, _, err := m.log([]byte(tt.line + "\n"))

			if err != nil || BeforeFormat7(e) != tt.old || (string(out) != tt.line+"\n") != tt.old {
				t.Fatalf("BeforeFormat7(%s) = %t, and the migration wrote %q, %v; want %t, and the line rewritten only where it is", tt.line, BeforeFormat7(e), out, err, tt.old)
			}
			for _, line := range record.LineTexts(out) {
				if after, err := record.ParseLine([]byte(line), record.DefaultKinds()); err != nil || BeforeFormat7(after) {
					t.Errorf("the migration wrote %s, %v; want a line format 7 writes", line, err)
				}
			}
		})
	}
}

func TestTheMigrationNamesOnlyTheOwnerByIDInAgreedLeavingAnyOtherNameForTheCheck(t *testing.T) {
	const line = `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","said":"sessions/2026-12-01.md#keys","area":"a","title":"t","text":"x","agreed":["Lee","Dalia"]}`
	m := newPeopleMove(settings.Former{Owner: "Lee", People: []string{"Dalia"}}, []string{"Lee", "Dalia"})

	out, _, err := m.log([]byte(line + "\n"))

	const want = `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","with":"p938es","said":{"day":"2026-12-01","person":"p938es","heading":"keys"},"area":"a","title":"t","text":"x","agreed":["p938es","Dalia"]}` + "\n"
	if err != nil || string(out) != want {
		t.Errorf("the migration wrote %q, %v; want %q: only the owner ever agreed, so Dalia's agreement is hand-written, and left", out, err, want)
	}
}

package record

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// The fixture's lines are written in the line format, so encoding what each
// reads as must give its bytes back: this pins the format for every type.
func TestEncodeWritesEachLineOfTheFixtureByteForByte(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("testdata", "record.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := ParseLog(text, DefaultKinds())
	if err != nil {
		t.Fatalf("ParseLog(testdata/record.jsonl) error = %v", err)
	}

	var got []byte
	for _, l := range lines {
		b, err := encodeLine(l.Entry)
		if err != nil {
			t.Fatalf("encodeLine(%s) error = %v", l.Where(), err)
		}
		got = append(got, b...)
	}

	if !bytes.Equal(got, text) {
		t.Errorf("encoding testdata/record.jsonl differs (-want +got):\n%s", diffLines(string(text), string(got)))
	}
}

func TestTheMapperKeepsEveryField(t *testing.T) {
	e := Entry{
		Type: TypeDecision, ID: "D1", Date: "2026-12-11", By: "Claude", Said: said, Area: "ipad",
		IDs: []ID{"Q1"}, For: "Dalia", Title: "t", Text: "x", Question: "q", Method: "m", Status: StatusDone,
		Prediction: "p", Rule: "r", Results: "res", Known: KnownSpike, How: "h", Command: "c", Result: "out",
		Why: "w", RulesOut: []string{"a"}, Alternatives: []string{"b"}, Grounds: []string{"g"},
		Replaces: []ID{"D2"}, Updates: []ID{"D3"}, Reason: ReasonWasWrong, ReliesOn: []ID{"F1"}, PartOf: "Q2",
		Decision: "D4", Decisions: []ID{"D5"}, Dropped: "moot", Sources: []ID{"R6"}, Evidence: []string{"e"},
		Specs: []SpecName{"keys"}, Agreed: []Person{"Lee"}, Related: []ID{"E1"}, Cites: []Place{said, {Frozen: "history/a.md#b"}},
		ProductWide: true,
		Origin:      jsontext.Value(`{"id":"d-1"}`),
	}

	got, err := entryFromJSON(entryToJSON(e))

	if err != nil || !reflect.DeepEqual(got, e) {
		t.Errorf("entryFromJSON(entryToJSON(e)) = %+v, %v;\nwant %+v", got, err, e)
	}
}

func TestOriginIsKeptAsItCameButForItsSpacing(t *testing.T) {
	w := newWorld(t)
	input := `{"type":"question","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"ipad","text":"x",` +
		`"origin": { "id": "q-1",  "carried": [ "from", "f8x" ], "at": {"z": 1, "a": null} }}`

	if _, err := w.adder().Add(t.Context(), []byte(input)); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	e, _ := w.state().Entry("Q1")

	want := `{"id":"q-1","carried":["from","f8x"],"at":{"z":1,"a":null}}`
	if string(e.Origin) != want {
		t.Errorf("Q1's origin = %s, want %s, its keys in the order given", e.Origin, want)
	}
	if !bytes.HasSuffix(w.log.text, []byte(`"origin":`+want+"}\n")) {
		t.Errorf("the log ends %q, want the origin written as given", w.log.text)
	}
}

func TestFieldsAreTheLinesInItsOrder(t *testing.T) {
	e := Entry{Type: TypeAnswer, ID: "Q1", Date: "2026-12-11", By: "Lee", Said: said, Decisions: []ID{"D1", "D2"}}

	fields, err := Fields(e)

	var got []string
	for _, f := range fields {
		got = append(got, f.Name+"="+string(f.Value))
	}
	want := []string{`type="answer"`, `id="Q1"`, `date="2026-12-11"`, `by="Lee"`, `said={"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`, `decisions=["D1","D2"]`}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Fields() = %q, %v; want %q", got, err, want)
	}
}

// diffLines lists the lines that differ, position by position.
func diffLines(want, got string) string {
	w, g := bytes.Split([]byte(want), []byte("\n")), bytes.Split([]byte(got), []byte("\n"))
	var b bytes.Buffer
	for i := range max(len(w), len(g)) {
		switch {
		case i >= len(w):
			b.WriteString("+" + string(g[i]) + "\n")
		case i >= len(g):
			b.WriteString("-" + string(w[i]) + "\n")
		case !bytes.Equal(w[i], g[i]):
			b.WriteString("-" + string(w[i]) + "\n+" + string(g[i]) + "\n")
		}
	}
	return b.String()
}

func TestTextThatIsNotOneJSONObjectMatchesErrNotAnObject(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"not JSON", "decision"},
		{"cut short", `{"type":"decision"`},
		{"a list", `["decision"]`},
		{"two objects", `{"type":"note"} {"type":"note"}`},
		{"a name given twice", `{"type":"note","type":"note"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseLog([]byte(tt.text+"\n"), DefaultKinds())

			if !errors.Is(err, ErrNotAnObject) {
				t.Errorf("ParseLog(%q) error = %v, want it to match ErrNotAnObject", tt.text, err)
			}
		})
	}
	if _, err := ParseLog([]byte(`{"type":"lens"}`+"\n"), DefaultKinds()); err == nil || errors.Is(err, ErrNotAnObject) {
		t.Errorf("ParseLog(an object of no type) error = %v, want a refusal that isn't ErrNotAnObject", err)
	}
}

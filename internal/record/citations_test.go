package record

import (
	"reflect"
	"testing"
)

func TestCitesReadsNoIDInCodeButOneACodeSpanHoldsAlone(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []Citation
	}{
		{"an id in prose", "Rests on D1.", []Citation{{ID: "D1", Line: 1}}},
		{"a word in a span with what goes with it", "Launch in `Q4 2027`.", nil},
		{"an id a span holds alone", "Launch in `Q4`.", []Citation{{ID: "Q4", Line: 1}}},
		{"an id a span holds alone, spaced", "See `` D1 `` here.", []Citation{{ID: "D1", Line: 1}}},
		{"ids in fenced code", "Before D1.\n```\nD2 and Q3\n```\nAfter E4.", []Citation{{ID: "D1", Line: 1}, {ID: "E4", Line: 5}}},
		{"a backtick escaped", "\\`D1` and D2", []Citation{{ID: "D1", Line: 1}, {ID: "D2", Line: 1}}},
	}
	sc := DefaultKinds().Scanner()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sc.Cites(tt.text).Citations; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Cites(%q).Citations = %+v, want %+v", tt.text, got, tt.want)
			}
		})
	}
}

func TestCitesSeesTheMarkerOfClaudesCallAfterAnIDOrTheSpanHoldingIt(t *testing.T) {
	text := "D1 (Claude's call), D2 (Claude’s call), `D3` (Claude's call), `D4 (Claude's call)`, D5 and (Claude's call)."

	got := DefaultKinds().Scanner().Cites(text).Citations

	want := []Citation{{ID: "D1", Line: 1, Marked: true}, {ID: "D2", Line: 1, Marked: true}, {ID: "D3", Line: 1, Marked: true}, {ID: "D5", Line: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Cites() = %+v, want %+v", got, want)
	}
}

func TestCitesReadsNoRangeInCode(t *testing.T) {
	got := DefaultKinds().Scanner().Cites("D1 to D3, `D4 to D6`\n```\nD7-9\n```\n").Ranges

	want := []Range{{Text: "D1 to D3", Line: 1, Start: 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Cites().Ranges = %+v, want %+v", got, want)
	}
}

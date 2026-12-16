package record

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestMentionsFindEachIDStandingAsAWord(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []ID
	}{
		{"each kind's id and a research report's", "D1, Q2 (F3) and E4 rest on R6.", []ID{"D1", "Q2", "F3", "E4", "R6"}},
		{"an id in a code span or after a quote", "`ledger show D12` and \"Q3\"", []ID{"D12", "Q3"}},
		{"an id before a marker or an apostrophe", "D1 (Claude's call), D2's", []ID{"D1", "D2"}},
		{"an id ending a sentence", "We chose D2. Then Q3, and R6.", []ID{"D2", "Q3", "R6"}},
		{"not an id beside a letter beyond ASCII", "éD1, D1é, D1\u0301, ДD2 and D2٣", nil},
		{"not a model's size", "a 0.8B, a 2B and a 27B model", nil},
		{"not an id inside a word", "AD1, D1x, D1_2, ID3", nil},
		{"not a number with a leading zero", "D01 and D0", nil},
		{"not a prefix no kind has", "X1, B2 and C3", nil},
		{"not an id past nine digits", "D1234567890", nil},
		{"each kind's random id", "D7k2mx, Q2abcd (F9zzzz) and E3hjkm.", []ID{"D7k2mx", "Q2abcd", "F9zzzz", "E3hjkm"}},
		{"a random id beside a numbered one", "D7k2mx replaces D12, which R6 found.", []ID{"D7k2mx", "D12", "R6"}},
		{"a long number, not a random id cut short", "D23456789", []ID{"D23456789"}},
		{"not a word that starts as a kind's prefix does", "Draft, Every, Event and Queue; Fix and Exit", nil},
		{"not a random id inside a word", "AD7k2mx, D7k2mxq, D7k2mx_, D7k2mxé", nil},
		{"not a random id with a character the set leaves out", "D2abci, D2abcl, D2abco, D2abc0, D2abc1 and D2ABCD", nil},
		{"not a random id starting with no digit from 2 to 9", "D1abcd and D0abcd", nil},
		{"not a random research report", "R2abcd", nil},
	}
	sc := DefaultKinds().Scanner()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []ID
			for _, m := range sc.Mentions(tt.text) {
				got = append(got, m.ID)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("Mentions(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestMentionsSayWhereEachIDSits(t *testing.T) {
	got := DefaultKinds().Scanner().Mentions("# Plan\n\n- One (D1).\r\n- Two (Q12).\n")

	want := []Mention{{ID: "D1", Line: 3, Start: 7, End: 9}, {ID: "Q12", Line: 4, Start: 7, End: 10}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Mentions() = %+v, want %+v", got, want)
	}
}

func TestMentionsReadAKindOfAProjectsOwnByItsPrefix(t *testing.T) {
	ks := Kinds{table: append(DefaultKinds().table, Kind{Prefix: "DX", Name: "design", MadeBy: "design"})}

	var got []ID
	for _, m := range ks.Scanner().Mentions("DX3 beside D3, DX7k2mx and D7k2mx") {
		got = append(got, m.ID)
	}

	if want := []ID{"DX3", "D3", "DX7k2mx", "D7k2mx"}; !slices.Equal(got, want) {
		t.Errorf("Mentions() with a kind DX = %v, want %v", got, want)
	}
}

func TestRanges(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"D1 to D3", []string{"D1 to D3"}},
		{"D1 through D3", []string{"D1 through D3"}},
		{"D1-D3", []string{"D1-D3"}},
		{"D1 – D3", []string{"D1 – D3"}},
		{"E1—E2", []string{"E1—E2"}},
		{"D1…D3", []string{"D1…D3"}},
		{"D1...D3", []string{"D1...D3"}},
		{"D1..D3", []string{"D1..D3"}},
		{"R1 to R3", []string{"R1 to R3"}},
		{"D1-3", []string{"D1-3"}},
		{"D149–151", []string{"D149–151"}},
		{"Q1—3", []string{"Q1—3"}},
		{"Q1…3", []string{"Q1…3"}},
		{"D1..3", []string{"D1..3"}},
		{"D1...3", []string{"D1...3"}},
		{"D1 to D3 to D5", []string{"D1 to D3", "D3 to D5"}},
		{"E1 to 10 GB", nil},
		{"E1 to 200 dictations", nil},
		{"E1 - 10 GB", nil},
		{"D1 to E1", nil},
		{"D1, D2 and D3", nil},
		{"D1-style keys", nil},
		{"D1-3rd", nil},
		{"D1-3é", nil},
		{"Q1 … 3", nil},
		{"D1 - 3", nil},
		{"D1....3", nil},
		{"D7k2mx to D3abcd", nil},
		{"D7k2mx-D3abcd", nil},
		{"D1 to D3abcd", nil},
		{"D3abcd to D5", nil},
		{"D7k2mx-3", nil},
		{"D7k2mx…3", nil},
	}
	sc := DefaultKinds().Scanner()
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			var got []string
			for _, r := range sc.Cites(tt.text).Ranges {
				got = append(got, r.Text)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("Cites(%q).Ranges = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestRewriteMovesEveryIDAtOnce(t *testing.T) {
	to := map[ID]ID{"D4": "D6", "D6": "D8", "Q1": "Q2"}

	got := DefaultKinds().Scanner().rewrite("D4 replaces D6; D4's Q1, not AD4 or D41.", moving(to))

	if want := "D6 replaces D8; D6's Q2, not AD4 or D41."; got != want {
		t.Errorf("rewrite() = %q, want %q", got, want)
	}
}

// moving moves each id to maps, and leaves every other as it is.
func moving(to map[ID]ID) func(ID) ID {
	return func(id ID) ID {
		if n, ok := to[id]; ok {
			return n
		}
		return id
	}
}

func FuzzMentions(f *testing.F) {
	for _, seed := range []string{
		"D1, Q2 (F3) and E4 rest on R6.",
		"`ledger show D12` and \"Q3\"\r\nD1 (Claude's call), D2's",
		"éD1 AD1, D1x, D01, D1234567890 and D123456789, ДD2, D2٣",
		"D1 to D3 to D5; D149–151, Q1—3 and D1...D3",
		"D7k2mx replaces D12; Draft, Event, D2abci and R2abcd, D7k2mx-3 and D23456789",
	} {
		f.Add(seed)
	}
	sc := DefaultKinds().Scanner()
	f.Fuzz(func(t *testing.T, text string) {
		mentions := sc.Mentions(text)
		lines := strings.Split(text, "\n")
		to := make(map[ID]ID)
		var want []ID
		for _, m := range mentions {
			if got := lines[m.Line-1][m.Start:m.End]; got != string(m.ID) {
				t.Fatalf("Mentions(%q) found %s at line %d, bytes %d to %d, which hold %q", text, m.ID, m.Line, m.Start, m.End, got)
			}
			to[m.ID] = ID(m.ID.Prefix() + "1")
			want = append(want, to[m.ID])
		}
		if got := sc.rewrite(text, moving(nil)); got != text {
			t.Fatalf("rewrite(%q) moving nothing = %q", text, got)
		}
		moved := sc.rewrite(text, moving(to))
		var got []ID
		for _, m := range sc.Mentions(moved) {
			got = append(got, m.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("rewrite(%q) moving each id to its kind's 1 = %q, which names %v; want %v", text, moved, got, want)
		}
	})
}

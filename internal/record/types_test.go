package record

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestStatusCanBecome(t *testing.T) {
	tests := []struct {
		from Status
		want []Status // every status it may move to
	}{
		{StatusPlanned, []Status{StatusRunning, StatusDone, StatusDropped}},
		{StatusRunning, []Status{StatusDone, StatusDropped}},
		{StatusDone, nil},
		{StatusDropped, nil},
	}
	for _, tt := range tests {
		t.Run(string(tt.from), func(t *testing.T) {
			var got []Status
			for _, next := range Statuses() {
				if tt.from.CanBecome(next) {
					got = append(got, next)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s can become %v, want %v", tt.from, got, tt.want)
			}
		})
	}
}

func TestParseIDReads(t *testing.T) {
	tests := []struct {
		in         string
		wantPrefix Prefix
		wantNumber int
	}{
		{"D1", "D", 1},
		{"Q12", "Q", 12},
		{"R6", "R", 6},
		{"XY123456789", "XY", 123456789},
		{"D7k2mx", "D", 0},
		{"Q2abcd", "Q", 0},
		{"F9zzzz", "F", 0},
		{"E3hjkm", "E", 0},
		{"XY2pqrs", "XY", 0},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			id, err := ParseID(tt.in)
			if err != nil || id.Prefix() != tt.wantPrefix || id.Number() != tt.wantNumber {
				t.Errorf("ParseID(%q) = %s (%s, %d), %v; want %s, %d", tt.in, id, id.Prefix(), id.Number(), err, tt.wantPrefix, tt.wantNumber)
			}
		})
	}
}

func TestParseIDRefuses(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"a lower-case prefix", "d1"},
		{"a leading zero", "D01"},
		{"a zero", "D0"},
		{"no number", "D"},
		{"no prefix", "12"},
		{"a number too long to be one", "D1234567890"},
		{"a space", "D 1"},
		{"nothing", ""},
		{"a random id starting 1", "D1abcd"},
		{"a random id starting 0", "D0abcd"},
		{"a random id starting with a letter", "Dk2mxa"},
		{"a random id holding an i", "D2abci"},
		{"a random id holding an l", "D2abcl"},
		{"a random id holding an o", "D2abco"},
		{"a random id holding a 0", "D2abc0"},
		{"a random id holding a 1", "D2abc1"},
		{"a random id in capitals", "D2ABCD"},
		{"a random id a character short", "D2abc"},
		{"a random id a character long", "D2abcde"},
		{"a random research report", "R2abcd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseID(tt.in); !errors.Is(err, ErrNotAnID) {
				t.Errorf("ParseID(%q) error = %v, want ErrNotAnID", tt.in, err)
			}
		})
	}
}

func TestRandomIDHasItsKindsPrefixADigitThenFourOfTheSet(t *testing.T) {
	firsts, rests := make(map[rune]bool), make(map[rune]bool)
	for range 1000 {
		id := RandomID("D")

		rest, ok := strings.CutPrefix(string(id), "D")
		if !ok || len(rest) != 5 || !strings.ContainsRune("23456789", rune(rest[0])) ||
			strings.Trim(rest[1:], "23456789abcdefghjkmnpqrstuvwxyz") != "" {
			t.Fatalf("RandomID(D) = %s, want D, a digit from 2 to 9, then four of 2 to 9 and a to z but i, l and o", id)
		}
		if _, err := ParseID(string(id)); err != nil {
			t.Fatalf("ParseID(RandomID(D) = %s) error = %v", id, err)
		}
		if id.Number() != 0 {
			t.Fatalf("RandomID(D) = %s, which reads as number %d; want a letter among its characters", id, id.Number())
		}
		firsts[rune(rest[0])] = true
		for _, r := range rest[1:] {
			rests[r] = true
		}
	}

	// A character a thousand draws never take is drawn from no more than
	// once in 10^50 runs.
	if len(firsts) != 8 || len(rests) != 31 {
		t.Errorf("a thousand RandomID(D) drew %d first characters and %d others, want all 8 and all 31", len(firsts), len(rests))
	}
}

// A byte below 248 picks the character at its place in the set, modulo
// the set's length: 0 is 2, 1 is 3, 8 is a.
func TestRandomIDDrawsAgainWhereEveryCharacterIsADigit(t *testing.T) {
	drawn := []byte{0, 1, 2, 3, 4, 5, 8, 9, 10, 11}
	next := func() byte {
		b := drawn[0]
		drawn = drawn[1:]
		return b
	}

	got := randomID("D", next)

	if got != "D7abcd" {
		t.Errorf("randomID(D) drawing D23456 then D7abcd = %s, want D7abcd: an id of digits alone reads as a numbered one", got)
	}
}

func TestNewRulesRefuses(t *testing.T) {
	tests := []struct {
		name  string
		owner Person
		want  string
	}{
		{"no owner", "", "the record needs an owner"},
		{"Claude as the owner", "Claude", "the owner can't be Claude: Claude's calls wait on the owner's agreement"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewRules(tt.owner, nil)
			if err == nil || err.Error() != tt.want {
				t.Errorf("NewRules(%q) error = %v, want %q", tt.owner, err, tt.want)
			}
		})
	}
}

func TestTheKindsTable(t *testing.T) {
	ks := DefaultKinds()

	var got []string
	for _, k := range ks.All() {
		got = append(got, string(k.Prefix)+" "+k.Name+" made by "+string(k.MadeBy))
	}

	want := []string{"D decision made by decision", "Q question made by question", "F finding made by finding", "E experiment made by experiment"}
	if !slices.Equal(got, want) {
		t.Errorf("DefaultKinds() = %q, want %q", got, want)
	}
	if k, ok := ks.Of("R6"); ok {
		t.Errorf("Kinds.Of(R6) = %+v, want no kind: research reports are not entries", k)
	}
}

func TestKindsParse(t *testing.T) {
	tests := []struct {
		name, word string
		want       Prefix
	}{
		{"a name", "finding", "F"},
		{"a name plural", "findings", "F"},
		{"a prefix", "F", "F"},
		{"another case", "Decisions", "D"},
		{"a prefix in lower case", "q", "Q"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, err := DefaultKinds().Parse(tt.word)
			if err != nil || k.Prefix != tt.want {
				t.Errorf("Parse(%q) = %s, %v; want %s", tt.word, k.Prefix, err, tt.want)
			}
		})
	}
}

func TestKindsParseRefusesAWordNamingNoKind(t *testing.T) {
	_, err := DefaultKinds().Parse("task")

	if want := `"task" is no kind of entry: decision, question, finding or experiment`; err == nil || err.Error() != want {
		t.Errorf("Parse(task) error = %v, want %q", err, want)
	}
}

func TestKindsEntryOf(t *testing.T) {
	tests := []struct {
		id   ID
		want string // the error; "" for the kind's name
	}{
		{"D4", ""},
		{"E2", ""},
		{"R6", "R6 is a research report, in research/, not an entry"},
		{"X5", "X5 is no entry's id: an entry's id starts D, Q, F or E"},
	}
	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			k, err := DefaultKinds().EntryOf(tt.id)

			if tt.want == "" && (err != nil || k.Prefix != tt.id.Prefix()) {
				t.Errorf("EntryOf(%s) = %+v, %v; want its kind", tt.id, k, err)
			}
			if tt.want != "" && (err == nil || err.Error() != tt.want) {
				t.Errorf("EntryOf(%s) error = %v, want %q", tt.id, err, tt.want)
			}
		})
	}
}

func TestRulesParsePerson(t *testing.T) {
	rules, err := NewRules("Lee", []Person{"Dalia"})
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"Lee", "Claude", "Dalia"} {
		if got, err := rules.ParsePerson("--for", who); err != nil || got != Person(who) {
			t.Errorf("ParsePerson(%q) = %q, %v; want them", who, got, err)
		}
	}

	_, err = rules.ParsePerson("--for", "Natasha")

	if want := `--for must be one of Lee, Claude or Dalia, not "Natasha"`; err == nil || err.Error() != want {
		t.Errorf("ParsePerson(Natasha) error = %v, want %q", err, want)
	}
}

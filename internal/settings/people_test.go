package settings

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

// listed is the text of the people file listing Lee and Dalia, and counsel
// among the contacts, as EncodePeople writes it: a blank line after each.
const listed = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n"

// listedTight is listed as the people file was first written, with no
// blank line after each entry.
const listedTight = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n" +
	"]\n"

// listedWho is who listed lists.
var listedWho = Who{
	People:   []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p7dxw2", Name: "Dalia"}},
	Contacts: []record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
}

func TestEncodePeopleWritesEachPersonAndContactOneALineWithABlankLineAfter(t *testing.T) {
	if got := string(EncodePeople(listedWho)); got != listed {
		t.Errorf("EncodePeople() = %q, want %q", got, listed)
	}
}

func TestParsePeopleReadsTheFileWithAndWithoutBlankLines(t *testing.T) {
	for _, text := range []string{listed, listedTight} {
		got, err := ParsePeople([]byte(text))

		if err != nil || !reflect.DeepEqual(got, listedWho) {
			t.Errorf("ParsePeople(%q) = %+v, %v; want %+v", text, got, err, listedWho)
		}
	}
}

func TestParsePeopleReadsBackWhatEncodePeopleWrote(t *testing.T) {
	tests := []struct {
		name string
		who  Who
	}{
		{"no one", Who{}},
		{"Lee, Dalia and counsel", listedWho},
		{"a name holding quotes and a tab", Who{People: []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee \"the first\"\tand \\ more"}}}},
		{"one who has left", Who{People: []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p3t6h5", Name: "Dana", Left: "2026-12-17"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePeople(EncodePeople(tt.who))

			if err != nil || len(got.People) != len(tt.who.People) || len(got.Contacts) != len(tt.who.Contacts) ||
				(len(tt.who.People) > 0 && !reflect.DeepEqual(got.People, tt.who.People)) {
				t.Errorf("ParsePeople(EncodePeople(%+v)) = %+v, %v", tt.who, got, err)
			}
		})
	}
}

func TestParsePeopleRefuses(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "a person's id not of a person's shape",
			text: "people = [\n  { id = \"c7hw2d\", name = \"Lee\" },\n]\n",
			want: `.ledger/people.toml: people: "c7hw2d" is not an id of the shape Ledger gives for a person, such as p4tq8n`,
		},
		{
			name: "a contact with no name",
			text: "contacts = [\n  { id = \"c7hw2d\", name = \" \" },\n]\n",
			want: ".ledger/people.toml: contacts: c7hw2d: no name is given",
		},
		{
			name: "a person named Claude",
			text: "people = [\n  { id = \"p4tq8n\", name = \"claude\" },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n: no one but Claude goes by the name Claude",
		},
		{
			name: "a key it doesn't know",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\", email = \"x\" },\n]\n",
			want: `.ledger/people.toml: unknown key "people.email"`,
		},
		{
			name: "an id listed twice",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n  { id = \"p4tq8n\", name = \"Sam\" },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed twice, as Lee and Sam: keep the line with the name they go by now",
		},
		{
			name: "an id listed three times",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n  { id = \"p4tq8n\", name = \"Leo\" },\n  { id = \"p4tq8n\", name = \"Lew\" },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed 3 times, as Lee, Leo and Lew: keep the line with the name they go by now",
		},
		{
			name: "an id listed twice, renamed on one branch and marked as having left on another",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Sam\", left = 2026-12-17 },\n  { id = \"p4tq8n\", name = \"Samantha\" },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed twice, as Sam and Samantha: keep one line, with the name they go by now and left = 2026-12-17, the earlier day they left",
		},
		{
			name: "an id listed twice, marked as having left on two days",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Sam\", left = 2026-12-18 },\n  { id = \"p4tq8n\", name = \"Sam\", left = 2026-12-17 },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed twice, as Sam and Sam: keep one line, with the name they go by now and left = 2026-12-17, the earlier day they left",
		},
		{
			name: "a person and a contact of one name",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Dalia\" },\n]\ncontacts = [\n  { id = \"c7hw2d\", name = \"dalia\" },\n]\n",
			want: ".ledger/people.toml: Dalia is listed twice, as p4tq8n and c7hw2d: keep one line",
		},
		{
			name: "two people whose ids aren't of a person's shape",
			text: "people = [\n  { id = \"x1\", name = \"Lee\" },\n  { id = \"x2\", name = \"Sam\" },\n]\n",
			want: ".ledger/people.toml: people: \"x1\" is not an id of the shape Ledger gives for a person, such as p4tq8n\n" +
				".ledger/people.toml: people: \"x2\" is not an id of the shape Ledger gives for a person, such as p4tq8n",
		},
		{
			name: "a person and a contact with no name",
			text: "people = [\n  { id = \"p4tq8n\", name = \"\" },\n]\ncontacts = [\n  { id = \"c7hw2d\", name = \"\" },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n: no name is given\n.ledger/people.toml: contacts: c7hw2d: no name is given",
		},
		{
			name: "a contact marked as having left",
			text: "contacts = [\n  { id = \"c7hw2d\", name = \"counsel\", left = 2026-12-17 },\n]\n",
			want: `.ledger/people.toml: unknown key "contacts.left"`,
		},
		{
			name: "left given as text",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\", left = \"2026-12-17\" },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n: left is \"2026-12-17\", and is the day they left, as a date, with no quotes, such as left = 2026-12-17",
		},
		{
			name: "left given as a time of day",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\", left = 2026-12-17T10:00:00Z },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n: left is 2026-12-17 10:00:00 +0000 UTC, and is the day they left, as a date, with no quotes, such as left = 2026-12-17",
		},
		{
			name: "a name shaped as an id",
			text: "people = [\n  { id = \"p4tq8n\", name = \"p7dxw2\" },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n: p7dxw2 is shaped as a person's id, and no one goes by an id as their name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePeople([]byte(tt.text))

			if err == nil || err.Error() != tt.want {
				t.Errorf("ParsePeople() error = %v, want %q", err, tt.want)
			}
		})
	}
}

// withSam is listed with Sam added, written whole as EncodePeople writes it.
const withSam = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
	"  { id = \"p8nbdy\", name = \"Sam\" },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n"

// Two people added on two branches sit together once git's union merges
// them; Ledger's next write gives back each its blank line.
func TestAddPersonWritesTheWholeFileWithABlankLineAfterEachEntry(t *testing.T) {
	tests := []struct {
		name, text string
	}{
		{"a blank line after each", listed},
		{"no blank lines, as first written", listedTight},
		{
			"two lines set together by a union merge",
			"people = [\n" +
				"  { id = \"p4tq8n\", name = \"Lee\" },\n" +
				"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
				"]\n\n" +
				"contacts = [\n" +
				"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
				"]\n",
		},
		{
			"each list on one line",
			"people = [{ id = \"p4tq8n\", name = \"Lee\" }, { id = \"p7dxw2\", name = \"Dalia\" }]\n" +
				"contacts = [{ id = \"c7hw2d\", name = \"counsel\" }]\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AddPerson([]byte(tt.text), record.Named[record.Person]{ID: "p8nbdy", Name: "Sam"})

			if err != nil || string(got) != withSam {
				t.Errorf("AddPerson() = %q, %v; want %q", got, err, withSam)
			}
		})
	}
}

func TestAddContactAddsTheListWhereThereIsNone(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"no file", "", "people = [\n]\n\ncontacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n\n]\n"},
		{
			"people alone, with no line break at the end",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n\n]\n\ncontacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n\n]\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AddContact([]byte(tt.text), record.Named[record.Contact]{ID: "c9zeuw", Name: "accountant"})

			if err != nil || string(got) != tt.want {
				t.Errorf("AddContact() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestAddContactRefuses(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{
			"an id listed already",
			listed,
			".ledger/people.toml: c7hw2d is listed twice, as counsel and accountant: keep the line with the name they go by now",
		},
		{
			"a file that doesn't read",
			"contacts = [\n",
			`.ledger/people.toml: toml: line 1 (last key "contacts"): unexpected EOF; expected value`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := AddContact([]byte(tt.text), record.Named[record.Contact]{ID: "c7hw2d", Name: "accountant"})

			if err == nil || err.Error() != tt.want {
				t.Errorf("AddContact() error = %v, want %q", err, tt.want)
			}
		})
	}
}

// withDaliaLeft is listed with Dalia marked as having left, written whole as
// EncodePeople writes it.
const withDaliaLeft = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\", left = 2026-12-17 },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n"

func TestMarkLeftKeepsTheLineAndAddsTheDayAsADate(t *testing.T) {
	got, err := MarkLeft([]byte(listedTight), "p7dxw2", "2026-12-17")

	if err != nil || string(got) != withDaliaLeft {
		t.Fatalf("MarkLeft(p7dxw2) = %q, %v; want %q", got, err, withDaliaLeft)
	}
	who, err := ParsePeople(got)
	if want := (record.Named[record.Person]{ID: "p7dxw2", Name: "Dalia", Left: "2026-12-17"}); err != nil || who.People[1] != want {
		t.Errorf("ParsePeople(MarkLeft()) = %+v, %v; want Dalia read back as %+v", who.People, err, want)
	}
}

func TestMarkLeftRefusesAnIDNoneOfThePeopleHas(t *testing.T) {
	for _, id := range []record.Person{"p9gxne", "c7hw2d"} {
		if _, err := MarkLeft([]byte(listed), id, "2026-12-17"); err == nil || err.Error() != ".ledger/people.toml lists no one of the people as "+string(id) {
			t.Errorf("MarkLeft(%s) error = %v, want it refused, as none of the people", id, err)
		}
	}
}

package settings

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

// listed is the text of the people file listing Lee and Dalia, and counsel
// among the contacts, as EncodePeople writes it.
const listed = "people = [\n" +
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

func TestEncodePeopleWritesEachPersonAndContactOneALine(t *testing.T) {
	if got := string(EncodePeople(listedWho)); got != listed {
		t.Errorf("EncodePeople() = %q, want %q", got, listed)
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
			want: ".ledger/people.toml: contacts: c7hw2d has no name",
		},
		{
			name: "a person named Claude",
			text: "people = [\n  { id = \"p4tq8n\", name = \"claude\" },\n]\n",
			want: ".ledger/people.toml: people: p4tq8n is named Claude, the name Claude goes by",
		},
		{
			name: "a key it doesn't know",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\", email = \"x\" },\n]\n",
			want: `.ledger/people.toml: unknown key "people.email"`,
		},
		{
			name: "an id listed twice",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n  { id = \"p4tq8n\", name = \"Sam\" },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed twice, as Lee and Sam: keep one line",
		},
		{
			name: "an id listed three times",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n  { id = \"p4tq8n\", name = \"Leo\" },\n  { id = \"p4tq8n\", name = \"Lew\" },\n]\n",
			want: ".ledger/people.toml: p4tq8n is listed 3 times, as Lee, Leo and Lew: keep one line",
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
			want: ".ledger/people.toml: people: p4tq8n has no name\n.ledger/people.toml: contacts: c7hw2d has no name",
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

func TestAddPersonAddsALineLastAmongThePeopleKeepingEveryOther(t *testing.T) {
	got, err := AddPerson([]byte(listed), record.Named[record.Person]{ID: "p8nbdy", Name: "Sam"})

	want := "people = [\n" +
		"  { id = \"p4tq8n\", name = \"Lee\" },\n" +
		"  { id = \"p7dxw2\", name = \"Dalia\" },\n" +
		"  { id = \"p8nbdy\", name = \"Sam\" },\n" +
		"]\n\n" +
		"contacts = [\n" +
		"  { id = \"c7hw2d\", name = \"counsel\" },\n" +
		"]\n"
	if err != nil || string(got) != want {
		t.Errorf("AddPerson() = %q, %v; want %q", got, err, want)
	}
}

func TestAddContactAddsTheListWhereThereIsNone(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"no file", "", "contacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n]\n"},
		{
			"people alone, with no line break at the end",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]\n\ncontacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n]\n",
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
			".ledger/people.toml: c7hw2d is listed twice, as counsel and accountant: keep one line",
		},
		{
			"contacts listed on one line",
			"contacts = [{ id = \"c8a8e2\", name = \"Dalia\" }]\n",
			".ledger/people.toml: contacts isn't listed one a line, as contacts = [ on a line of its own, then each on a line, then ], so nothing can be added to it: write it so, then run the command again",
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

func TestDropFormerTakesOutTheOwnerAndPeopleKeepingEveryOtherLine(t *testing.T) {
	text := "# Ledger\nformat = 6\nowner = \"Lee\" # the owner\npeople = [\"Dalia\", \"counsel\"]\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n"

	got, err := DropFormer([]byte(text))

	want := "# Ledger\nformat = 6\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n"
	if err != nil || string(got) != want {
		t.Fatalf("DropFormer() = %q, %v; want %q", got, err, want)
	}
}

func TestDropFormerRefusesPeopleOverSeveralLines(t *testing.T) {
	text := "format = 6\nowner = \"Lee\"\npeople = [\n  \"Dalia\",\n]\n"

	_, err := DropFormer([]byte(text))

	want := `.ledger.toml: owner and people aren't each on a line of their own, as people = ["Dalia"], so they can't be moved: put each on one line, then run ledger migrate again`
	if err == nil || err.Error() != want {
		t.Errorf("DropFormer() error = %v, want %q", err, want)
	}
}

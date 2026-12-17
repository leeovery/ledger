package settings

import (
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

// listed is the text of the people file listing Lee and Dalia, counsel
// among the contacts and GitHub checks among the services, as EncodePeople
// writes it: a blank line after each.
const listed = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n\n" +
	"services = [\n" +
	"  { id = \"s4abcd\", name = \"GitHub checks\" },\n\n" +
	"]\n"

// listedTight is listed as the people file was first written, with no
// blank line after each entry.
const listedTight = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n" +
	"]\n\n" +
	"services = [\n" +
	"  { id = \"s4abcd\", name = \"GitHub checks\" },\n" +
	"]\n"

// listedWho is who listed lists.
var listedWho = Who{
	People:   []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p7dxw2", Name: "Dalia"}},
	Contacts: []record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
	Services: []record.Named[record.Service]{{ID: "s4abcd", Name: "GitHub checks"}},
}

func TestEncodePeopleWritesEachPersonContactAndServiceOneALineWithABlankLineAfter(t *testing.T) {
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
		{"a service alone", Who{Services: []record.Named[record.Service]{{ID: "s4abcd", Name: "GitHub checks"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePeople(EncodePeople(tt.who))

			if err != nil || len(got.People) != len(tt.who.People) || len(got.Contacts) != len(tt.who.Contacts) || len(got.Services) != len(tt.who.Services) ||
				(len(tt.who.People) > 0 && !reflect.DeepEqual(got.People, tt.who.People)) ||
				(len(tt.who.Services) > 0 && !reflect.DeepEqual(got.Services, tt.who.Services)) {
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
			want: `.ledger/people.toml: unknown key "contacts.left": a contact never leaves, nor is removed`,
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
			want: ".ledger/people.toml: people: p4tq8n: p7dxw2 is shaped as a person's id, and an id is never a name",
		},
		{
			name: "a service's id not of a service's shape",
			text: "services = [\n  { id = \"p4tq8n\", name = \"GitHub checks\" },\n]\n",
			want: `.ledger/people.toml: services: "p4tq8n" is not an id of the shape Ledger gives for a service, such as s4abcd`,
		},
		{
			name: "a service named Claude",
			text: "services = [\n  { id = \"s4abcd\", name = \"Claude\" },\n]\n",
			want: ".ledger/people.toml: services: s4abcd: no one but Claude goes by the name Claude",
		},
		{
			name: "a name shaped as a service's id",
			text: "services = [\n  { id = \"s4abcd\", name = \"s5bcde\" },\n]\n",
			want: ".ledger/people.toml: services: s4abcd: s5bcde is shaped as a service's id, and an id is never a name",
		},
		{
			name: "a service's id listed twice",
			text: "services = [\n  { id = \"s4abcd\", name = \"GitHub checks\" },\n  { id = \"s4abcd\", name = \"CI\" },\n]\n",
			want: ".ledger/people.toml: s4abcd is listed twice, as GitHub checks and CI: keep the line with the name it goes by now",
		},
		{
			name: "a service's id listed twice, renamed on one branch and removed on another",
			text: "services = [\n  { id = \"s4abcd\", name = \"GitHub checks\", removed = 2026-12-17 },\n  { id = \"s4abcd\", name = \"CI\" },\n]\n",
			want: ".ledger/people.toml: s4abcd is listed twice, as GitHub checks and CI: keep one line, with the name it goes by now and removed = 2026-12-17, the earlier day it was removed",
		},
		{
			name: "a service's id listed twice, removed on two days",
			text: "services = [\n  { id = \"s4abcd\", name = \"CI\", removed = 2026-12-18 },\n  { id = \"s4abcd\", name = \"CI\", removed = 2026-12-17 },\n]\n",
			want: ".ledger/people.toml: s4abcd is listed twice, as CI and CI: keep one line, with the name it goes by now and removed = 2026-12-17, the earlier day it was removed",
		},
		{
			name: "two services of one name, one of them removed",
			text: "services = [\n  { id = \"s4abcd\", name = \"CI\", removed = 2026-12-17 },\n  { id = \"s5bcde\", name = \"ci\" },\n]\n",
			want: ".ledger/people.toml: CI is listed twice, as s4abcd and s5bcde: keep one line",
		},
		{
			name: "a service's removed that isn't a date",
			text: "services = [\n  { id = \"s4abcd\", name = \"GitHub checks\", removed = \"2026-12-17\" },\n]\n",
			want: ".ledger/people.toml: services: s4abcd: removed is \"2026-12-17\", and is the day it was removed, as a date, with no quotes, such as removed = 2026-12-17",
		},
		{
			name: "a person marked removed",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\", removed = 2026-12-17 },\n]\n",
			want: `.ledger/people.toml: unknown key "people.removed": only a service is removed, and one of the people leaves, marked left`,
		},
		{
			name: "a contact marked removed",
			text: "contacts = [\n  { id = \"c7hw2d\", name = \"counsel\", removed = 2026-12-17 },\n]\n",
			want: `.ledger/people.toml: unknown key "contacts.removed": a contact never leaves, nor is removed`,
		},
		{
			name: "a service named as one of the people",
			text: "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]\nservices = [\n  { id = \"s4abcd\", name = \"lee\" },\n]\n",
			want: ".ledger/people.toml: Lee is listed twice, as p4tq8n and s4abcd: keep one line",
		},
		{
			name: "a service named as a contact",
			text: "contacts = [\n  { id = \"c7hw2d\", name = \"CI\" },\n]\nservices = [\n  { id = \"s4abcd\", name = \"ci\" },\n]\n",
			want: ".ledger/people.toml: CI is listed twice, as c7hw2d and s4abcd: keep one line",
		},
		{
			name: "two services of one name",
			text: "services = [\n  { id = \"s4abcd\", name = \"GitHub checks\" },\n  { id = \"s5bcde\", name = \"github checks\" },\n]\n",
			want: ".ledger/people.toml: GitHub checks is listed twice, as s4abcd and s5bcde: keep one line",
		},
		{
			name: "a service marked as having left",
			text: "services = [\n  { id = \"s4abcd\", name = \"GitHub checks\", left = 2026-12-17 },\n]\n",
			want: `.ledger/people.toml: unknown key "services.left": only the people leave, and a service is removed, marked removed`,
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
	"]\n\n" +
	"services = [\n" +
	"  { id = \"s4abcd\", name = \"GitHub checks\" },\n\n" +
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
				"]\n\n" +
				"services = [\n" +
				"  { id = \"s4abcd\", name = \"GitHub checks\" },\n\n" +
				"]\n",
		},
		{
			"each list on one line",
			"people = [{ id = \"p4tq8n\", name = \"Lee\" }, { id = \"p7dxw2\", name = \"Dalia\" }]\n" +
				"contacts = [{ id = \"c7hw2d\", name = \"counsel\" }]\n" +
				"services = [{ id = \"s4abcd\", name = \"GitHub checks\" }]\n",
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
		{"no file", "", "people = [\n]\n\ncontacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n\n]\n\nservices = [\n]\n"},
		{
			"people alone, with no line break at the end",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]",
			"people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n\n]\n\ncontacts = [\n  { id = \"c9zeuw\", name = \"accountant\" },\n\n]\n\nservices = [\n]\n",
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
	"]\n\n" +
	"services = [\n" +
	"  { id = \"s4abcd\", name = \"GitHub checks\" },\n\n" +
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

// listed7 is listed as format 7 lists it: no services, which format 8
// brings.
const listed7 = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n"

func TestEncodeFormat7PeopleWritesNoServices(t *testing.T) {
	if got := string(EncodeFormat7People(listedWho)); got != listed7 {
		t.Errorf("EncodeFormat7People() = %q, want %q", got, listed7)
	}
}

// The migration to format 8 adds the services' list as EncodePeople writes
// it, keeping every line before it as it is.
func TestWithServicesAddsAnEmptyListAfterTheRest(t *testing.T) {
	const services = "\nservices = [\n]\n"
	tests := []struct {
		name, text string
	}{
		{"as format 7 writes it", listed7},
		{"as first written, with no blank lines", "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]\n\ncontacts = [\n]\n"},
		{"by hand, with a comment and no line break at the end", "# who\npeople = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(WithServices([]byte(tt.text)))

			if want := strings.TrimSuffix(tt.text, "\n") + "\n" + services; got != want {
				t.Errorf("WithServices(%q) = %q, want %q", tt.text, got, want)
			}
			if _, err := ParsePeople([]byte(got)); err != nil {
				t.Errorf("ParsePeople(WithServices(%q)) error = %v", tt.text, err)
			}
		})
	}
	if got, want := string(WithServices([]byte(listed7))), string(EncodePeople(Who{People: listedWho.People, Contacts: listedWho.Contacts})); got != want {
		t.Errorf("WithServices(listed7) = %q, want what EncodePeople writes of the same people, %q", got, want)
	}
}

// withNightly is listed with the service Nightly build added, written whole
// as EncodePeople writes it.
const withNightly = "people = [\n" +
	"  { id = \"p4tq8n\", name = \"Lee\" },\n\n" +
	"  { id = \"p7dxw2\", name = \"Dalia\" },\n\n" +
	"]\n\n" +
	"contacts = [\n" +
	"  { id = \"c7hw2d\", name = \"counsel\" },\n\n" +
	"]\n\n" +
	"services = [\n" +
	"  { id = \"s4abcd\", name = \"GitHub checks\" },\n\n" +
	"  { id = \"s5bcde\", name = \"Nightly build\" },\n\n" +
	"]\n"

func TestAddServiceAddsALineAtTheEndOfTheServices(t *testing.T) {
	got, err := AddService([]byte(listedTight), record.Named[record.Service]{ID: "s5bcde", Name: "Nightly build"})

	if err != nil || string(got) != withNightly {
		t.Errorf("AddService() = %q, %v; want %q", got, err, withNightly)
	}
}

func TestAddServiceRefusesAServicesNameAnotherGoesBy(t *testing.T) {
	_, err := AddService([]byte(listed), record.Named[record.Service]{ID: "s5bcde", Name: "Dalia"})

	if want := ".ledger/people.toml: Dalia is listed twice, as p7dxw2 and s5bcde: keep one line"; err == nil || err.Error() != want {
		t.Errorf("AddService(Dalia) error = %v, want %q", err, want)
	}
}

// withChecksRemoved is withNightly with GitHub checks marked removed on 17
// Dec.
var withChecksRemoved = strings.Replace(withNightly, `name = "GitHub checks" }`, `name = "GitHub checks", removed = 2026-12-17 }`, 1)

// A removed service keeps its line, as one taken out comes back in a merge
// by union (D3kx4v).
func TestMarkRemovedMarksTheServicesLineKeepingIt(t *testing.T) {
	got, err := MarkRemoved([]byte(withNightly), "s4abcd", "2026-12-17")

	if err != nil || string(got) != withChecksRemoved {
		t.Errorf("MarkRemoved(s4abcd) = %q, %v; want %q", got, err, withChecksRemoved)
	}
	who, err := ParsePeople(got)
	if want := (record.Named[record.Service]{ID: "s4abcd", Name: "GitHub checks", Left: "2026-12-17"}); err != nil || who.Services[0] != want {
		t.Errorf("ParsePeople() of a removed service = %+v, %v; want %+v", who.Services, err, want)
	}
}

func TestBringBackTakesTheMarkOffARemovedService(t *testing.T) {
	got, err := BringBack([]byte(withChecksRemoved), "s4abcd")

	if err != nil || string(got) != withNightly {
		t.Errorf("BringBack(s4abcd) = %q, %v; want %q", got, err, withNightly)
	}
}

func TestMarkRemovedAndBringBackRefuseAnIDNoServiceHas(t *testing.T) {
	for _, id := range []record.Service{"s9gxne", "p4tq8n"} {
		want := ".ledger/people.toml lists no service as " + string(id)
		if _, err := MarkRemoved([]byte(listed), id, "2026-12-17"); err == nil || err.Error() != want {
			t.Errorf("MarkRemoved(%s) error = %v, want %q", id, err, want)
		}
		if _, err := BringBack([]byte(listed), id); err == nil || err.Error() != want {
			t.Errorf("BringBack(%s) error = %v, want %q", id, err, want)
		}
	}
}

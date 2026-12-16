package settings

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestAddPersonAddsATableAtTheEndKeepingEveryOtherLine(t *testing.T) {
	text := "format = 7 # the record's\nencrypt = true\n\n[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n"

	got, err := AddPerson([]byte(text), record.Named[record.Person]{ID: "p7dxw2", Name: "Sam"})

	want := text + "\n[[people]]\nid = \"p7dxw2\"\nname = \"Sam\"\n"
	if err != nil || string(got) != want {
		t.Errorf("AddPerson() = %q, %v; want %q", got, err, want)
	}
}

func TestAddContactAfterATableOfItsOwn(t *testing.T) {
	text := "format = 7\n\n[page_limits]\n\".ledger/now.md\" = 60"

	got, err := AddContact([]byte(text), record.Named[record.Contact]{ID: "c7hw2d", Name: "counsel"})
	if err != nil {
		t.Fatalf("AddContact() error = %v", err)
	}

	s, err := Parse(got)
	if err != nil || len(s.Contacts) != 1 || s.Contacts[0].Name != "counsel" || s.PageLimits[".ledger/now.md"] != 60 {
		t.Errorf("Parse(AddContact()) = %+v, %v; want counsel added and now.md's limit kept\n%s", s, err, got)
	}
}

func TestAddPersonRefusesAnIDListedAlready(t *testing.T) {
	text := "format = 7\n[[contacts]]\nid = \"c7hw2d\"\nname = \"counsel\"\n"

	_, err := AddContact([]byte(text), record.Named[record.Contact]{ID: "c7hw2d", Name: "accountant"})

	if want := ".ledger.toml: the id c7hw2d is listed twice"; err == nil || err.Error() != want {
		t.Errorf("AddContact() error = %v, want %q", err, want)
	}
}

func TestMovePeopleTakesOutTheOwnerAndPeopleAndAddsTheTables(t *testing.T) {
	text := "# Ledger\nformat = 6\nowner = \"Lee\" # the owner\npeople = [\"Dalia\", \"counsel\"]\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n"
	persons := []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}}
	contacts := []record.Named[record.Contact]{{ID: "c7hw2d", Name: "Dalia"}, {ID: "c8cns2", Name: "counsel"}}

	got, err := MovePeople([]byte(text), persons, contacts)

	want := "# Ledger\nformat = 6\nencrypt = true\n\n[page_limits]\n\".ledger/now.md\" = 60\n\n" +
		"[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n\n[[contacts]]\nid = \"c7hw2d\"\nname = \"Dalia\"\n\n[[contacts]]\nid = \"c8cns2\"\nname = \"counsel\"\n"
	if err != nil || string(got) != want {
		t.Fatalf("MovePeople() = %q, %v; want %q", got, err, want)
	}
	moved, err := SetFormat(got, 7)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(moved)
	if err != nil || !reflect.DeepEqual(s.People, persons) || !reflect.DeepEqual(s.Contacts, contacts) {
		t.Errorf("Parse(MovePeople() at format 7) = %+v, %v; want the people and contacts given", s, err)
	}
}

func TestMovePeopleRefusesPeopleOverSeveralLines(t *testing.T) {
	text := "format = 6\nowner = \"Lee\"\npeople = [\n  \"Dalia\",\n]\n"

	_, err := MovePeople([]byte(text), nil, nil)

	want := `.ledger.toml: owner and people aren't each on a line of their own, as people = ["Dalia"], so they can't be moved: put each on one line, then run ledger migrate again`
	if err == nil || err.Error() != want {
		t.Errorf("MovePeople() error = %v, want %q", err, want)
	}
}

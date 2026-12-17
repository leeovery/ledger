package record

import (
	"errors"
	"slices"
	"testing"
)

func TestPersonAndContactIDsHaveTheirShape(t *testing.T) {
	tests := []struct {
		name  string
		id    string
		parse func(string) error
	}{
		{"a random person's", string(RandomPerson()), func(s string) error { _, err := ParsePersonID(s); return err }},
		{"a person's made from a name", string(PersonFromName("Lee")), func(s string) error { _, err := ParsePersonID(s); return err }},
		{"a random contact's", string(RandomContact()), func(s string) error { _, err := ParseContactID(s); return err }},
		{"a contact's made from a name", string(ContactFromName("counsel")), func(s string) error { _, err := ParseContactID(s); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.parse(tt.id); err != nil || len(tt.id) != 6 {
				t.Errorf("%s = %q, read back with %v; want a letter, a digit from 2 to 9, then four id characters", tt.name, tt.id, err)
			}
		})
	}
}

// The ids are pinned: a Ledger making another from the same name would
// rewrite a record unlike every other machine.
func TestAnIDMadeFromANameIsPinned(t *testing.T) {
	if got := PersonFromName("Lee"); got != "p938es" {
		t.Errorf("PersonFromName(Lee) = %s, want p938es", got)
	}
	if got := ContactFromName("Dalia"); got != "c8a8e2" {
		t.Errorf("ContactFromName(Dalia) = %s, want c8a8e2", got)
	}
}

func TestAnIDMadeFromANameIsTheSameEachTime(t *testing.T) {
	if a, b := PersonFromName("Lee"), PersonFromName("Lee"); a != b {
		t.Errorf("PersonFromName(Lee) = %s, then %s; want one id", a, b)
	}
	if a, b := ContactFromName("Dalia"), ContactFromName("Dalia"); a != b {
		t.Errorf("ContactFromName(Dalia) = %s, then %s; want one id", a, b)
	}
	if PersonFromName("Lee") == PersonFromName("Sam") {
		t.Errorf("PersonFromName(Lee) = PersonFromName(Sam) = %s; want two names to make two ids", PersonFromName("Lee"))
	}
}

func TestParseIDsRefuseOtherShapes(t *testing.T) {
	for _, s := range []string{"Lee", "Claude", "c7hw2d", "p1abcd", "p7abcdx", "P7abcd", "p7abco"} {
		if _, err := ParsePersonID(s); !errors.Is(err, ErrNotAPersonID) {
			t.Errorf("ParsePersonID(%q) error = %v, want ErrNotAPersonID", s, err)
		}
	}
	if _, err := ParseContactID("p4tq8n"); !errors.Is(err, ErrNotAPersonID) {
		t.Errorf("ParseContactID(p4tq8n) error = %v, want ErrNotAPersonID", err)
	}
}

func TestPeopleReadAPersonByNameOrID(t *testing.T) {
	tests := []struct {
		word string
		want Person
	}{
		{"Lee", lee},
		{"lee", lee},
		{string(dalia), dalia},
		{"Claude", Claude},
		{"claude", Claude},
	}
	for _, tt := range tests {
		t.Run(tt.word, func(t *testing.T) {
			got, err := people().Person("for", tt.word)
			if err != nil || got != tt.want {
				t.Errorf("Person(%q) = %q, %v; want %s", tt.word, got, err, tt.want)
			}
		})
	}
}

func TestPeopleRefuseAWordThatIsntOneOfThemOrNamesTwo(t *testing.T) {
	twoLees := NewPeople([]Named[Person]{{ID: lee, Name: "Lee"}, {ID: "p8nbdy", Name: "Lee"}}, nil)
	tests := []struct {
		name   string
		people People
		word   string
		want   string
	}{
		{"someone unknown", people(), "Natasha", "for names Natasha, who isn't one of the people, nor Claude"},
		{"a contact", people(), "counsel", "for names counsel, a contact: give one of the people, or Claude, and name the contact in ask or from"},
		{"a name two share", twoLees, "Lee", "for names Lee, and " + string(lee) + " and p8nbdy share that name: give the id of the one meant"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.people.Person("for", tt.word)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Person(%q) = %q, %v; want %q", tt.word, got, err, tt.want)
			}
		})
	}
	if got, err := twoLees.Person("for", "p8nbdy"); err != nil || got != "p8nbdy" {
		t.Errorf("Person(p8nbdy), of two named Lee = %q, %v; want p8nbdy, by id", got, err)
	}
}

func TestPeopleNameEachByTheirCurrentName(t *testing.T) {
	tests := []struct {
		id, want string
	}{
		{string(lee), "Lee"},
		{string(counsel), "counsel"},
		{"Claude", "Claude"},
		{"p9gone", "p9gone"},
		{"Natasha", "Natasha"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if got := people().Name(tt.id); got != tt.want {
				t.Errorf("Name(%s) = %q, want %q", tt.id, got, tt.want)
			}
		})
	}
}

func TestPeopleHandleIsTheNameUnlessShared(t *testing.T) {
	p := NewPeople([]Named[Person]{{ID: lee, Name: "Lee"}, {ID: "p8sm2k", Name: "Sam"}, {ID: "p9sm3k", Name: "Sam"}}, nil)

	if got := p.Handle(string(lee)); got != "Lee" {
		t.Errorf("Handle(%s) = %q, want Lee", lee, got)
	}
	if got := p.Handle("p8sm2k"); got != "p8sm2k" {
		t.Errorf("Handle(p8sm2k) = %q, want its id, as two share the name Sam", got)
	}
}

func TestAnyoneButItsAuthorAgreesADecision(t *testing.T) {
	w := newWorld(t)
	w.must(dec("by", "Claude"), dec("by", "Claude"))

	w.must(change("agree", "by", "Dalia", "ids", ids("D1")), dec("by", "Claude", "agreed", ids("Dalia")))

	if s := w.state(); !s.Agreed("D1") || !s.Agreed("D3") || s.ClaudesCall("D1") {
		t.Errorf("Agreed(D1) = %v, Agreed(D3) = %v; want both agreed by Dalia, though Lee's session made them", s.Agreed("D1"), s.Agreed("D3"))
	}
}

func TestReplayRefusesWithOnAnEntryNotClaudes(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D1", "date", "2026-12-01", "with", string(dalia)))

	_, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())

	if want := ".ledger/record.jsonl:1: with names whose session made an entry of Claude's, and this one is by Lee"; err == nil || err.Error() != want {
		t.Errorf("Load() error = %v, want %q", err, want)
	}
}

func TestReplayRefusesOneOfClaudesEntriesWithoutWithWhereTheRulesRequireIt(t *testing.T) {
	for _, required := range []bool{false, true} {
		w := newWorld(t)
		w.raw(dec("id", "D1", "date", "2026-12-01", "by", "Claude"))
		rules := w.rules
		rules.WithRequired = required

		_, err := Loader{Log: w.log, Rules: rules}.Load(t.Context())

		want := ""
		if required {
			want = ".ledger/record.jsonl:1: with is missing: each of Claude's entries names the person whose session made it, as ledger add gives it"
		}
		if got := errText(err); got != want {
			t.Errorf("Load(), with required %v, error = %q, want %q", required, got, want)
		}
	}
}

func TestEnsurePeopleHoldsANewLinesIDsToThePeopleAndContactsNow(t *testing.T) {
	tests := []struct {
		name  string
		entry Entry
		want  string // "" where it passes
	}{
		{"its people and contacts", Entry{By: Claude, With: lee, For: dalia, Ask: counsel, From: counsel, Agreed: []Person{dalia}}, ""},
		{"a person taken out", Entry{By: "p9gone"}, "by names p9gone, who isn't one of the people, nor Claude"},
		{"Claude in with", Entry{By: Claude, With: Claude}, "with names Claude, who isn't one of the people"},
		{"a contact taken out", Entry{By: lee, From: "c9gone"}, "from names c9gone, who isn't one of the contacts"},
		{"a name, not an id", Entry{By: "Lee"}, "by names Lee, who isn't one of the people, nor Claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewRules(people()).EnsurePeople(tt.entry)

			if got := errText(err); got != tt.want {
				t.Errorf("EnsurePeople(%+v) = %q, want %q", tt.entry, got, tt.want)
			}
		})
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestIsClaudeIsTheNameClaudeCaseAndSpaceAside(t *testing.T) {
	for word, want := range map[string]bool{"Claude": true, "claude": true, " CLAUDE ": true, "Claudette": false, "": false, "Sam": false} {
		if got := IsClaude(word); got != want {
			t.Errorf("IsClaude(%q) = %v, want %v", word, got, want)
		}
	}
}

func TestHandleNamesThePersonOrContactByNameOrByIDWhereTheNameIsShared(t *testing.T) {
	people := NewPeople(
		[]Named[Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p7dxw2", Name: "Dalia Ruiz"}, {ID: "p8nbdy", Name: "Lee"}},
		[]Named[Contact]{{ID: "c7hw2d", Name: "the accountant"}},
	)
	for id, want := range map[string]string{"p7dxw2": "Dalia Ruiz", "c7hw2d": "the accountant", "p4tq8n": "p4tq8n"} {
		if got := people.Handle(id); got != want {
			t.Errorf("Handle(%s) = %s, want %s", id, got, want)
		}
	}
}

func TestCheckNameRefusesANameNoOneCanGoBy(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{" ", "no name is given"},
		{"claude", "no one but Claude goes by the name Claude"},
		{"p4tq8n", "p4tq8n is shaped as a person's id, and no one goes by an id as their name"},
		{" c7hw2d ", "c7hw2d is shaped as a contact's id, and no one goes by an id as their name"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if err := CheckName(tt.name); err == nil || err.Error() != tt.want {
				t.Errorf("CheckName(%q) = %v, want %q", tt.name, err, tt.want)
			}
		})
	}
}

func TestCheckNameTakesANameSomeoneCanGoBy(t *testing.T) {
	for _, name := range []string{"Lee", "Jo Ann", "p4tq8", "p4tq8nn", "c1abcd"} {
		if err := CheckName(name); err != nil {
			t.Errorf("CheckName(%q) = %v, want nil", name, err)
		}
	}
}

func TestCheckPersonNameAndCheckContactNameRefuseANameTheOtherKindGoesBy(t *testing.T) {
	people := NewPeople(
		[]Named[Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p7dxw2", Name: "Dalia"}},
		[]Named[Contact]{{ID: "c7hw2d", Name: "counsel"}},
	)
	tests := []struct {
		name      string
		word      string
		asContact bool
		want      string
	}{
		{"a contact's name for a person", "Counsel", false, "counsel is a contact's name, as c7hw2d, and a person and a contact never share one"},
		{"a person's name for a contact", "dalia", true, "Dalia is the name of one of the people, as p7dxw2, and a person and a contact never share one"},
		{"a person's name for a person", "Dalia", false, ""},
		{"a contact's name for a contact", "counsel", true, ""},
		{"no one's", "Sam", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := people.CheckPersonName
			if tt.asContact {
				check = people.CheckContactName
			}
			if got := errText(check(tt.word)); got != tt.want {
				t.Errorf("checking %q, as a contact %v = %q, want %q", tt.word, tt.asContact, got, tt.want)
			}
		})
	}
}

func TestJoinedRefusesAMachinesPersonWhoIsntOneOfThePeople(t *testing.T) {
	people := NewPeople([]Named[Person]{{ID: "p4tq8n", Name: "Lee"}}, nil)
	for _, keyboard := range []Person{"", "p8nbdy"} {
		if _, ok := errors.AsType[*UnjoinedError](people.Joined(keyboard)); !ok {
			t.Errorf("Joined(%q) = %v, want an *UnjoinedError", keyboard, people.Joined(keyboard))
		}
	}
	if err := people.Joined("p4tq8n"); err != nil {
		t.Errorf("Joined(p4tq8n) = %v, want nil", err)
	}
}

func TestAnyoneReadsAnyPersonsIDTheNameOfOneOfThePeopleOrClaude(t *testing.T) {
	people := NewPeople([]Named[Person]{{ID: "p4tq8n", Name: "Lee"}}, nil)
	for word, want := range map[string]Person{"lee": "p4tq8n", "p8nbdy": "p8nbdy", "claude": Claude} {
		if got, err := people.Anyone("--for", word); err != nil || got != want {
			t.Errorf("Anyone(%q) = %q, %v; want %q", word, got, err, want)
		}
	}
	if _, err := people.Anyone("--for", "Sam"); !errors.As(err, new(*UnknownNameError)) {
		t.Errorf("Anyone(Sam) = %v, want an *UnknownNameError", err)
	}
}

func TestWithListsSomeoneNewLastAndLeavesOneListedAsTheyAre(t *testing.T) {
	people := NewPeople([]Named[Person]{{ID: "p4tq8n", Name: "Lee"}}, nil)

	got := people.With(Named[Person]{ID: "p8nbdy", Name: "Sam"}).With(Named[Person]{ID: "p4tq8n", Name: "Leo"})

	if want := []Named[Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p8nbdy", Name: "Sam"}}; !slices.Equal(got.Persons(), want) || len(people.Persons()) != 1 {
		t.Errorf("With() = %v, and the people it was made from %v; want %v, the first left as it was", got.Persons(), people.Persons(), want)
	}
}

func TestAnyPersonIDReadsAPersonsIDListedOrNotAndNothingElse(t *testing.T) {
	tests := []struct {
		word   string
		want   Person
		wantOK bool
	}{
		{"p4tq8n", "p4tq8n", true},
		{"p9zzzz", "p9zzzz", true},
		{"Lee", "", false},
		{"c7hw2d", "", false},
		{"Claude", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.word, func(t *testing.T) {
			got, ok := AnyPersonID(tt.word)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("AnyPersonID(%q) = %q, %v; want %q, %v", tt.word, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

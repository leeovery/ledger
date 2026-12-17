package record

import (
	"errors"
	"testing"
)

// githubChecks is the service of the world's record, by id.
const githubChecks Service = "s4abcd"

// serving are the world's people, GitHub checks among the services.
func serving() People {
	return people().WithServices([]Named[Service]{{ID: githubChecks, Name: "GitHub checks"}})
}

func TestServiceIDsHaveTheirShape(t *testing.T) {
	id := RandomService()
	if _, err := ParseServiceID(string(id)); err != nil || len(id) != 6 || id[0] != 's' {
		t.Errorf("RandomService() = %q, read back with %v; want s, a digit from 2 to 9, then four id characters", id, err)
	}
	for _, s := range []string{"p4tq8n", "c7hw2d", "s1abcd", "S4abcd", "GitHub checks"} {
		if _, err := ParseServiceID(s); !errors.Is(err, errNotIDShaped) {
			t.Errorf("ParseServiceID(%q) error = %v, want errNotIDShaped", s, err)
		}
	}
}

func TestParseHolderIDReadsAPersonsIDOrAServicesAlone(t *testing.T) {
	for _, s := range []string{"p4tq8n", "s4abcd"} {
		if got, err := ParseHolderID(s); err != nil || got != Holder(s) {
			t.Errorf("ParseHolderID(%q) = %q, %v; want it read", s, got, err)
		}
	}
	for _, s := range []string{"c7hw2d", "Claude", "lee", "s4abcd.request"} {
		if _, err := ParseHolderID(s); !errors.Is(err, errNotIDShaped) {
			t.Errorf("ParseHolderID(%q) error = %v, want errNotIDShaped", s, err)
		}
	}
}

func TestCheckNameRefusesANameShapedAsAServicesID(t *testing.T) {
	want := "s5bcde is shaped as a service's id, and an id is never a name"
	if err := CheckName("s5bcde"); err == nil || err.Error() != want {
		t.Errorf("CheckName(s5bcde) = %v, want %q", err, want)
	}
}

// A name is unique across the people, the contacts and the services: each
// kind's check refuses the others' names (D7nsx4).
func TestEachKindsNameCheckRefusesAServicesNameAndAServiceTheOthers(t *testing.T) {
	tests := []struct {
		name  string
		check func(People, string) error
		word  string
		want  string
	}{
		{"a service's name for a person", People.CheckPersonName, "github checks", "GitHub checks is a service's name, as s4abcd, and a person, a contact and a service never share a name"},
		{"a service's name for a contact", People.CheckContactName, "GitHub Checks", "GitHub checks is a service's name, as s4abcd, and a person, a contact and a service never share a name"},
		{"a person's name for a service", People.CheckServiceName, "dalia", "Dalia is the name of one of the people, as p7dxw2, and a person, a contact and a service never share a name"},
		{"a contact's name for a service", People.CheckServiceName, "Counsel", "counsel is a contact's name, as c7hw2d, and a person, a contact and a service never share a name"},
		{"another service's name for a service", People.CheckServiceName, "github CHECKS", "GitHub checks is a service's name, as s4abcd, and no two services share one"},
		{"a removed service's name for a service", People.CheckServiceName, "nightly audit", "Nightly audit is a service's name, as s5bcde, and no two services share one"},
		{"no one's for a service", People.CheckServiceName, "Nightly build", ""},
	}
	people := serving().WithServices([]Named[Service]{{ID: githubChecks, Name: "GitHub checks"}, {ID: "s5bcde", Name: "Nightly audit", Left: "2026-12-17"}})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := errText(tt.check(people, tt.word)); got != tt.want {
				t.Errorf("checking %q = %q, want %q", tt.word, got, tt.want)
			}
		})
	}
}

func TestAServiceIsPrintedMarkedAndNamedByItsLabelAndHandle(t *testing.T) {
	people := serving()
	if got := people.Name(string(githubChecks)); got != "GitHub checks (service)" {
		t.Errorf("Name(%s) = %q, want GitHub checks (service)", githubChecks, got)
	}
	if got := people.NameIn(string(githubChecks)); got != "GitHub checks, service" {
		t.Errorf("NameIn(%s) = %q, want GitHub checks, service", githubChecks, got)
	}
	if got := people.Label(string(githubChecks)); got != "GitHub checks" {
		t.Errorf("Label(%s) = %q, want GitHub checks", githubChecks, got)
	}
	if got := people.Handle(string(githubChecks)); got != "GitHub checks" {
		t.Errorf("Handle(%s) = %q, want GitHub checks", githubChecks, got)
	}
}

func TestARemovedServiceIsPrintedMarkedRemoved(t *testing.T) {
	people := serving().WithServices([]Named[Service]{{ID: githubChecks, Name: "GitHub checks", Left: "2026-12-17"}})
	if got := people.Name(string(githubChecks)); got != "GitHub checks (service, removed)" {
		t.Errorf("Name(%s), removed = %q, want GitHub checks (service, removed)", githubChecks, got)
	}
	if got := people.NameIn(string(githubChecks)); got != "GitHub checks, service, removed" {
		t.Errorf("NameIn(%s), removed = %q, want GitHub checks, service, removed", githubChecks, got)
	}
}

func TestServiceOfFindsAServiceByItsIDOrItsName(t *testing.T) {
	for _, word := range []string{"s4abcd", "GitHub checks", "github CHECKS"} {
		if got, ok := serving().ServiceOf(word); !ok || got.ID != githubChecks {
			t.Errorf("ServiceOf(%q) = %+v, %v; want GitHub checks", word, got, ok)
		}
	}
	for _, word := range []string{"Lee", "counsel", "s5bcde"} {
		if got, ok := serving().ServiceOf(word); ok {
			t.Errorf("ServiceOf(%q) = %+v; want none", word, got)
		}
	}
}

func TestHoldsIsOneOfThePeopleOrAService(t *testing.T) {
	people := serving().With(Named[Person]{ID: "p3t6h5", Name: "Dana", Left: "2026-12-17"})
	for h, want := range map[Holder]bool{"p4tq8n": true, "p3t6h5": true, "s4abcd": true, "s5bcde": false, "p8nbdy": false, "c7hw2d": false} {
		if got := people.Holds(h); got != want {
			t.Errorf("Holds(%s) = %v, want %v", h, got, want)
		}
	}
	if !people.HasService(githubChecks) {
		t.Errorf("With(Dana) lost the services: %+v", people.Services())
	}
}

// Gone is the one test of a holder no longer holding access: one of the
// people who has left, or a service removed (D3nyz2, D3kx4v).
func TestGoneIsOneOfThePeopleWhoHasLeftOrAServiceRemoved(t *testing.T) {
	people := serving().With(Named[Person]{ID: "p3t6h5", Name: "Dana", Left: "2026-12-17"}).
		WithServices([]Named[Service]{{ID: githubChecks, Name: "GitHub checks"}, {ID: "s5bcde", Name: "Nightly audit", Left: "2026-12-17"}})
	for h, want := range map[Holder]bool{"p4tq8n": false, "p3t6h5": true, "s4abcd": false, "s5bcde": true, "s6cdef": false, "p8nbdy": false} {
		if got := people.Gone(h); got != want {
			t.Errorf("Gone(%s) = %v, want %v", h, got, want)
		}
	}
}

// A service is named by no entry: add refuses one in each field that names
// someone, by its name or its id, and the machine's person is never one,
// as with is add's own to give (D7nsx4).
func TestAddRefusesAServiceInEachFieldNamingSomeone(t *testing.T) {
	const asPerson = "a service, which holds access and is named by no entry: give one of the people, or Claude"
	const asContact = "a service, which holds access and is named by no entry: give a contact, someone outside Ledger whose answer or word the record carries"
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"by, by its name", dec("by", "GitHub checks"), "new entry: by names GitHub checks, " + asPerson},
		{"by, by its id", dec("by", "s4abcd"), "new entry: by names s4abcd, " + asPerson},
		{"for", question("for", "GitHub checks"), "new entry: for names GitHub checks, " + asPerson},
		{"agreed", dec("by", "Claude", "agreed", ids("GitHub checks")), "new entry: agreed names GitHub checks, " + asPerson},
		{"ask", question("ask", "GitHub checks"), "new entry: ask names GitHub checks, " + asContact},
		{"from", dec("from", "s4abcd"), "new entry: from names s4abcd, " + asContact},
		{"with", dec("by", "Claude", "with", "s4abcd"), "new entry: with is given, but add gives it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules = NewRules(serving())

			_, err := w.add(tt.entry)

			if err == nil || err.Error() != tt.want {
				t.Errorf("add() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestAHoldersPersonIsItsIDWhereItIsAPersonsAlone(t *testing.T) {
	if got, ok := Holder("p4tq8n").Person(); !ok || got != lee {
		t.Errorf("Holder(p4tq8n).Person() = %q, %v; want %s, true", got, ok, lee)
	}
	if got, ok := Holder("s4abcd").Person(); ok {
		t.Errorf("Holder(s4abcd).Person() = %q, true; want none, as a service is no person", got)
	}
}

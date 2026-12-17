package encryption

import (
	"fmt"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// whom is the one of people that word names, by their name or their id, as
// access is given only to one of the people still on the project (D34w9t,
// D3nyz2). It refuses as findPerson does, a word naming none of them, who
// joins first, one who has left, and a service removed, brought back to be
// given access.
func whom(people record.People, word string) (record.Named[record.Person], error) {
	person, err := findPerson(people, word, &refusedError{
		why: fmt.Sprintf("%s isn't one of the people, and access is given only to one of them", word),
		fix: word + " joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME",
	}, record.BringBackFix)
	if err != nil {
		return record.Named[record.Person]{}, err
	}
	if err := people.Staying(person.ID); err != nil {
		return record.Named[record.Person]{}, err
	}
	return person, nil
}

// holder is the one of people that word names, by their name or their id,
// those who have left among them, to take their access away. It refuses as
// findPerson does, and a word naming none of them, as no one else has an
// access file: a person's line never leaves the people (D3nyz2), so a
// person's id they don't list is a line taken out by hand, to put back.
func holder(people record.People, word string) (record.Named[record.Person], error) {
	fix := "name one of the people, by their name or their id, as " + record.PeopleFile + " lists them"
	if id, err := record.ParsePersonID(word); err == nil {
		fix = record.UnlistedFix(id)
	}
	noFix := func(string) string { return "" }
	return findPerson(people, word, &refusedError{why: fmt.Sprintf("%s isn't one of the people, so has no access to take away", word), fix: fix}, noFix)
}

// findPerson is the one of people that word names, by their name or their
// id. It refuses Claude and a contact, who hold no access; a service, whose
// access comes and goes with it (D7nsx4), one removed with back's fix for
// it, by its name, "" where bringing it back isn't what the command is
// for; a name two of the people share; and with unknown a word naming none
// of them.
func findPerson(people record.People, word string, unknown error, back func(service string) string) (record.Named[record.Person], error) {
	if record.IsClaude(word) {
		return record.Named[record.Person]{}, &refusedError{why: "no access is given to Claude, who works in a person's session, with their key"}
	}
	switch found := people.Lookup(word); {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		_, err := people.Person("NAME", word)
		return record.Named[record.Person]{}, err
	}
	if _, err := people.Contact("NAME", word); err == nil {
		return record.Named[record.Person]{}, &refusedError{why: fmt.Sprintf("%s is a contact, outside Ledger, who holds no access: give it to one of the people", word)}
	}
	if service, ok := people.ServiceOf(word); ok {
		return record.Named[record.Person]{}, notAPerson(service, back)
	}
	return record.Named[record.Person]{}, unknown
}

// notAPerson refuses service, named where one of the people is wanted, as
// its access comes and goes with it (D7nsx4): a service listed, with how a
// service is added and removed, and one removed, with back's fix for it.
func notAPerson(service record.Named[record.Service], back func(service string) string) error {
	if service.HasLeft() {
		return &refusedError{why: fmt.Sprintf("%s is a service, removed on %s, whose access comes and goes with it", service.Name, service.Left), fix: back(service.Name)}
	}
	return &refusedError{
		why: fmt.Sprintf("%s is a service, whose access comes and goes with it", service.Name),
		fix: "ledger service add NAME KEY lists a service and gives it access, and ledger service remove " + shellword.Quote(service.Name) + " takes it out, access and all",
	}
}

// handle is the word a printed command takes to name person, one of p's
// people, as record.People.Handle gives it, as one shell word.
func handle(p project.Project, person record.Named[record.Person]) string {
	return shellword.Quote(p.Rules().People.Handle(string(person.ID)))
}

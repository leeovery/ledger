package encryption

import (
	"fmt"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// whom is the one of people that word names, by their name or their id, as
// access is given only to one of the people (D34w9t). It refuses as find
// does, and a word naming none of them, who joins first.
func whom(people record.People, word string) (record.Named[record.Person], error) {
	return findPerson(people, word, &refusedError{
		why: fmt.Sprintf("%s isn't one of the people, and access is given only to one of them", word),
		fix: word + " joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME",
	})
}

// whomOrTakenOut is whom word names, or, where word is the id of a person
// who isn't one of the people, as someone taken out of them is, that id, as
// their name: their access file stays until their access is taken away. It
// refuses as findPerson does, and any other word, as naming no one with
// access, naming the ids of takenOut, those taken out whose access files
// are here, as a name they went by names no one once their line is gone.
func whomOrTakenOut(people record.People, word string, takenOut []access.Entry) (record.Named[record.Person], error) {
	if id, ok := record.AnyPersonID(word); ok && !people.Has(id) {
		return record.Named[record.Person]{ID: id, Name: string(id)}, nil
	}
	return findPerson(people, word, &refusedError{
		why: fmt.Sprintf("%s isn't one of the people, so has no access to take away", word),
		fix: nameWithAccess(takenOut),
	})
}

// nameWithAccess is the fix of a word naming no one with access: to name one
// of the people, or someone taken out by their id, naming the ids of
// takenOut, the access files of those taken out.
func nameWithAccess(takenOut []access.Entry) string {
	const fix = "name one of the people, or someone taken out of them by the id their access file"
	if len(takenOut) == 0 {
		return fix + " in " + access.Dir + " is named by"
	}
	ids := make([]string, len(takenOut))
	for i, e := range takenOut {
		ids[i] = string(e.Person)
	}
	whose := "that"
	if len(ids) > 1 {
		whose = "those"
	}
	return fmt.Sprintf("%s is named by: %s holds %s of %s", fix, access.Dir, whose, record.AndList(ids))
}

// findPerson is the one of people that word names, by their name or their id. It
// refuses Claude and a contact, who hold no access, and a name two of the
// people share, and with unknown a word naming none of them.
func findPerson(people record.People, word string, unknown error) (record.Named[record.Person], error) {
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
	return record.Named[record.Person]{}, unknown
}

// handle is the word a printed command takes to name person, one of p's
// people, as record.People.Handle gives it, as one shell word.
func handle(p project.Project, person record.Named[record.Person]) string {
	return shellword.Quote(p.Rules().People.Handle(string(person.ID)))
}

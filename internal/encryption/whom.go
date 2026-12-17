package encryption

import (
	"fmt"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// whom is the one of people that word names, by their name or their id, as
// access is given only to one of the people (D34w9t). It refuses Claude and
// a contact, who hold no access, a name two of the people share, and a
// word naming none of them, who joins first.
func whom(people record.People, word string) (record.Named[record.Person], error) {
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
	return record.Named[record.Person]{}, &refusedError{
		why: fmt.Sprintf("%s isn't one of the people, and access is given only to one of them", word),
		fix: fmt.Sprintf("%s joins first, on their own machine, with ledger join --name %[2]s, which asks for access; then grant it with ledger access add %[2]s",
			word, shellword.Quote(word)),
	}
}

// handle is the word a printed command takes to name person, one of p's
// people, as record.People.Handle gives it.
func handle(p project.Project, person record.Named[record.Person]) string {
	return p.Rules().People.Handle(string(person.ID))
}

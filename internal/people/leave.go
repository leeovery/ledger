package people

import (
	"context"
	"fmt"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/shellword"
)

// revoker takes away all access one of the people has to an encrypted
// record, or asks for, and makes a new project key.
type revoker interface {
	Revoke(ctx context.Context, p project.Project, held []age.Identity, person record.Named[record.Person]) (encryption.Changed, error)
}

// Leaver marks one of a project's people as having left it (D3nyz2).
type Leaver struct {
	Git    git.Runner
	Now    func() time.Time
	Access revoker
}

// Leave is who leaves, by their name or their id, and the machine's keys,
// which open an encrypted record's ring.
type Leave struct {
	Name string
	Held []age.Identity
}

// Gone is what leaving did.
type Gone struct {
	// Person is who left, marked with the day.
	Person record.Named[record.Person]
	// Access is the access taken away, and the project key made, where any
	// was.
	Access encryption.Changed
}

// Leave marks the one of p's people in.Name names as having left today: their
// line in the people file keeps its id and name, and gains the day, so every
// entry naming them still prints their name (D3nyz2). It first takes away
// their access file and their request, on every record, as encryption
// turned off keeps them, and, where p's record is encrypted, makes a new
// project key, as encryption.Access.Revoke does: they read nothing recorded
// after, and leaving can't come before the access goes.
// It stages what it writes, and commits nothing (D123). It refuses, before
// writing anything, a record of another format than the one this Ledger
// writes; a machine whose person isn't one of the people still on the
// project; Claude, a contact, a service, which ledger service remove takes
// out instead, and a name or id no one of the people has; one who has left
// already; and the person at the keyboard, whom someone else marks; and as
// taking access away refuses.
func (l Leaver) Leave(ctx context.Context, p project.Project, in Leave) (Gone, error) {
	if err := p.Writable(); err != nil {
		return Gone{}, err
	}
	machine, err := project.MachinePerson(ctx, p.Git(l.Git))
	if err != nil {
		return Gone{}, err
	}
	people := p.Rules().People
	if err := people.Joined(machine); err != nil {
		return Gone{}, err
	}
	person, err := whoLeaves(people, strings.TrimSpace(in.Name), machine)
	if err != nil {
		return Gone{}, err
	}
	var gone Gone
	if gone.Access, err = l.Access.Revoke(ctx, p, in.Held, person); err != nil {
		return Gone{}, err
	}
	person.Left = record.DateOf(l.Now())
	err = editPeople(ctx, p, l.Git, func(text []byte) ([]byte, error) { return settings.MarkLeft(text, person.ID, person.Left) })
	if err != nil && gone.Access.Any() {
		return Gone{}, fmt.Errorf("took %s's access away, and staged it, but can't mark them as having left in %s: %w", person.Name, settings.PeopleFile, err)
	}
	if err != nil {
		return Gone{}, fmt.Errorf("mark %s as having left in %s: %w", person.Name, settings.PeopleFile, err)
	}
	gone.Person = person
	return gone, nil
}

// whoLeaves is the one of people name names, by their name or their id, to
// mark as having left. It refuses Claude, a contact, a name or id no one of
// them has, a name two of them share, one who has left already, and
// keyboard, the person at the keyboard: someone else marks them.
func whoLeaves(people record.People, name string, keyboard record.Person) (record.Named[record.Person], error) {
	if record.IsClaude(name) {
		return record.Named[record.Person]{}, &refusedError{why: "Claude is never one of the people, so never leaves"}
	}
	found := people.Lookup(name)
	switch {
	case len(found) == 0:
		return record.Named[record.Person]{}, unknownLeaver(people, name)
	case len(found) > 1:
		_, err := people.Person("NAME", name)
		return record.Named[record.Person]{}, err
	case found[0].HasLeft():
		return record.Named[record.Person]{}, &refusedError{why: fmt.Sprintf("%s left the project already, on %s", found[0].Name, found[0].Left)}
	case found[0].ID == keyboard:
		return record.Named[record.Person]{}, &refusedError{
			why: fmt.Sprintf("%s is the person at the keyboard, and someone else marks them as having left", found[0].Name),
			fix: "another of the people runs ledger leave " + shellword.Quote(people.Handle(string(keyboard))) + ", on their own machine",
		}
	}
	return found[0], nil
}

// unknownLeaver refuses name, which names none of people: a contact, who
// never leaves, as only people do, a service, which is removed instead
// (D7nsx4), or was already (D3kx4v), or no one.
func unknownLeaver(people record.People, name string) error {
	if _, err := people.Contact("NAME", name); err == nil {
		return &refusedError{why: fmt.Sprintf("%s is a contact, outside Ledger, and only the people leave: a contact's line stays as it is", name)}
	}
	switch service, ok := people.ServiceOf(name); {
	case ok && service.HasLeft():
		return &refusedError{why: fmt.Sprintf("%s is a service, removed on %s, and only the people leave", service.Name, service.Left)}
	case ok:
		return &refusedError{
			why: fmt.Sprintf("%s is a service, and only the people leave", service.Name),
			fix: "take it out with ledger service remove " + shellword.Quote(service.Name) + ", which takes its access too",
		}
	}
	return &refusedError{
		why: fmt.Sprintf("%s isn't one of the people", name),
		fix: "name one of the people, by their name or their id, as " + settings.PeopleFile + " lists them",
	}
}

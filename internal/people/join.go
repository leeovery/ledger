package people

import (
	"context"
	"fmt"
	"strings"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// requester asks for access to an encrypted record: Asking finds whether a
// request is needed, writing nothing, and Request writes one.
type requester interface {
	Asking(p project.Project, held []age.Identity, person record.Named[record.Person]) (encryption.Requested, error)
	Request(ctx context.Context, p project.Project, person record.Person, recipient string) error
}

// Joiner joins the machine's person to a project (D873ft, D2pdsm, D3hvyr).
type Joiner struct {
	Git git.Runner
	// NewPerson draws a new person's id, for a machine whose git config
	// names none: record.RandomPerson, or a source a test fixes.
	NewPerson func() record.Person
	// Keys is the keys folder, where a key is made for a person with none,
	// to ask for access to an encrypted record.
	Keys   keys.Folder
	Access requester
}

// Join is who joins: the name they go by, the machine's keys, and the key
// among them to ask for access with, where it holds several.
type Join struct {
	Name string
	Held keys.Held
	Key  string // a key's name; "" for the only one
}

// Joined is what joining did.
type Joined struct {
	Person record.Named[record.Person]
	// Known is a machine whose person was one of the people already.
	Known bool
	// Listed is the person added to the people file; false where the
	// machine took the id of one listed already.
	Listed bool
	// Seated is ledger.person set in the global git config, as it held none.
	Seated bool
	// Access is what asking for access to an encrypted record found, or
	// did; unknown for a record kept plain.
	Access encryption.Requested
	// Made is the key made to ask with, where the machine held none.
	Made *keys.Key
}

// Join joins the machine's person to p, named in.Name, as their machine's
// git config and p's people find them:
//   - with no machine's person, the machine takes the id of the person
//     in.Name names, or a new one, added to the people;
//   - with a machine's person p doesn't know, it refuses where in.Name names
//     one of the people, by another id, else adds a person of the machine's
//     id;
//   - with a machine's person p knows, it changes nothing of the people.
//
// It sets ledger.person in the global git config where it holds none, and
// never changes one set. Where p's record is encrypted and no key here
// opens it, it asks for access, in every case, with the key in.Key names,
// or the only one here, or one it makes: unless the person's access file
// asks already, and refusing where it locks the ring, for a key on another
// machine (D101). It judges all of this before it writes anything, so a
// refusal leaves nothing changed. It stages what it writes, and commits
// nothing (D123). It refuses a record of another format than the one this
// Ledger writes.
func (j Joiner) Join(ctx context.Context, p project.Project, in Join) (Joined, error) {
	if err := p.Writable(); err != nil {
		return Joined{}, err
	}
	if err := ensureName(in.Name); err != nil {
		return Joined{}, err
	}
	machine, _, err := p.Git(j.Git).Setting(ctx, project.PersonSetting)
	if err != nil {
		return Joined{}, err
	}
	who, err := j.whoJoins(p, strings.TrimSpace(in.Name), record.Person(machine))
	if err != nil {
		return Joined{}, err
	}
	asking, err := j.asking(p, in, &who)
	if err != nil {
		return Joined{}, err
	}
	return who, j.write(ctx, p, &who, asking)
}

// asking is how the person who asks for access to p's encrypted record, as
// Asking finds it, noting what it found in who: with the key in.Key names,
// or the only key here, or one to make, where nil. It asks nothing of a
// record kept plain.
func (j Joiner) asking(p project.Project, in Join, who *Joined) (*keys.Key, error) {
	if !p.Settings.Encrypt {
		return nil, nil
	}
	var err error
	if who.Access, err = j.Access.Asking(p, in.Held.Identities(), who.Person); err != nil || who.Access != encryption.RequestedNeeded {
		return nil, err
	}
	return keyToAskWith(in)
}

// write makes what who joining asks, in order: the person added to the
// people file, the machine's person seated where it has none yet, a key
// made where asking has none, and the request for access.
func (j Joiner) write(ctx context.Context, p project.Project, who *Joined, asking *keys.Key) error {
	if who.Listed {
		err := editPeople(ctx, p, j.Git, func(text []byte) ([]byte, error) { return settings.AddPerson(text, who.Person) })
		if err != nil {
			return err
		}
	}
	if !who.Known {
		var err error
		if who.Seated, err = project.Seat(ctx, p.Git(j.Git), who.Person.ID); err != nil {
			return err
		}
	}
	if who.Access != encryption.RequestedNeeded {
		return nil
	}
	if asking == nil {
		made, err := j.Keys.New(keyName(who.Person))
		if err != nil {
			return err
		}
		who.Made, asking = &made, &made
	}
	if err := j.Access.Request(ctx, p, who.Person.ID, asking.Recipient()); err != nil {
		return err
	}
	who.Access = encryption.RequestedMade
	return nil
}

// whoJoins is who the machine's person is in p: their id, machine, where
// git's config sets one, "" where it doesn't, and whether they are listed
// already, or are to be.
func (j Joiner) whoJoins(p project.Project, name string, machine record.Person) (Joined, error) {
	people := p.Rules().People
	if machine != "" && people.Has(machine) {
		return Joined{Person: record.Named[record.Person]{ID: machine, Name: people.Name(string(machine))}, Known: true}, nil
	}
	found := people.Lookup(name)
	switch {
	case machine != "" && len(found) > 0:
		return Joined{}, &refusedError{
			why: fmt.Sprintf("%s is one of the people already, as %s, and this machine's person is %s, whom the project doesn't know", found[0].Name, ids(found), machine),
			fix: theirs(found),
		}
	case len(found) > 1:
		return Joined{}, &refusedError{
			why: fmt.Sprintf("%s names %s, who share the name", name, ids(found)),
			fix: "join with the id of the one you are: ledger join --name ID",
		}
	case len(found) == 1:
		return Joined{Person: found[0]}, nil
	}
	if err := ensureNoContact(people, name); err != nil {
		return Joined{}, err
	}
	if machine == "" {
		return Joined{Person: record.Named[record.Person]{ID: j.NewPerson(), Name: name}, Listed: true}, nil
	}
	if _, err := record.ParsePersonID(string(machine)); err != nil {
		return Joined{}, &refusedError{
			why: fmt.Sprintf("git's config holds %s = %s, which isn't a person's id", project.PersonSetting, machine),
			fix: fmt.Sprintf("take it out with git config --unset %s, where it is set, then join again", project.PersonSetting),
		}
	}
	return Joined{Person: record.Named[record.Person]{ID: machine, Name: name}, Listed: true}, nil
}

// theirs is the fix for a machine whose person isn't the person joining,
// one of found: to take their id in this repository, or, where several
// share the name, the id of the one they are.
func theirs(found []record.Named[record.Person]) string {
	if len(found) == 1 {
		return fmt.Sprintf("where you're %s, run git config %s %s in this repository, so this project knows you by that id; else join under a name of your own",
			found[0].Name, project.PersonSetting, found[0].ID)
	}
	return fmt.Sprintf("where you're one of them, run git config %s ID in this repository, ID being yours of %s, so this project knows you by it; else join under a name of your own",
		project.PersonSetting, ids(found))
}

// keyToAskWith is the key here to ask for access with: the one in.Key
// names, or the only one; nil where there are none, so one is to be made.
// It refuses a name no key here has, and several keys with none named.
func keyToAskWith(in Join) (*keys.Key, error) {
	switch {
	case in.Key != "":
		for _, k := range in.Held.Keys {
			if k.Name() == in.Key {
				return &k, nil
			}
		}
		return nil, &refusedError{why: fmt.Sprintf("the keys folder holds no key named %s", in.Key), fix: "ledger key list names the keys here"}
	case len(in.Held.Keys) == 1:
		return &in.Held.Keys[0], nil
	case len(in.Held.Keys) > 1:
		return nil, &refusedError{
			why: "this machine holds several keys, so join can't tell which to ask for access with",
			fix: "name one: ledger join --name NAME --key KEY, as ledger key list names them",
		}
	}
	return nil, nil
}

// keyName is the name of the key made for person: their name, where a key
// can take it, else their id.
func keyName(person record.Named[record.Person]) string {
	if keys.CheckName(person.Name) == nil {
		return person.Name
	}
	return string(person.ID)
}

// ids words the ids of people.
func ids(people []record.Named[record.Person]) string {
	out := make([]string, len(people))
	for i, p := range people {
		out[i] = string(p.ID)
	}
	return record.AndList(out)
}

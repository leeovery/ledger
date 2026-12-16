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

// requester asks for access to an encrypted record.
type requester interface {
	Request(ctx context.Context, p project.Project, held []age.Identity, person record.Person, recipient func() (string, error)) (encryption.Requested, error)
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
	// Known is a machine whose person was one of the people already: it
	// changed nothing.
	Known bool
	// Listed is the person added to .ledger.toml; false where the machine
	// took the id of one listed already.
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
//   - with a machine's person p knows, it changes nothing.
//
// It sets ledger.person in the global git config where it holds none, and
// never changes one set. Where p's record is encrypted and no key here
// opens it, it asks for access, with the key in.Key names, or the only one
// here, or one it makes. It stages what it writes, and commits nothing
// (D123).
func (j Joiner) Join(ctx context.Context, p project.Project, in Join) (Joined, error) {
	if err := ensureName(in.Name); err != nil {
		return Joined{}, err
	}
	repo := p.Git(j.Git)
	machine, _, err := repo.Setting(ctx, project.PersonSetting)
	if err != nil {
		return Joined{}, err
	}
	who, err := j.whoJoins(p, strings.TrimSpace(in.Name), record.Person(machine))
	if err != nil {
		return Joined{}, err
	}
	if who.Known {
		return who, nil
	}
	if who.Listed {
		err := editSettings(ctx, p, j.Git, func(text []byte) ([]byte, error) { return settings.AddPerson(text, who.Person) })
		if err != nil {
			return Joined{}, err
		}
	}
	if who.Seated, err = project.Seat(ctx, repo, who.Person.ID); err != nil {
		return Joined{}, err
	}
	if p.Settings.Encrypt {
		who.Access, err = j.Access.Request(ctx, p, in.Held.Identities(), who.Person.ID, func() (string, error) {
			return j.recipient(in, &who)
		})
	}
	return who, err
}

// whoJoins is who the machine's person is in p: their id, machine, where
// git's config sets one, "" where it doesn't, and whether they are listed
// already, or are to be.
func (j Joiner) whoJoins(p project.Project, name string, machine record.Person) (Joined, error) {
	people := p.Rules().People
	set := machine != ""
	if set && people.Has(machine) {
		return Joined{Person: record.Named[record.Person]{ID: machine, Name: people.Name(string(machine))}, Known: true}, nil
	}
	found := people.Lookup(name)
	switch {
	case set && len(found) > 0:
		return Joined{}, &refusedError{
			why: fmt.Sprintf("%s is one of the people already, as %s, and this machine's person is %s, whom the project doesn't know", name, ids(found), machine),
			fix: fmt.Sprintf("where you're %s, run git config %s %s in this repository, so this project knows you by that id; else join under a name of your own", name, project.PersonSetting, found[0].ID),
		}
	case set:
		if _, err := record.ParsePersonID(string(machine)); err != nil {
			return Joined{}, &refusedError{
				why: fmt.Sprintf("git's config holds %s = %s, which isn't a person's id", project.PersonSetting, machine),
				fix: fmt.Sprintf("take it out with git config --unset %s, where it is set, then join again", project.PersonSetting),
			}
		}
		return Joined{Person: record.Named[record.Person]{ID: machine, Name: name}, Listed: true}, nil
	case len(found) == 1:
		return Joined{Person: found[0]}, nil
	case len(found) > 1:
		return Joined{}, &refusedError{
			why: fmt.Sprintf("%s names %s, who share the name", name, ids(found)),
			fix: "join with the id of the one you are: ledger join --name ID",
		}
	}
	return Joined{Person: record.Named[record.Person]{ID: j.NewPerson(), Name: name}, Listed: true}, nil
}

// recipient is the public key to ask for access with: of the key in.Key
// names, or the only key here, or one it makes, named for the person,
// noting it in who.
func (j Joiner) recipient(in Join, who *Joined) (string, error) {
	switch {
	case in.Key != "":
		for _, k := range in.Held.Keys {
			if k.Name() == in.Key {
				return k.Recipient(), nil
			}
		}
		return "", &refusedError{why: fmt.Sprintf("the keys folder holds no key named %s", in.Key), fix: "ledger key list names the keys here"}
	case len(in.Held.Keys) == 1:
		return in.Held.Keys[0].Recipient(), nil
	case len(in.Held.Keys) > 1:
		return "", &refusedError{
			why: "this machine holds several keys, so join can't tell which to ask for access with",
			fix: "name one: ledger join --name NAME --key KEY, as ledger key list names them",
		}
	}
	made, err := j.Keys.New(keyName(who.Person))
	if err != nil {
		return "", err
	}
	who.Made = &made
	return made.Recipient(), nil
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

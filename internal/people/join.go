package people

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/access"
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
	Asking(p project.Project, held keys.Held, person record.Named[record.Person]) (encryption.Requested, error)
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
// It refuses joining as one of the people who has left, whether in.Name or
// the machine's person names them (D3nyz2).
//
// It sets ledger.person in the global git config where it holds none, even
// where the repository's git config names the person, and never changes one
// set. Where p's record is encrypted and no key here opens it, it asks for
// access, in every case: where the person has neither an access file nor a
// request, it writes their request with the key in.Key names, or the only
// one here, or one it makes; where theirs is for a key here, it writes
// nothing; and where it is for a key on another machine, it refuses, once it
// has set ledger.person, so that once the key is here they carry on (D101,
// D34w9t). It judges all else before it writes anything, so any other
// refusal leaves nothing changed. It stages what it writes, and commits
// nothing (D123). It refuses a record of another format than the one this
// Ledger writes, a ledger.person that isn't a person's id, as
// project.MachinePerson does, and in.Key where no request is made, or where
// it names no key here.
func (j Joiner) Join(ctx context.Context, p project.Project, in Join) (Joined, error) {
	if err := p.Writable(); err != nil {
		return Joined{}, err
	}
	machine, err := project.MachinePerson(ctx, p.Git(j.Git))
	if err != nil {
		return Joined{}, err
	}
	who, err := whoJoins(p.Rules().People, strings.TrimSpace(in.Name), machine, j.NewPerson)
	if err != nil {
		return Joined{}, err
	}
	if p.Settings.Encrypt {
		who.Access, err = j.Access.Asking(p, in.Held, who.Person)
		if elsewhere, ok := errors.AsType[*encryption.KeyElsewhereError](err); ok {
			return Joined{}, j.away(ctx, p, &who, elsewhere)
		}
		if err != nil {
			return Joined{}, err
		}
	}
	asking, err := askingWith(in, who)
	if err != nil {
		return Joined{}, err
	}
	if err := j.write(ctx, p, &who, asking); err != nil {
		return Joined{}, err
	}
	return who, nil
}

// away refuses who joining, whose key is on another machine, as elsewhere
// says, once it has set the machine's person to theirs where the global git
// config names none, so that once the key is here, they carry on (D101).
func (j Joiner) away(ctx context.Context, p project.Project, who *Joined, elsewhere *encryption.KeyElsewhereError) error {
	if err := j.seat(ctx, p, who); err != nil {
		return err
	}
	return &awayError{KeyElsewhereError: elsewhere, person: who.Person}
}

// awayError is joining refused, as the person's key is on another machine,
// with the machine's person theirs, so once the key is here, they carry on.
type awayError struct {
	*encryption.KeyElsewhereError
	person record.Named[record.Person]
}

func (e *awayError) Unwrap() error { return e.KeyElsewhereError }

// Fix is to bring the key here, and then carry on.
func (e *awayError) Fix() string {
	return fmt.Sprintf("%s; this machine knows you as %s, by %s = %s in git's config, so once the key is here, carry on: the record opens",
		e.KeyElsewhereError.Fix(), e.person.Name, project.PersonSetting, e.person.ID)
}

// askingWith is the key to ask for access with, as asking for it found for
// who: where a request is needed, the key in.Key names, or the only key
// held, or none, for one to be made. It refuses in.Key where no request is
// needed, or where it names no key held, and several keys held, none named.
func askingWith(in Join, who Joined) (*keys.Key, error) {
	switch needed := who.Access == encryption.RequestedNeeded; {
	case !needed && in.Key != "":
		return nil, &refusedError{
			why: "--key names the key to ask for access with, and join asks for none: " + noRequest(who),
			fix: "join again without --key",
		}
	case !needed:
		return nil, nil
	case in.Key != "":
		return namedKey(in)
	}
	return onlyKey(in.Held)
}

// noRequest words why joining as who asks for no access.
func noRequest(who Joined) string {
	switch who.Access {
	case encryption.RequestedAlready:
		return access.RequestPath(who.Person.ID) + " asks for it already"
	case encryption.RequestedHeld:
		return "a key here opens the record"
	case encryption.RequestedUnknown, encryption.RequestedNeeded, encryption.RequestedMade:
	}
	return "the record isn't encrypted"
}

// write makes what who joining asks, in order: the person added to the
// people file, the machine's person seated where the global git config
// names none, a key made where asking has none, and the request for access,
// where one is needed. Its error says what it had done by then.
func (j Joiner) write(ctx context.Context, p project.Project, who *Joined, asking *keys.Key) error {
	if who.Listed {
		err := editPeople(ctx, p, j.Git, func(text []byte) ([]byte, error) { return settings.AddPerson(text, who.Person) })
		if err != nil {
			return fmt.Errorf("add %s to the people in %s: %w", who.Person.Name, settings.PeopleFile, err)
		}
	}
	if err := j.seat(ctx, p, who); err != nil {
		return err
	}
	if who.Access != encryption.RequestedNeeded {
		return nil
	}
	if asking == nil {
		made, err := j.Keys.New(keyName(who.Person))
		if err != nil {
			return fmt.Errorf("%s, but can't make a key to ask for access with: %w", done(*who), err)
		}
		who.Made, asking = &made, &made
	}
	if err := j.Access.Request(ctx, p, who.Person.ID, asking.Recipient()); err != nil {
		return fmt.Errorf("%s, but can't ask for access: %w", done(*who), err)
	}
	who.Access = encryption.RequestedMade
	return nil
}

// seat sets the machine's person to who's in the global git config, where
// it names none, noting in who whether it did. Its error says what was done
// by then.
func (j Joiner) seat(ctx context.Context, p project.Project, who *Joined) error {
	seated, err := project.Seat(ctx, p.Git(j.Git), who.Person.ID)
	if err != nil {
		return fmt.Errorf("%s, but can't set %s in the global git config: %w", done(*who), project.PersonSetting, err)
	}
	who.Seated = seated
	return nil
}

// done words what joining as who has done before it seats them: their line
// added to the people file, where it is new, or nothing.
func done(who Joined) string {
	if who.Listed {
		return fmt.Sprintf("added %s to the people in %s, and staged it", who.Person.Name, settings.PeopleFile)
	}
	return fmt.Sprintf("%s is one of the people already", who.Person.Name)
}

// whoJoins is who the machine's person joins people as, named name: their
// id, machine, where git's config names one, "" where it names none, so
// newPerson draws one where they are new; and whether they are listed
// already, or are to be.
func whoJoins(people record.People, name string, machine record.Person, newPerson func() record.Person) (Joined, error) {
	if known := people.Lookup(string(machine)); machine != "" && len(known) == 1 {
		if err := ensureStaying(known[0]); err != nil {
			return Joined{}, err
		}
		return Joined{Person: known[0], Known: true}, nil
	}
	found := people.Lookup(name)
	if len(found) == 0 {
		if err := ensureNewPerson(people, name); err != nil {
			return Joined{}, err
		}
	}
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
	case len(found) == 1 && found[0].Left != "":
		return Joined{}, ensureStaying(found[0])
	case len(found) == 1:
		return Joined{Person: found[0]}, nil
	case machine == "":
		return Joined{Person: record.Named[record.Person]{ID: newPerson(), Name: name}, Listed: true}, nil
	}
	return Joined{Person: record.Named[record.Person]{ID: machine, Name: name}, Listed: true}, nil
}

// ensureStaying refuses joining as person where they have left the
// project: they come back to it first (D3nyz2).
func ensureStaying(person record.Named[record.Person]) error {
	if person.Left == "" {
		return nil
	}
	return &refusedError{
		why: fmt.Sprintf("%s left the project on %s, and only the people still on it join", person.Name, person.Left),
		fix: record.Returning(person) + ", then join",
	}
}

// ensureNewPerson refuses name for a new person of people, as ensureNew
// does, and a person's id the project doesn't know, saying so.
func ensureNewPerson(people record.People, name string) error {
	if shaped, ok := errors.AsType[*record.IDShapedError](record.CheckName(name)); ok && !shaped.Contact {
		return &refusedError{
			why: fmt.Sprintf("%s is a person's id, and no one of the project's people has it", name),
			fix: "join with the name you go by, or with your id as " + settings.PeopleFile + " lists it",
		}
	}
	return ensureNew(name, people.CheckPersonName, "join under a name of your own, such as your full name")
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

// namedKey is the key here in.Key names. It refuses a name no key here has.
func namedKey(in Join) (*keys.Key, error) {
	for _, k := range in.Held.Keys {
		if k.Name() == in.Key {
			return &k, nil
		}
	}
	return nil, &refusedError{why: fmt.Sprintf("the keys folder holds no key named %s", in.Key), fix: "ledger key list names the keys here"}
}

// onlyKey is the only key held, to ask for access with; nil where there
// are none, so one is to be made. It refuses several, as which to ask with
// is the person's to name.
func onlyKey(held keys.Held) (*keys.Key, error) {
	switch {
	case len(held.Keys) == 1:
		return &held.Keys[0], nil
	case len(held.Keys) > 1:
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

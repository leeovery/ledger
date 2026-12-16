package encryption

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Requested is what asking for access finds, or did.
type Requested int

// What asking for access finds, or does.
const (
	RequestedUnknown Requested = iota
	RequestedHeld              // a key here opens the record already
	RequestedAlready           // the person's access file asks already, holding only its public key
	RequestedNeeded            // the person has no access file, so one is to be written
	RequestedMade              // it wrote the person's access file, holding only its public key
)

// Asking is what asking for access to p's record for person finds, writing
// nothing: a key of held opens it; the person's access file asks already,
// holding only its public key; or they have none, and need one. It refuses
// where their access file locks the ring, for a key on another machine, as
// a person keeps one access file, and the key that opens it is brought
// here, never another made (D101); and a project whose record isn't
// encrypted.
func (a Access) Asking(p project.Project, held []age.Identity, person record.Named[record.Person]) (Requested, error) {
	if err := ensureEncrypted(p); err != nil {
		return RequestedUnknown, err
	}
	if _, err := opened(p, held); err == nil {
		return RequestedHeld, nil
	} else if _, locked := errors.AsType[*refusedError](err); !locked {
		return RequestedUnknown, err
	}
	files, err := readAccess(p.Root)
	if err != nil {
		return RequestedUnknown, err
	}
	i := slices.IndexFunc(files, func(f named) bool { return f.name == string(person.ID) })
	switch {
	case i < 0:
		return RequestedNeeded, nil
	case files[i].file.HasRing():
		return RequestedUnknown, &refusedError{
			why: fmt.Sprintf("%s has access already: %s locks the ring for a key on another machine, and no key here opens it", person.Name, accessPath(string(person.ID))),
			fix: "bring that key to this machine, into your keys folder, as each person keeps one key and one access file; ledger key list on the other machine names it",
		}
	}
	return RequestedAlready, nil
}

// Request asks for access to p's record for person: it writes
// .ledger/access/<person's id> holding only the public key recipient, and
// stages it (D873ft). Asking says first whether one is needed. A request
// alone gives nothing: someone with access grants it, with Grant.
func (a Access) Request(ctx context.Context, p project.Project, person record.Person, recipient string) error {
	asked, err := access.Request(recipient)
	if err != nil {
		return err
	}
	f := file{accessPath(string(person)), asked.Encode()}
	return a.apply(ctx, p, change{run: accessCommand("ledger join"), fresh: &f, staging: []string{f.path}})
}

// Grant gives person access to p's record, where their access file asks for
// it, holding only their public key: it locks p's ring, as held opens it,
// for that key, in that file, and stages it (D873ft, D101). It refuses as
// opening the ring does, where the person's access file isn't there, and
// where it locks the ring already.
func (a Access) Grant(ctx context.Context, p project.Project, held []age.Identity, person record.Named[record.Person]) (Changed, error) {
	cur, err := a.open(ctx, p, held)
	if err != nil {
		return Changed{}, err
	}
	i := slices.IndexFunc(cur.files, func(f named) bool { return f.name == string(person.ID) })
	switch {
	case i < 0:
		return Changed{}, &refusedError{
			why: fmt.Sprintf("%s hasn't asked for access: there's no %s", person.Name, accessPath(string(person.ID))),
			fix: fmt.Sprintf("%s joins with ledger join --name %s, which asks for it, and commits and pushes; or give their public key, as ledger access add NAME KEY", person.Name, person.Name),
		}
	case cur.files[i].file.HasRing():
		return Changed{}, &refusedError{why: fmt.Sprintf("%s has access already: %s locks the ring", person.Name, accessPath(string(person.ID)))}
	}
	locked, err := access.Lock(cur.ring, cur.files[i].file.Recipient())
	if err != nil {
		return Changed{}, err
	}
	f := file{accessPath(string(person.ID)), locked.Encode()}
	ch := change{run: accessCommand("ledger access add"), files: []file{f}, staging: []string{f.path}}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return Changed{Locked: []string{string(person.ID)}}, nil
}

// Waiting are the people of p whose access files ask for access, holding
// only their public keys, in the order the files are named. It refuses a
// project whose record isn't encrypted, and a file in .ledger/access that
// isn't an access file.
func (a Access) Waiting(p project.Project) ([]record.Person, error) {
	holders, err := a.List(p)
	if err != nil {
		return nil, err
	}
	var out []record.Person
	for _, h := range holders {
		if who := record.Person(h.Name); !h.Locked && p.Rules().People.Has(who) {
			out = append(out, who)
		}
	}
	return out, nil
}

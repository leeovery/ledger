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

// Requested is what asking for access found, or did.
type Requested int

// What asking for access finds, or does.
const (
	RequestedUnknown Requested = iota
	RequestedHeld              // a key here opens the record already
	RequestedAlready           // the person's access file asks already, holding only its public key
	RequestedMade              // it wrote the person's access file, holding only its public key
)

// Request asks for access to p's record for person, where no key of held
// opens it: it writes .ledger/access/<person's id> holding only the public
// key recipient gives, and stages it (D873ft). recipient is asked only
// then, so a key is made only where one is needed. Where the person's
// access file is there already, holding only its public key, it says so,
// and writes nothing. A request alone gives nothing: someone with access
// grants it, with Grant. It refuses a project whose record isn't
// encrypted.
func (a Access) Request(ctx context.Context, p project.Project, held []age.Identity, person record.Person, recipient func() (string, error)) (Requested, error) {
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
	if slices.ContainsFunc(files, func(f named) bool { return f.name == string(person) && !f.file.HasRing() }) {
		return RequestedAlready, nil
	}
	key, err := recipient()
	if err != nil {
		return RequestedUnknown, err
	}
	asked, err := access.Request(key)
	if err != nil {
		return RequestedUnknown, err
	}
	f := file{accessPath(string(person)), asked.Encode()}
	ch := change{run: accessCommand("ledger join"), fresh: &f, staging: []string{f.path}}
	if err := a.apply(ctx, p, ch); err != nil {
		return RequestedUnknown, err
	}
	return RequestedMade, nil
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

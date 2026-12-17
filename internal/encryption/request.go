package encryption

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Requested is what asking for access finds, or did.
type Requested int

// What asking for access finds, or does.
const (
	RequestedUnknown Requested = iota
	RequestedHeld              // a key here opens the record already, or is the one the person's access file is for
	RequestedAlready           // the person's request holds the public key of a key here already
	RequestedNeeded            // the person has neither an access file nor a request, so a request is to be written
	RequestedMade              // it wrote the person's request, holding only its public key
)

// Asking is what asking for access to p's record for person finds, writing
// nothing: a key of held opens it, or is the one their access file is for;
// their request holds the public key of a key of held; or they have
// neither, and a request is needed. It refuses where their access file or
// request is for a key on another machine, as a person keeps one key, which
// is brought here, never another made (D101, D34w9t); a project whose
// record isn't encrypted; and as reading .ledger/access does.
func (a Access) Asking(ctx context.Context, p project.Project, held keys.Held, person record.Named[record.Person]) (Requested, error) {
	if err := ensureEncrypted(p); err != nil {
		return RequestedUnknown, err
	}
	repo := p.Git(a.Git)
	if _, err := opened(ctx, repo, p, held.Identities(), readAccess); err == nil {
		return RequestedHeld, nil
	} else if !errors.Is(err, errLockedHere) {
		return RequestedUnknown, err
	}
	entries, err := readAccess(ctx, repo, p)
	if err != nil {
		return RequestedUnknown, err
	}
	mine, ok := find(entries, access.Entry{Person: person.ID})
	if !ok {
		mine, ok = find(entries, access.Entry{Person: person.ID, Request: true})
	}
	switch {
	case !ok:
		return RequestedNeeded, nil
	case !holdsKey(held, mine.file.Recipient()):
		return RequestedUnknown, &KeyElsewhereError{Person: person.Name, Path: mine.Path(), Request: mine.Request}
	case mine.Request:
		return RequestedAlready, nil
	}
	return RequestedHeld, nil
}

// KeyElsewhereError refuses asking for access for a person whose access
// file or request is for a key on another machine: they bring that key
// here, as each person keeps one key, never another made (D101).
type KeyElsewhereError struct {
	Person  string // their name
	Path    string // their access file or request, from the repository's root
	Request bool   // whether Path is their request
}

func (e *KeyElsewhereError) Error() string {
	if e.Request {
		return fmt.Sprintf("%s has asked for access already, from another machine: %s holds the public key of a key there, and no key here is it", e.Person, e.Path)
	}
	return fmt.Sprintf("%s has access already: %s locks the ring for a key on another machine, and no key here opens it", e.Person, e.Path)
}

// Fix is to bring that key here.
func (*KeyElsewhereError) Fix() string {
	return "bring that key to this machine, into your keys folder, as each person keeps one key; ledger key list on the other machine names it"
}

// holdsKey reports whether held holds the key whose public key is
// recipient.
func holdsKey(held keys.Held, recipient string) bool {
	return slices.ContainsFunc(held.Keys, func(k keys.Key) bool { return k.Recipient() == recipient })
}

// Request asks for access to p's record for person: it writes their
// request, .ledger/access/<id>.request, holding only the public key
// recipient, and stages it (D873ft, D34w9t). Asking says first whether one
// is needed. A request alone gives nothing, and nothing locks the ring for
// it: someone with access grants it, with Grant.
func (a Access) Request(ctx context.Context, p project.Project, person record.Person, recipient string) error {
	asked, err := access.Request(recipient)
	if err != nil {
		return err
	}
	f := file{access.RequestPath(person), asked.Encode()}
	return a.apply(ctx, p, change{run: accessCommand("ledger join"), fresh: &f, staging: []string{f.path}})
}

// Grant grants the request of the one of p's people who names: it locks p's
// ring, as held opens it, for the public key their request holds, in their
// access file, takes the request out, and stages both, as git mv does
// (D873ft, D101, D34w9t). It refuses as finding them does, as opening the
// ring does, one who has access already, and one who hasn't asked.
func (a Access) Grant(ctx context.Context, p project.Project, held []age.Identity, who string) (Changed, error) {
	person, err := whom(p.Rules().People, who)
	if err != nil {
		return Changed{}, err
	}
	cur, err := a.open(ctx, p, held, readAccess)
	if err != nil {
		return Changed{}, err
	}
	if err := ensureNoAccess(cur, person); err != nil {
		return Changed{}, err
	}
	asked, ok := cur.find(access.Entry{Person: person.ID, Request: true})
	if !ok {
		name := handle(p, person)
		return Changed{}, &refusedError{
			why: fmt.Sprintf("%s hasn't asked for access: there's no %s", person.Name, access.RequestPath(person.ID)),
			fix: fmt.Sprintf("%s joins with ledger join --name %s on their own machine, which asks for it, and commits and pushes; or give their public key, with ledger access add %s KEY", person.Name, name, name),
		}
	}
	locked, err := access.Lock(cur.ring, asked.file.Recipient())
	if err != nil {
		return Changed{}, err
	}
	f := file{access.Path(person.ID), locked.Encode()}
	ch := change{run: accessCommand("ledger access add"), fresh: &f, removed: []string{asked.Path()}, staging: []string{asked.Path(), f.path}}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return Changed{Locked: []record.Person{person.ID}, Granted: true}, nil
}

// Waiting are the people of p still on the project who have asked for
// access, each by their request, in the order the files are named: one who
// has left is granted nothing (D3nyz2). It refuses as List does.
func (a Access) Waiting(ctx context.Context, p project.Project) ([]record.Person, error) {
	holders, err := a.List(ctx, p)
	if err != nil {
		return nil, err
	}
	people := p.Rules().People
	var out []record.Person
	for _, h := range holders {
		if h.Request && !people.HasLeft(h.Person) {
			out = append(out, h.Person)
		}
	}
	return out, nil
}

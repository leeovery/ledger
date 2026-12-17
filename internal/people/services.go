package people

import (
	"context"
	"fmt"
	"strings"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/shellword"
)

// serviceGranter gives a service, not yet listed, access to an encrypted
// record.
type serviceGranter interface {
	AddService(ctx context.Context, p project.Project, held []age.Identity, service record.Named[record.Service], recipient string) (encryption.Changed, error)
}

// ServiceAdder lists a service in a project's people file and gives it
// access: something that isn't a person, such as a check on GitHub,
// holding a key of its own (D7nsx4).
type ServiceAdder struct {
	Git git.Runner
	// NewService draws a new service's id: record.RandomService, or a source
	// a test fixes.
	NewService func() record.Service
	Access     serviceGranter
}

// AddService is the service to add: the name it goes by, the public key
// its private key opens the record with, and the machine's keys, which
// open the record's ring.
type AddService struct {
	Name string
	Key  string
	Held []age.Identity
}

// ServiceChanged is what adding or removing a service did.
type ServiceChanged struct {
	Service record.Named[record.Service]
	// Access is the access given or taken away, and the project key made,
	// where any was.
	Access encryption.Changed
}

// Add gives a new service, named in.Name, access to p's record, locking its
// ring, as in.Held opens it, for in.Key, in the service's access file, then
// lists the service in the people file, so the check reads its access file
// as the service's. It stages both, and commits nothing (D123). It refuses,
// before writing anything, a record of another format than the one this
// Ledger writes; a machine whose person has left, as AddContact does; a
// name nothing can go by, or another service, a contact or one of the
// people goes by already (D7nsx4); and as giving the service access
// refuses: a record that isn't encrypted, as a service is there only to
// hold access, a machine where the record is locked, and a public key that
// isn't an age post-quantum one.
func (s ServiceAdder) Add(ctx context.Context, p project.Project, in AddService) (ServiceChanged, error) {
	if err := p.Writable(); err != nil {
		return ServiceChanged{}, err
	}
	people := p.Rules().People
	if err := ensureNotLeft(ctx, p.Git(s.Git), people); err != nil {
		return ServiceChanged{}, err
	}
	name := strings.TrimSpace(in.Name)
	if err := ensureNewService(people, name); err != nil {
		return ServiceChanged{}, err
	}
	added := ServiceChanged{Service: record.Named[record.Service]{ID: s.NewService(), Name: name}}
	var err error
	if added.Access, err = s.Access.AddService(ctx, p, in.Held, added.Service, in.Key); err != nil {
		return ServiceChanged{}, err
	}
	err = editPeople(ctx, p, s.Git, func(text []byte) ([]byte, error) { return settings.AddService(text, added.Service) })
	if err != nil {
		return ServiceChanged{}, fmt.Errorf("gave %s access in %s, and staged it, but can't list it among the services in %s: %w",
			name, access.Path(record.Holder(added.Service.ID)), settings.PeopleFile, err)
	}
	return added, nil
}

// ensureNewService refuses name for a new service of people: one nothing
// can go by, as record.CheckName judges it; one a service goes by already;
// and one a contact or one of the people goes by, as a person, a contact
// and a service never share a name (D7nsx4).
func ensureNewService(people record.People, name string) error {
	fix := "give the service a name of its own, such as the system it runs in and what it does"
	if err := ensureNew(name, people.CheckServiceName, fix); err != nil {
		return err
	}
	if s, ok := people.ServiceOf(name); ok {
		return &refusedError{why: fmt.Sprintf("%s is a service already, as %s", s.Name, s.ID), fix: fix}
	}
	return nil
}

// serviceRevoker takes away all access a service holds to an encrypted
// record, and makes a new project key.
type serviceRevoker interface {
	RemoveService(ctx context.Context, p project.Project, held []age.Identity, service record.Named[record.Service]) (encryption.Changed, error)
}

// ServiceRemover takes a service out of a project: its access, and its line
// in the people file, as a service is named in no entry (D7nsx4).
type ServiceRemover struct {
	Git    git.Runner
	Access serviceRevoker
}

// RemoveService is the service to remove, by its name or its id, and the
// machine's keys, which open an encrypted record's ring.
type RemoveService struct {
	Name string
	Held []age.Identity
}

// Remove takes the service in.Name names out of p: it first takes away its
// access file, on every record, as encryption turned off keeps it, and,
// where p's record is encrypted, makes a new project key, so its key opens
// nothing recorded after; then it takes the service's line out of the
// people file. It stages what it writes, and commits nothing (D123). It
// refuses, before writing anything, a record of another format than the
// one this Ledger writes; a machine whose person has left, as AddContact
// does; and a name or id no service has, saying what it names where it
// names one of the people, a contact or Claude; and as taking access away
// refuses: where the record is locked on this machine, or the service
// holds the last access file.
func (s ServiceRemover) Remove(ctx context.Context, p project.Project, in RemoveService) (ServiceChanged, error) {
	if err := p.Writable(); err != nil {
		return ServiceChanged{}, err
	}
	people := p.Rules().People
	if err := ensureNotLeft(ctx, p.Git(s.Git), people); err != nil {
		return ServiceChanged{}, err
	}
	service, ok := people.ServiceOf(strings.TrimSpace(in.Name))
	if !ok {
		return ServiceChanged{}, notAService(people, strings.TrimSpace(in.Name))
	}
	removed := ServiceChanged{Service: service}
	var err error
	if removed.Access, err = s.Access.RemoveService(ctx, p, in.Held, service); err != nil {
		return ServiceChanged{}, err
	}
	err = editPeople(ctx, p, s.Git, func(text []byte) ([]byte, error) { return settings.RemoveService(text, service.ID) })
	if err != nil && removed.Access.Any() {
		return ServiceChanged{}, fmt.Errorf("took %s's access away, and staged it, but can't take it out of the services in %s: %w", service.Name, settings.PeopleFile, err)
	}
	if err != nil {
		return ServiceChanged{}, fmt.Errorf("take %s out of the services in %s: %w", service.Name, settings.PeopleFile, err)
	}
	return removed, nil
}

// notAService refuses name, which names no service of people: Claude, one
// of the people, who leaves instead, a contact, or no one.
func notAService(people record.People, name string) error {
	switch {
	case record.IsClaude(name):
		return &refusedError{why: "Claude is no service, and never holds access"}
	case len(people.Lookup(name)) > 0:
		return &refusedError{
			why: fmt.Sprintf("%s is one of the people, not a service", name),
			fix: "mark them as having left with ledger leave " + shellword.Quote(name) + ", which takes their access too",
		}
	}
	if _, err := people.Contact("NAME", name); err == nil {
		return &refusedError{why: fmt.Sprintf("%s is a contact, outside Ledger, not a service", name)}
	}
	return &refusedError{
		why: fmt.Sprintf("%s isn't a service", name),
		fix: "name a service, by its name or its id, as " + settings.PeopleFile + " lists the services",
	}
}

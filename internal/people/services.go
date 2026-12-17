package people

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	// Back is whether adding it brought a removed service back, its id
	// kept (D3kx4v).
	Back bool
	// Access is the access given or taken away, and the project key made,
	// where any was.
	Access encryption.Changed
}

// Add gives a service, named in.Name, access to p's record, locking its
// ring, as in.Held opens it, for in.Key, in the service's access file, then
// lists the service in the people file, so the check reads its access file
// as the service's. Where a removed service goes by in.Name, it brings that
// one back, its id kept and its mark taken off, as a removed service keeps
// its line (D3kx4v). It stages both files, and commits nothing (D123). It
// refuses, before writing anything, a record of another format than the
// one this Ledger writes; a machine whose person has left, as AddContact
// does; a name nothing can go by, or one another service, a contact or one
// of the people goes by (D7nsx4); and as giving the service access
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
	added, err := s.adding(people, strings.TrimSpace(in.Name))
	if err != nil {
		return ServiceChanged{}, err
	}
	if added.Access, err = s.Access.AddService(ctx, p, in.Held, added.Service, in.Key); err != nil {
		return ServiceChanged{}, err
	}
	list := func(text []byte) ([]byte, error) { return settings.AddService(text, added.Service) }
	if added.Back {
		list = func(text []byte) ([]byte, error) { return settings.BringBack(text, added.Service.ID) }
	}
	if err := editPeople(ctx, p, s.Git, list); err != nil {
		return ServiceChanged{}, fmt.Errorf("gave %s access in %s, and staged it, but can't list it as a service in %s: %w",
			added.Service.Name, access.Path(record.Holder(added.Service.ID)), settings.PeopleFile, err)
	}
	return added, nil
}

// adding is the service that adding one named name to people adds: the
// removed service going by name, brought back, or else a new one. It
// refuses a name nothing can go by, as record.CheckName judges it, and one
// that another service, a contact or one of the people goes by, as
// People.CheckServiceName judges it (D7nsx4).
func (s ServiceAdder) adding(people record.People, name string) (ServiceChanged, error) {
	refuse := func(err error) error {
		return &refusedError{why: err.Error(), fix: "give the service a name of its own, such as the system it runs in and what it does"}
	}
	if err := record.CheckName(name); err != nil {
		return ServiceChanged{}, refuse(err)
	}
	if gone, ok := people.ServiceOf(name); ok && gone.HasLeft() {
		gone.Left = ""
		return ServiceChanged{Service: gone, Back: true}, nil
	}
	if err := people.CheckServiceName(name); err != nil {
		return ServiceChanged{}, refuse(err)
	}
	return ServiceChanged{Service: record.Named[record.Service]{ID: s.NewService(), Name: name}}, nil
}

// serviceRevoker takes away all access a service holds to an encrypted
// record, and makes a new project key.
type serviceRevoker interface {
	RemoveService(ctx context.Context, p project.Project, held []age.Identity, service record.Named[record.Service]) (encryption.Changed, error)
}

// ServiceRemover takes a service out of a project: its access, and marks
// its line in the people file removed (D7nsx4, D3kx4v).
type ServiceRemover struct {
	Git git.Runner
	// Now gives the day the service is removed.
	Now    func() time.Time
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
// nothing recorded after; then it marks the service's line in the people
// file removed today, the line kept, as a line taken out would come back
// in a merge by union (D3kx4v). It stages what it writes, and commits
// nothing (D123). It refuses, before writing anything, a record of another
// format than the one this Ledger writes; a machine whose person has left,
// as AddContact does; a service removed already; and a name or id no
// service has, saying what it names where it names one of the people, a
// contact or Claude; and as taking access away refuses: where the record
// is locked on this machine, or no person's access file would be left.
func (s ServiceRemover) Remove(ctx context.Context, p project.Project, in RemoveService) (ServiceChanged, error) {
	if err := p.Writable(); err != nil {
		return ServiceChanged{}, err
	}
	people := p.Rules().People
	if err := ensureNotLeft(ctx, p.Git(s.Git), people); err != nil {
		return ServiceChanged{}, err
	}
	name := strings.TrimSpace(in.Name)
	service, ok := people.ServiceOf(name)
	switch {
	case !ok:
		return ServiceChanged{}, notAService(people, name)
	case service.HasLeft():
		return ServiceChanged{}, &refusedError{
			why: fmt.Sprintf("%s was removed already, on %s", service.Name, service.Left),
			fix: "to bring it back, give it a key again with ledger service add " + shellword.Quote(service.Name) + " KEY",
		}
	}
	removed := ServiceChanged{Service: service}
	var err error
	if removed.Access, err = s.Access.RemoveService(ctx, p, in.Held, service); err != nil {
		return ServiceChanged{}, err
	}
	removed.Service.Left = record.DateOf(s.Now())
	err = editPeople(ctx, p, s.Git, func(text []byte) ([]byte, error) { return settings.MarkRemoved(text, service.ID, removed.Service.Left) })
	if err != nil && removed.Access.Any() {
		return ServiceChanged{}, fmt.Errorf("took the access of %s away, and staged it, but can't mark it removed in %s: %w", service.Name, settings.PeopleFile, err)
	}
	if err != nil {
		return ServiceChanged{}, fmt.Errorf("mark %s removed in %s: %w", service.Name, settings.PeopleFile, err)
	}
	return removed, nil
}

// notAService refuses name, which names no service of people: Claude, one
// of the people, a contact, or no one.
func notAService(people record.People, name string) error {
	switch {
	case record.IsClaude(name):
		return &refusedError{why: "Claude is no service, and never holds access"}
	case len(people.Lookup(name)) > 0:
		return &refusedError{why: fmt.Sprintf("%s is one of the people, not a service", name)}
	}
	if _, err := people.Contact("NAME", name); err == nil {
		return &refusedError{why: fmt.Sprintf("%s is a contact, outside Ledger, not a service", name)}
	}
	return &refusedError{
		why: fmt.Sprintf("%s isn't a service", name),
		fix: "name a service, by its name or its id, as " + settings.PeopleFile + " lists the services",
	}
}

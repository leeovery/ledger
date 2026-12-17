package record

import (
	"fmt"
	"slices"

	"github.com/leeovery/ledger/internal/shellword"
)

// serviceNote is the word Ledger prints beside the name of a service, as
// Name and NameIn print it (D7nsx4), and removedNote the word after it for
// a service removed (D3kx4v).
const (
	serviceNote = "service"
	removedNote = "removed"
)

// BringBackFix is the fix that brings back the service named service, one
// removed: a key given it again with ledger service add, which keeps its
// id (D3kx4v).
func BringBackFix(service string) string {
	return "to bring it back, give it a key again with ledger service add " + shellword.Quote(service) + " KEY"
}

// WithServices is p with services listed as its services, in place of any
// it lists.
func (p People) WithServices(services []Named[Service]) People {
	p.services = slices.Clone(services)
	return p
}

// Services are the services, in the order listed.
func (p People) Services() []Named[Service] { return slices.Clone(p.services) }

// HasService reports whether id is one of the services, those removed
// among them.
func (p People) HasService(id Service) bool {
	_, ok := p.service(id)
	return ok
}

// ServiceOf is the service word names, by its id, or else by its name, case
// aside, if one does, removed or not: a service is never named by an entry,
// so only a command naming one asks (D7nsx4).
func (p People) ServiceOf(word string) (Named[Service], bool) {
	if found := matching(p.services, word); len(found) > 0 {
		return found[0], true
	}
	return Named[Service]{}, false
}

// Holds reports whether h may hold access, as an access file named by it
// does: one of the people or a service, those who have left among them,
// whose access the check refuses (D34w9t, D7nsx4).
func (p People) Holds(h Holder) bool {
	return p.Has(Person(h)) || p.HasService(Service(h))
}

// Gone reports whether h is listed as having left: one of the people who
// has left, or a service removed. Neither holds access (D3nyz2, D3kx4v).
func (p People) Gone(h Holder) bool {
	if person, ok := h.Person(); ok {
		return p.HasLeft(person)
	}
	s, ok := p.service(Service(h))
	return ok && s.HasLeft()
}

// service is the service with id, if one is.
func (p People) service(id Service) (Named[Service], bool) {
	if i := slices.IndexFunc(p.services, func(n Named[Service]) bool { return n.ID == id }); i >= 0 {
		return p.services[i], true
	}
	return Named[Service]{}, false
}

// namesService refuses word, given in field and naming a service, which
// holds access and is named by no entry (D7nsx4); instead is what to give.
func namesService(field, word, instead string) error {
	return fmt.Errorf("%s names %s, a service, which holds access and is named by no entry: %s", field, word, instead)
}

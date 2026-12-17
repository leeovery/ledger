package record

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/shellword"
)

type (
	// Person names who made an entry, whose session made Claude's, who
	// agreed a decision, or whom a question is for: a person's id, or
	// Claude. An entry recorded before people had ids may name someone by
	// their name.
	Person string
	// Contact is a contact's id: someone outside Ledger whose answer or word
	// the record carries (D5pgvw).
	Contact string
)

// The letters a person's id and a contact's start with, before a digit
// from 2 to 9 and four of randomChars (D2pdsm, D5pgvw).
const (
	personPrefix  = "p"
	contactPrefix = "c"
)

var (
	personPattern  = regexp.MustCompile(`^` + personPrefix + randomTail + `$`)
	contactPattern = regexp.MustCompile(`^` + contactPrefix + randomTail + `$`)
)

// ErrNotAPersonID is returned, wrapped, for text that isn't a person's id
// or a contact's.
var ErrNotAPersonID = errors.New("not an id of the shape Ledger gives")

// RandomPerson is a new person's id, drawn from the system's secure source
// of randomness.
func RandomPerson() Person {
	return Person(randomID(personPrefix, secureByte))
}

// RandomContact is a new contact's id, drawn from the system's secure
// source of randomness.
func RandomContact() Contact {
	return Contact(randomID(contactPrefix, secureByte))
}

// PersonFromName is the id made from name for a person, as the migration to
// format 7 gives the former owner: its characters drawn from a hash of the
// name, so every machine, and every project of one person, makes the same.
func PersonFromName(name string) Person {
	return Person(randomID(personPrefix, hashed(name)))
}

// ContactFromName is the id made from name for a contact, as the migration
// to format 7 gives each person listed beyond the former owner.
func ContactFromName(name string) Contact {
	return Contact(randomID(contactPrefix, hashed(name)))
}

// hashed is a stream of bytes drawn from SHA-256 of text, then of each
// digest in turn, so it never runs dry.
func hashed(text string) func() byte {
	sum := sha256.Sum256([]byte(text))
	at := 0
	return func() byte {
		if at == len(sum) {
			sum, at = sha256.Sum256(sum[:]), 0
		}
		at++
		return sum[at-1]
	}
}

// ParsePersonID reads a person's id, refusing any other text, Claude
// included.
func ParsePersonID(s string) (Person, error) {
	if !personPattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w for a person, such as p4tq8n", s, ErrNotAPersonID)
	}
	return Person(s), nil
}

// ParseContactID reads a contact's id, refusing any other text.
func ParseContactID(s string) (Contact, error) {
	if !contactPattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w for a contact, such as c7hw2d", s, ErrNotAPersonID)
	}
	return Contact(s), nil
}

// Named is an id with the name it goes by: a person, or a contact. The name
// is a label, and the id what the record holds (D2pdsm).
type Named[T ~string] struct {
	ID   T
	Name string
}

// People are a project's people, who use Ledger, and its contacts, outside
// it, each an id with a name, as .ledger/people.toml lists them (D5pgvw).
type People struct {
	persons  []Named[Person]
	contacts []Named[Contact]
}

// NewPeople are these people and contacts.
func NewPeople(persons []Named[Person], contacts []Named[Contact]) People {
	return People{persons: slices.Clone(persons), contacts: slices.Clone(contacts)}
}

// Persons are the people, in the order listed.
func (p People) Persons() []Named[Person] { return slices.Clone(p.persons) }

// Contacts are the contacts, in the order listed.
func (p People) Contacts() []Named[Contact] { return slices.Clone(p.contacts) }

// Has reports whether id is one of the people.
func (p People) Has(id Person) bool {
	return slices.ContainsFunc(p.persons, func(n Named[Person]) bool { return n.ID == id })
}

// HasContact reports whether id is one of the contacts.
func (p People) HasContact(id Contact) bool {
	return slices.ContainsFunc(p.contacts, func(n Named[Contact]) bool { return n.ID == id })
}

// Name is the current name of the person or contact with id, Claude for
// Claude, and id itself where no one listed has it, as for someone since
// taken out, or named by name before people had ids (D90).
func (p People) Name(id string) string {
	if i := slices.IndexFunc(p.persons, func(n Named[Person]) bool { return string(n.ID) == id }); i >= 0 {
		return p.persons[i].Name
	}
	if i := slices.IndexFunc(p.contacts, func(n Named[Contact]) bool { return string(n.ID) == id }); i >= 0 {
		return p.contacts[i].Name
	}
	return id
}

// Handle is the word a printed command takes to name the person or contact
// with id: their name, or their id where another shares the name, as one
// shell word.
func (p People) Handle(id string) string {
	name := p.Name(id)
	if len(matching(p.persons, name))+len(matching(p.contacts, name)) > 1 {
		return id
	}
	return shellword.Quote(name)
}

// Lookup are the people word names: the one with word as their id, or else
// each with word as their name, case aside.
func (p People) Lookup(word string) []Named[Person] {
	return slices.Clone(matching(p.persons, word))
}

// Person reads word, a name or an id, as one of the people, or Claude, by
// their id. field names what gave it, in the refusal. It refuses a word that
// names no one, or a contact, and a name two of the people share.
func (p People) Person(field, word string) (Person, error) {
	if IsClaude(word) {
		return Claude, nil
	}
	found := matching(p.persons, word)
	switch {
	case len(found) == 0 && len(matching(p.contacts, word)) > 0:
		return "", fmt.Errorf("%s names %s, a contact: give one of the people, or Claude, and name the contact in ask or from", field, word)
	case len(found) == 0:
		return "", &UnknownNameError{Field: field, Word: word, OrClaude: true}
	}
	return one(field, word, found)
}

// SectionPerson reads word, given in field as the person of a session
// file's section, as their id: an id as it is, whether or not they are one
// of the people now, as a session file stays its person's once they leave
// (D90); or the name of one of the people now. Claude it reads as Claude,
// whose section Places refuses, as Claude keeps no session file.
func (p People) SectionPerson(field, word string) (Person, error) {
	if IsClaude(word) {
		return Claude, nil
	}
	if id, err := ParsePersonID(word); err == nil {
		return id, nil
	}
	found := matching(p.persons, word)
	if len(found) == 0 {
		return "", fmt.Errorf("%s names %s, who isn't one of the people now: a section names its person by the id their session file is named for, such as p4tq8n, or by the name of one of the people now",
			field, word)
	}
	return one(field, word, found)
}

// Contact reads word, a name or an id, as one of the contacts, by their id.
// field names what gave it, in the refusal. It refuses a word that names no
// contact, or one of the people, and a name two contacts share.
func (p People) Contact(field, word string) (Contact, error) {
	found := matching(p.contacts, word)
	switch {
	case len(found) == 0 && len(matching(p.persons, word)) > 0:
		return "", fmt.Errorf("%s names %s, one of the people, not a contact: a person is named in by, for or agreed, and a contact, outside Ledger, in ask or from", field, word)
	case len(found) == 0:
		return "", &UnknownNameError{Field: field, Word: word, Contact: true}
	}
	return one(field, word, found)
}

// one is the id of the one in found, those word names, refusing two or
// more, as two who share a name. field names what gave it, in the refusal.
func one[T ~string](field, word string, found []Named[T]) (T, error) {
	if len(found) == 1 {
		return found[0].ID, nil
	}
	ids := make([]string, len(found))
	for i, n := range found {
		ids[i] = string(n.ID)
	}
	return "", fmt.Errorf("%s names %s, and %s share that name: give the id of the one meant", field, word, AndList(ids))
}

// matching are those in list that word names: by id, or else by name, case
// aside.
func matching[T ~string](list []Named[T], word string) []Named[T] {
	if i := slices.IndexFunc(list, func(n Named[T]) bool { return string(n.ID) == word }); i >= 0 {
		return list[i : i+1]
	}
	var out []Named[T]
	for _, n := range list {
		if strings.EqualFold(n.Name, word) {
			out = append(out, n)
		}
	}
	return out
}

// UnknownNameError is a name or an id given where it matches no one of the
// people, or no contact.
type UnknownNameError struct {
	Field    string
	Word     string
	Contact  bool // a contact was asked for
	OrClaude bool // a person was asked for, or Claude
}

func (e *UnknownNameError) Error() string {
	switch {
	case e.Contact:
		return fmt.Sprintf("%s names %s, who isn't one of the contacts", e.Field, e.Word)
	case e.OrClaude:
		return fmt.Sprintf("%s names %s, who isn't one of the people, nor Claude", e.Field, e.Word)
	}
	return fmt.Sprintf("%s names %s, who isn't one of the people", e.Field, e.Word)
}

// Fix is the command that adds them.
func (e *UnknownNameError) Fix() string {
	if e.Contact {
		return "where they're someone outside Ledger whose answer or word the record carries, add them with ledger contact add " + shellword.Quote(e.Word)
	}
	return "a person joins with ledger join --name NAME, on their own machine; someone outside Ledger is a contact, added with ledger contact add NAME, and named in ask or from"
}

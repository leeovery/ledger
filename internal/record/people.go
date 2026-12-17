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

// CheckName refuses a name no one can go by, person or contact: none, once
// spaces are trimmed; Claude's, as no one but Claude goes by it; and one
// shaped as a person's or a contact's id, with *IDShapedError, as a name
// given where an id may be would read as that id (D2pdsm).
func CheckName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("no name is given")
	case IsClaude(name):
		return errors.New("no one but Claude goes by the name Claude")
	case personPattern.MatchString(name):
		return &IDShapedError{Name: name}
	case contactPattern.MatchString(name):
		return &IDShapedError{Name: name, Contact: true}
	}
	return nil
}

// IDShapedError is a name shaped as a person's id, or a contact's, which no
// one can go by.
type IDShapedError struct {
	Name    string
	Contact bool // shaped as a contact's id
}

func (e *IDShapedError) Error() string {
	kind := "a person's"
	if e.Contact {
		kind = "a contact's"
	}
	return fmt.Sprintf("%s is shaped as %s id, and no one goes by an id as their name", e.Name, kind)
}

// Named is an id with the name it goes by: a person, or a contact. The name
// is a label, and the id what the record holds (D2pdsm).
type Named[T ~string] struct {
	ID   T
	Name string
	// Left is the day one of the people left the project, as PeopleFile
	// marks their line; "" for one still on it, and for every contact, as
	// only people leave (D3nyz2).
	Left Date
}

// PeopleFile lists a project's people and contacts, by its path from the
// repository's root (D6qbqw). A person's line never leaves it: leaving
// marks it (D3nyz2).
const PeopleFile = Dir + "/people.toml"

// LeftMark follows the name of one of the people who has left, wherever
// Ledger prints them by name (D3nyz2).
const LeftMark = "(left)"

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

// With is p with person listed last among the people, where they aren't
// one already.
func (p People) With(person Named[Person]) People {
	if p.Has(person.ID) {
		return p
	}
	return People{persons: append(slices.Clone(p.persons), person), contacts: p.contacts}
}

// Persons are the people, in the order listed.
func (p People) Persons() []Named[Person] { return slices.Clone(p.persons) }

// Contacts are the contacts, in the order listed.
func (p People) Contacts() []Named[Contact] { return slices.Clone(p.contacts) }

// Has reports whether id is one of the people.
func (p People) Has(id Person) bool {
	return slices.ContainsFunc(p.persons, func(n Named[Person]) bool { return n.ID == id })
}

// HasLeft reports whether id is one of the people who has left the project
// (D3nyz2).
func (p People) HasLeft(id Person) bool {
	n, ok := p.person(id)
	return ok && n.Left != ""
}

// person is the one of the people with id, if one is.
func (p People) person(id Person) (Named[Person], bool) {
	if i := slices.IndexFunc(p.persons, func(n Named[Person]) bool { return n.ID == id }); i >= 0 {
		return p.persons[i], true
	}
	return Named[Person]{}, false
}

// Joined refuses keyboard, the machine's person, where they aren't one of
// the people, with *UnjoinedError: nothing then says whose session this is
// (D3hvyr); and where they have left, with *LeftError, as nothing new is
// recorded in their name (D3nyz2).
func (p People) Joined(keyboard Person) error {
	n, ok := p.person(keyboard)
	switch {
	case !ok:
		return &UnjoinedError{Keyboard: keyboard}
	case n.Left != "":
		return &LeftError{Person: n, Handle: p.Handle(string(n.ID))}
	}
	return nil
}

// CheckPersonName refuses name for a new person where a contact goes by
// it, with *SharedNameError: a person and a contact never share a name, as
// one name naming both reads as either (D5pgvw).
func (p People) CheckPersonName(name string) error {
	return sharedName(named(p.contacts, name), true)
}

// CheckContactName refuses name for a new contact where one of the people
// goes by it, as CheckPersonName refuses a contact's for a person.
func (p People) CheckContactName(name string) error {
	return sharedName(named(p.persons, name), false)
}

// sharedName refuses a name going, those listed by it, contacts where
// contacts, go by already; nil where none do.
func sharedName[T ~string](going []Named[T], contacts bool) error {
	if len(going) == 0 {
		return nil
	}
	ids := make([]string, len(going))
	for i, n := range going {
		ids[i] = string(n.ID)
	}
	return &SharedNameError{Name: going[0].Name, IDs: ids, Contact: contacts}
}

// SharedNameError is a name for someone new that one of the other kind
// goes by: a person and a contact never share one (D5pgvw).
type SharedNameError struct {
	Name    string   // as listed
	IDs     []string // of each going by it
	Contact bool     // whether those going by it are contacts
}

func (e *SharedNameError) Error() string {
	kind := "the name of one of the people"
	if e.Contact {
		kind = "a contact's name"
	}
	return fmt.Sprintf("%s is %s, as %s, and a person and a contact never share one", e.Name, kind, AndList(e.IDs))
}

// HasContact reports whether id is one of the contacts.
func (p People) HasContact(id Contact) bool {
	return slices.ContainsFunc(p.contacts, func(n Named[Contact]) bool { return n.ID == id })
}

// Name is how Ledger prints the person or contact with id: their current
// name, with LeftMark after it where they have left, as "Dana (left)";
// Claude for Claude; and id itself where no one listed has it, as for a
// line taken out by hand, which the check refuses (D3nyz2).
func (p People) Name(id string) string {
	if n, ok := p.person(Person(id)); ok && n.Left != "" {
		return n.Name + " " + LeftMark
	}
	return p.label(id)
}

// label is the current name of the person or contact with id, as their line
// gives it; Claude for Claude, and id itself where no one listed has it.
func (p People) label(id string) string {
	if n, ok := p.person(Person(id)); ok {
		return n.Name
	}
	if i := slices.IndexFunc(p.contacts, func(n Named[Contact]) bool { return string(n.ID) == id }); i >= 0 {
		return p.contacts[i].Name
	}
	return id
}

// Handle is the word a printed command takes to name the person or contact
// with id: their name, or their id where another shares the name.
func (p People) Handle(id string) string {
	name := p.label(id)
	if len(matching(p.persons, name))+len(matching(p.contacts, name)) > 1 {
		return id
	}
	return name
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
// file's section, as one of the people, by their id: the id their session
// file is named for, or their name. Those who have left are among them, as
// their session files stay theirs (D3nyz2). Claude it reads as Claude,
// whose section Places refuses, as Claude keeps no session file.
func (p People) SectionPerson(field, word string) (Person, error) {
	if IsClaude(word) {
		return Claude, nil
	}
	found := matching(p.persons, word)
	if len(found) == 0 {
		return "", fmt.Errorf("%s names %s, who isn't one of the people: a section names its person by the id their session file is named for, such as p4tq8n, or by their name",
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
	return named(list, word)
}

// named are those in list going by name, case and the spaces around it
// aside.
func named[T ~string](list []Named[T], name string) []Named[T] {
	var out []Named[T]
	for _, n := range list {
		if strings.EqualFold(strings.TrimSpace(n.Name), strings.TrimSpace(name)) {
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

// LeftError is one of the people who has left the project, where only those
// still on it may be: named in a new entry's field, or as the machine's
// person, whose session it would be (D3nyz2). Entries already in the record
// keep naming them (D90).
type LeftError struct {
	Field  string // the entry's field naming them; "" for the machine's person
	Person Named[Person]
	Handle string // the word a printed command takes to name them, as People.Handle gives it
}

func (e *LeftError) Error() string {
	if e.Field == "" {
		return fmt.Sprintf("this machine's person, %s, left the project on %s, so nothing new is recorded in their name", e.Person.Name, e.Person.Left)
	}
	return fmt.Sprintf("%s names %s, who left the project on %s: a new entry names only Claude and the people still on it", e.Field, e.Person.Name, e.Person.Left)
}

// Fix is to name someone still on the project; or, for the machine's person,
// to come back to it, as Returning says, then join.
func (e *LeftError) Fix() string {
	if e.Field == "" {
		return Returning(e.Person) + ", then join with ledger join --name " + shellword.Quote(e.Handle)
	}
	return "name one of the people still on the project, or Claude; " + Returning(e.Person)
}

// Returning is how person, one of the people who has left, comes back to
// the project: their line in PeopleFile without left, committed and pushed.
func Returning(person Named[Person]) string {
	return fmt.Sprintf("if %s is back on the project, take left = %s off their line in %s, commit it and push", person.Name, person.Left, PeopleFile)
}

// UnlistedError is a person's id the record uses that PeopleFile doesn't
// list, as a line taken out by hand leaves it: a person's line never goes,
// as leaving marks it (D3nyz2).
type UnlistedError struct {
	Field string // where the record uses it
	ID    Person
}

func (e *UnlistedError) Error() string {
	return fmt.Sprintf("%s names %s, whom %s doesn't list, and a person's line never leaves it", e.Field, e.ID, PeopleFile)
}

// Fix is to put their line back, then mark them as having left.
func (e *UnlistedError) Fix() string {
	return Unlisted(e.ID)
}

// Unlisted is the fix of id, a person's id the record uses that PeopleFile
// doesn't list: their line put back, then marked left.
func Unlisted(id Person) string {
	return fmt.Sprintf("put their line back in %s, as a commit before it was taken out holds it, then mark them as having left with ledger leave %s", PeopleFile, id)
}

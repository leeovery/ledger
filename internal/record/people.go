package record

import (
	"cmp"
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
	// Service is a service's id: something that isn't a person, such as a
	// check on GitHub, holding access to an encrypted record with a key of
	// its own, and named in no entry (D7nsx4).
	Service string
	// Holder is the id of one who may hold access to an encrypted record,
	// which names their access file (D34w9t).
	Holder string
)

// The letters a person's id, a contact's and a service's start with, before
// a digit from 2 to 9 and four of randomChars (D2pdsm, D5pgvw, D7nsx4).
const (
	personPrefix  = "p"
	contactPrefix = "c"
	servicePrefix = "s"
)

var (
	personPattern  = regexp.MustCompile(`^` + personPrefix + randomTail + `$`)
	contactPattern = regexp.MustCompile(`^` + contactPrefix + randomTail + `$`)
	servicePattern = regexp.MustCompile(`^` + servicePrefix + randomTail + `$`)
)

// errNotIDShaped is returned, wrapped, for text that isn't an id of the
// shape Ledger gives the one asked for: a person, a contact or a service.
var errNotIDShaped = errors.New("not an id of the shape Ledger gives")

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

// RandomService is a new service's id, drawn from the system's secure
// source of randomness.
func RandomService() Service {
	return Service(randomID(servicePrefix, secureByte))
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
		return "", fmt.Errorf("%q is %w for a person, such as p4tq8n", s, errNotIDShaped)
	}
	return Person(s), nil
}

// ParseContactID reads a contact's id, refusing any other text.
func ParseContactID(s string) (Contact, error) {
	if !contactPattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w for a contact, such as c7hw2d", s, errNotIDShaped)
	}
	return Contact(s), nil
}

// ParseServiceID reads a service's id, refusing any other text.
func ParseServiceID(s string) (Service, error) {
	if !servicePattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w for a service, such as s4abcd", s, errNotIDShaped)
	}
	return Service(s), nil
}

// ParseHolderID reads the id of a holder of access: a person's or a
// service's, refusing any other text (D34w9t, D7nsx4).
func ParseHolderID(s string) (Holder, error) {
	if !personPattern.MatchString(s) && !servicePattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w for a person or a service, such as p4tq8n or s4abcd", s, errNotIDShaped)
	}
	return Holder(s), nil
}

// Person is h as the id of one of the people, and whether it is one: not
// where h is a service's (D7nsx4).
func (h Holder) Person() (Person, bool) {
	if !personPattern.MatchString(string(h)) {
		return "", false
	}
	return Person(h), true
}

// CheckName refuses a name nothing can go by, person, contact or service:
// none, once spaces are trimmed; Claude's, as no one but Claude goes by it;
// and one shaped as an id Ledger gives, with *IDShapedError, as a name given
// where an id may be would read as that id (D2pdsm, D7nsx4).
func CheckName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return errors.New("no name is given")
	case IsClaude(name):
		return errors.New("no one but Claude goes by the name Claude")
	case personPattern.MatchString(name):
		return &IDShapedError{Name: name, Of: "a person's"}
	case contactPattern.MatchString(name):
		return &IDShapedError{Name: name, Of: "a contact's"}
	case servicePattern.MatchString(name):
		return &IDShapedError{Name: name, Of: "a service's"}
	}
	return nil
}

// IDShapedError is a name shaped as an id Ledger gives, which nothing can go
// by.
type IDShapedError struct {
	Name string
	Of   string // whose id it is shaped as: a person's, a contact's or a service's
}

func (e *IDShapedError) Error() string {
	return fmt.Sprintf("%s is shaped as %s id, and an id is never a name", e.Name, e.Of)
}

// Named is an id with the name it goes by: a person, a contact or a
// service. The name is a label, and the id what the record holds (D2pdsm).
type Named[T ~string] struct {
	ID   T
	Name string
	// Left is the day one of the people left the project, or a service was
	// removed from it, as PeopleFile marks their line, left for a person and
	// removed for a service; "" for one still on it, and for every contact,
	// as a contact never holds access (D3nyz2, D3kx4v).
	Left Date
}

// HasLeft reports whether n has left the project: one of the people marked
// as having left, or a service marked removed. It is the one test of
// either, wherever it is asked (D3nyz2, D3kx4v).
func (n Named[T]) HasLeft() bool { return n.Left != "" }

// PeopleFile lists a project's people and contacts, by its path from the
// repository's root (D6qbqw). A person's line never leaves it: leaving
// marks it (D3nyz2).
const PeopleFile = Dir + "/people.toml"

// leftNote is the word Ledger prints beside the name of one of the people
// who has left, as Name and NameIn print it (D3nyz2).
const leftNote = "left"

// People are a project's people, who use Ledger, its contacts, outside it,
// and its services, holding access without being people, each an id with a
// name, as .ledger/people.toml lists them (D5pgvw, D7nsx4).
type People struct {
	persons  []Named[Person]
	contacts []Named[Contact]
	services []Named[Service]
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
	p.persons = append(slices.Clone(p.persons), person)
	return p
}

// Persons are the people, in the order listed.
func (p People) Persons() []Named[Person] { return slices.Clone(p.persons) }

// Contacts are the contacts, in the order listed.
func (p People) Contacts() []Named[Contact] { return slices.Clone(p.contacts) }

// Has reports whether id is one of the people, those who have left among
// them.
func (p People) Has(id Person) bool {
	_, ok := p.person(id)
	return ok
}

// HasLeft reports whether id is one of the people who has left the project
// (D3nyz2).
func (p People) HasLeft(id Person) bool {
	n, ok := p.person(id)
	return ok && n.HasLeft()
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
	if !p.Has(keyboard) {
		return &UnjoinedError{Keyboard: keyboard}
	}
	if left := p.left(keyboard); left != nil {
		left.Keyboard = true
		return left
	}
	return nil
}

// Staying refuses id, one of the people, where they have left, with
// *LeftError: only those still on the project join, hold access, or are
// named by a new entry (D3nyz2). Anyone else it passes.
func (p People) Staying(id Person) error {
	if left := p.left(id); left != nil {
		return left
	}
	return nil
}

// left is the refusal of id where they are one of the people who has left;
// nil for anyone else.
func (p People) left(id Person) *LeftError {
	n, ok := p.person(id)
	if !ok || !n.HasLeft() {
		return nil
	}
	return &LeftError{Person: n, Handle: p.Handle(string(id))}
}

// CheckPersonName refuses name for a new person where a contact or a
// service goes by it, with *SharedNameError: a person, a contact and a
// service never share a name, as one name naming two kinds reads as either
// (D5pgvw, D7nsx4).
func (p People) CheckPersonName(name string) error {
	return cmp.Or(sharedName(named(p.contacts, name), contactsName, kindsApart), sharedName(named(p.services, name), servicesName, kindsApart))
}

// CheckContactName refuses name for a new contact where one of the people
// or a service goes by it, as CheckPersonName refuses a contact's for a
// person.
func (p People) CheckContactName(name string) error {
	return cmp.Or(sharedName(named(p.persons, name), personsName, kindsApart), sharedName(named(p.services, name), servicesName, kindsApart))
}

// CheckServiceName refuses name for a new service where one of the people
// or a contact goes by it, as CheckPersonName refuses a contact's for a
// person, and where another service goes by it, removed or not, as no two
// services share a name: the one test of it, wherever it is asked (D7nsx4,
// D3kx4v).
func (p People) CheckServiceName(name string) error {
	return cmp.Or(
		sharedName(named(p.persons, name), personsName, kindsApart),
		sharedName(named(p.contacts, name), contactsName, kindsApart),
		sharedName(named(p.services, name), servicesName, servicesApart),
	)
}

// What SharedNameError words a name as, by the kind of those going by it.
const (
	personsName  = "the name of one of the people"
	contactsName = "a contact's name"
	servicesName = "a service's name"
)

// The rules SharedNameError gives for refusing a name: one for a name
// another kind goes by, and one for a service's name another service goes
// by.
const (
	kindsApart    = "a person, a contact and a service never share a name"
	servicesApart = "no two services share one"
)

// sharedName refuses the name those in going go by already, of saying
// whose name it is, and rule why it is refused; nil where going holds no
// one.
func sharedName[T ~string](going []Named[T], of, rule string) error {
	if len(going) == 0 {
		return nil
	}
	ids := make([]string, len(going))
	for i, n := range going {
		ids[i] = string(n.ID)
	}
	return &SharedNameError{Name: going[0].Name, IDs: ids, Of: of, Rule: rule}
}

// SharedNameError is a name for someone new that another goes by: a
// person, a contact and a service never share one, nor do two services
// (D5pgvw, D7nsx4).
type SharedNameError struct {
	Name string   // as listed
	IDs  []string // of each going by it
	Of   string   // what the name is, by the kind of those going by it: a contact's name, say
	Rule string   // why it is refused
}

func (e *SharedNameError) Error() string {
	return fmt.Sprintf("%s is %s, as %s, and %s", e.Name, e.Of, AndList(e.IDs), e.Rule)
}

// HasContact reports whether id is one of the contacts.
func (p People) HasContact(id Contact) bool {
	return slices.ContainsFunc(p.contacts, func(n Named[Contact]) bool { return n.ID == id })
}

// Name is how Ledger prints the person, contact or service with id: their
// current name, marked where they have left, as "Dana (left)", and a
// service's, as "GitHub checks (service)", or "GitHub checks (service,
// removed)" once removed (D3kx4v); Claude for Claude; and id itself
// where no one listed has it, as for a line taken out by hand, which the
// check refuses (D3nyz2, D7nsx4).
func (p People) Name(id string) string { return p.noted(id, " (", ")") }

// NameIn is Name for a place inside brackets of its own, as "Dana, left".
func (p People) NameIn(id string) string { return p.noted(id, ", ", "") }

// noted is the current name of id, with leftNote after it, between before
// and after, where they have left, serviceNote where it is a service's, and
// removedNote after that where the service is removed.
func (p People) noted(id, before, after string) string {
	var note string
	switch {
	case p.HasLeft(Person(id)):
		note = leftNote
	case p.Gone(Holder(id)):
		note = serviceNote + ", " + removedNote
	case p.HasService(Service(id)):
		note = serviceNote
	default:
		return p.Label(id)
	}
	return p.Label(id) + before + note + after
}

// Label is the current name of the person, contact or service with id, as
// their line gives it, with no note of their leaving: how Claude speaks to
// the person at the keyboard. Claude for Claude, and id itself where no one
// listed has it.
func (p People) Label(id string) string {
	if n, ok := p.person(Person(id)); ok {
		return n.Name
	}
	if name, ok := nameIn(p.contacts, id); ok {
		return name
	}
	if name, ok := nameIn(p.services, id); ok {
		return name
	}
	return id
}

// nameIn is the name of the one in list with id, if one has it.
func nameIn[T ~string](list []Named[T], id string) (string, bool) {
	i := slices.IndexFunc(list, func(n Named[T]) bool { return string(n.ID) == id })
	if i < 0 {
		return "", false
	}
	return list[i].Name, true
}

// Handle is the word a printed command takes to name the person, contact
// or service with id: their name, or their id where another shares the
// name.
func (p People) Handle(id string) string {
	name := p.Label(id)
	if len(matching(p.persons, name))+len(matching(p.contacts, name))+len(matching(p.services, name)) > 1 {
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
// names no one, a contact or a service, and a name two of the people share.
func (p People) Person(field, word string) (Person, error) {
	if IsClaude(word) {
		return Claude, nil
	}
	found := matching(p.persons, word)
	switch {
	case len(found) == 0 && len(matching(p.contacts, word)) > 0:
		return "", fmt.Errorf("%s names %s, a contact: give one of the people, or Claude, and name the contact in ask or from", field, word)
	case len(found) == 0 && len(matching(p.services, word)) > 0:
		return "", namesService(field, word, "give one of the people, or Claude")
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
// contact, one of the people or a service, and a name two contacts share.
func (p People) Contact(field, word string) (Contact, error) {
	found := matching(p.contacts, word)
	switch {
	case len(found) == 0 && len(matching(p.persons, word)) > 0:
		return "", fmt.Errorf("%s names %s, one of the people, not a contact: a person is named in by, for or agreed, and a contact, outside Ledger, in ask or from", field, word)
	case len(found) == 0 && len(matching(p.services, word)) > 0:
		return "", namesService(field, word, "give a contact, someone outside Ledger whose answer or word the record carries")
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
// still on it may be: named in a new entry's field, at the keyboard, joining,
// or given access (D3nyz2). Entries already in the record keep naming them,
// and the check holds those to nothing more (D90).
type LeftError struct {
	Person Named[Person]
	Handle string // the word a printed command takes to name them, as People.Handle gives it
	// Field is the new entry's field naming them; "" for none.
	Field string
	// Keyboard is whether they are the machine's person, whose session it
	// would be.
	Keyboard bool
}

func (e *LeftError) Error() string {
	who, day := e.Person.Name, e.Person.Left
	switch {
	case e.Field != "":
		return fmt.Sprintf("%s names %s, who left the project on %s: a new entry names only Claude and the people still on it", e.Field, who, day)
	case e.Keyboard:
		return fmt.Sprintf("%s has left this project, so record nothing on this machine; whether %[1]s comes back is for the people still on it, one of whom takes left off their line", who)
	}
	return fmt.Sprintf("%s left the project on %s, and only the people still on it join or hold access", who, day)
}

// Fix is to come back to the project, then join again; or, for a new
// entry, to name someone still on it. At the keyboard of one who has left
// there is none: their coming back is for the people still on the project,
// never their own word, which a fix would act on.
func (e *LeftError) Fix() string {
	if e.Keyboard {
		return ""
	}
	back := fmt.Sprintf("if %s is back on the project, take left = %s off their line in %s, commit it and push; then they join again with ledger join --name %s",
		e.Person.Name, e.Person.Left, PeopleFile, shellword.Quote(e.Handle))
	if e.Field != "" {
		return "name one of the people still on the project, or Claude; " + back
	}
	return back
}

// UnlistedError is a person's id the record uses that PeopleFile doesn't
// list, as a line taken out by hand leaves it: a person's line never goes,
// as leaving marks it (D3nyz2).
type UnlistedError struct {
	Field string // where the record uses it
	ID    Person
}

func (e *UnlistedError) Error() string {
	return e.Field + " names " + UnlistedWhy(e.ID)
}

// Fix is to put their line back.
func (e *UnlistedError) Fix() string {
	return UnlistedFix(e.ID)
}

// UnlistedWhy is why the record may not use id, a person's id PeopleFile
// doesn't list, as each refusal of it words it after naming where it is
// used.
func UnlistedWhy(id Person) string {
	return fmt.Sprintf("%s, whom %s doesn't list, and a person's line never leaves it", id, PeopleFile)
}

// UnlistedFix is the fix of id, a person's id the record uses that
// PeopleFile doesn't list: their line put back as it was, marked left where
// they had left; then, where they hadn't, marked by ledger leave.
func UnlistedFix(id Person) string {
	return fmt.Sprintf("put their line back in %s as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave %s",
		PeopleFile, id)
}

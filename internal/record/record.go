// Package record is the design record: its entries, the line format of its
// log, and the rules a replay of the log holds every entry to.
package record

import (
	"errors"
	"path"
	"strings"
)

// Dir is the record's folder, at the repository's root.
const Dir = ".ledger"

// The pages every project at this format has, each by its path from the
// repository's root: the product as decided, what is in flight, and the
// words' meanings.
const (
	ProductPage  = Dir + "/product.md"
	NowPage      = Dir + "/now.md"
	GlossaryPage = Dir + "/glossary.md"
)

// RoadmapPage is the page of what a project might build, next and later,
// by its path from the repository's root. A project need not have one.
const RoadmapPage = Dir + "/roadmap.md"

// PlanPage is format 1's page of what is in flight, by its path from the
// repository's root, which format 2 renamed NowPage.
const PlanPage = Dir + "/plan.md"

// AreaPagesDir holds the areas' own pages, product/<area>.md, from the
// repository's root. A project need not have any.
const AreaPagesDir = Dir + "/product"

// IsAreaPage reports whether p, a path from the repository's root, is an
// area's own page: a .md file directly in AreaPagesDir.
func IsAreaPage(p string) bool {
	p = path.Clean(p)
	return path.Dir(p) == AreaPagesDir && path.Ext(p) == ".md"
}

// LogFile is the log's name in Dir.
const LogFile = "record.jsonl"

// LogPath is the log's path from the repository's root, and how an error
// names its lines, as check names them.
const LogPath = Dir + "/" + LogFile

// Format is the record's format this Ledger writes. A record of another
// format is read, but written only once migrate has moved it to this one.
const Format = 10

// Claude is always one who decides and answers, beside the people.
const Claude Person = "Claude"

// IsClaude reports whether word names Claude, case and the space around it
// aside: no one else goes by that name, a person or a contact.
func IsClaude(word string) bool {
	return strings.EqualFold(strings.TrimSpace(word), string(Claude))
}

// ClaudesCall marks a decision of Claude's that no one has agreed, right
// after its id, wherever it is cited.
const ClaudesCall = "(Claude's call)"

// Rules are what a replay judges entries by: the kinds of entry, and the
// people and contacts a new entry may name, as EnsurePeople holds it.
type Rules struct {
	Kinds  Kinds
	People People
	// WithRequired is each of Claude's entries naming, in with, the person
	// whose session made it, as from format 7 (D8vx7x).
	WithRequired bool
}

// NewRules are Ledger's kinds, with these people and contacts.
func NewRules(people People) Rules {
	return Rules{Kinds: DefaultKinds(), People: people}
}

// Resolve is e with each name in by, for, agreed, ask and from read as the
// id of whom it names, as People reads it, and the person of each section
// its said and cites name as SectionPerson reads it: Claude writes names, and
// the record holds ids (D5pgvw). It refuses a name that matches no one,
// Claude in agreed, and a contact where a person goes, or the reverse.
func (r Rules) Resolve(e Entry) (Entry, error) {
	e = e.clone()
	var err error
	if e.Said, err = r.place("said", e.Said); err != nil {
		return Entry{}, err
	}
	for i, c := range e.Cites {
		if e.Cites[i], err = r.place("cites", c); err != nil {
			return Entry{}, err
		}
	}
	if e.By, err = r.optionalPerson("by", e.By); err != nil {
		return Entry{}, err
	}
	if e.For, err = r.optionalPerson("for", e.For); err != nil {
		return Entry{}, err
	}
	for i, who := range e.Agreed {
		if e.Agreed[i], err = r.agreer(who); err != nil {
			return Entry{}, err
		}
	}
	if e.Ask, err = r.optionalContact("ask", e.Ask); err != nil {
		return Entry{}, err
	}
	if e.From, err = r.optionalContact("from", e.From); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// place is p with the person whose session file its section names read as
// their id; a frozen file's place, or a section naming no one, as it is.
func (r Rules) place(field string, p Place) (Place, error) {
	if p.Frozen != "" || p.Section.Person == "" {
		return p, nil
	}
	who, err := r.People.SectionPerson(field, string(p.Section.Person))
	p.Section.Person = who
	return p, err
}

func (r Rules) optionalPerson(field string, who Person) (Person, error) {
	if who == "" {
		return "", nil
	}
	return r.People.Person(field, string(who))
}

func (r Rules) optionalContact(field string, who Contact) (Contact, error) {
	if who == "" {
		return "", nil
	}
	return r.People.Contact(field, string(who))
}

// agreer reads who, named in a decision's agreed, as one of the people.
func (r Rules) agreer(who Person) (Person, error) {
	p, err := r.People.Person("agreed", string(who))
	if err == nil && p == Claude {
		return "", errors.New("agreed names Claude, who never agrees a decision: a person agrees Claude's calls")
	}
	return p, err
}

// EnsurePeople refuses e where it names, by id, someone who isn't one of the
// people now, in by, for, agreed or with, Claude aside in by and for; or
// someone who isn't one of the contacts now, in ask or from. A said or cites
// is no such name: the session file it names stays its person's once they
// leave. Its callers hold only a new line to it: one already in the record
// keeps whoever it names (D90). One of the people who has left is still one
// of them, so a line made while they were on the project merges in after
// they leave; only add holds a new entry to those still on it, as
// EnsureStaying does.
func (r Rules) EnsurePeople(e Entry) error {
	for _, n := range e.persons() {
		if n.who != "" && (!n.claude || n.who != Claude) && !r.People.Has(n.who) {
			return &UnknownNameError{Field: n.field, Word: string(n.who), OrClaude: n.claude}
		}
	}
	for _, n := range e.contacts() {
		if n.who != "" && !r.People.HasContact(n.who) {
			return &UnknownNameError{Field: n.field, Word: string(n.who), Contact: true}
		}
	}
	return nil
}

// EnsureStaying refuses e, a new entry, with *LeftError, where it names one
// of the people who has left, in by, for, agreed or with (D3nyz2).
func (r Rules) EnsureStaying(e Entry) error {
	for _, n := range e.persons() {
		if left := r.People.left(n.who); left != nil {
			left.Field = n.field
			return left
		}
	}
	return nil
}

// EnsureListed refuses e, any entry of a record at format 7 or later, with
// *UnlistedError, where it names by id a person whom the people don't list,
// in by, for, agreed or with, or as the person of a section its said or
// cites names: a person's line never goes, as leaving marks it (D3nyz2).
// Claude, and a frozen file's place, name no one.
func (r Rules) EnsureListed(e Entry) error {
	named := e.persons()
	for field, p := range e.places() {
		// A section's person not shaped as an id is refused by Places, as
		// the place's form.
		if p.Frozen == "" && personPattern.MatchString(string(p.Section.Person)) {
			named = append(named, personField{field: field, who: p.Section.Person})
		}
	}
	for _, n := range named {
		if n.who != "" && n.who != Claude && !r.People.Has(n.who) {
			return &UnlistedError{Field: n.field, ID: n.who}
		}
	}
	return nil
}

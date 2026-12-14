// Package record is the design record: its entries, the line format of its
// log, and the rules a replay of the log holds every entry to.
package record

import (
	"errors"
	"fmt"
	"slices"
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

// LogFile is the log's name in Dir.
const LogFile = "record.jsonl"

// LogPath is the log's path from the repository's root, and how an error
// names its lines, as check names them.
const LogPath = Dir + "/" + LogFile

// Format is the record's format this Ledger writes. A record of another
// format is read, but written only once migrate has moved it to this one.
const Format = 3

// Claude is always one of the people who decide and answer.
const Claude Person = "Claude"

// ClaudesCall marks a decision of Claude's that the owner hasn't agreed,
// right after its id, wherever it is cited.
const ClaudesCall = "(Claude's call)"

// Rules are what a replay judges entries by: the kinds of entry, and who
// may decide and answer in a new entry, as EnsurePeople holds it.
type Rules struct {
	Kinds  Kinds
	Owner  Person   // whose agreement Claude's calls wait on
	People []Person // those beyond the owner and Claude
}

// NewRules are Ledger's kinds, with this owner and these people.
func NewRules(owner Person, people []Person) (Rules, error) {
	if strings.TrimSpace(string(owner)) == "" {
		return Rules{}, errors.New("the record needs an owner")
	}
	if owner == Claude {
		return Rules{}, errors.New("the owner can't be Claude: Claude's calls wait on the owner's agreement")
	}
	return Rules{Kinds: DefaultKinds(), Owner: owner, People: slices.Clone(people)}, nil
}

// everyone is the owner, Claude and the people, in that order.
func (r Rules) everyone() []Person {
	return append([]Person{r.Owner, Claude}, r.People...)
}

// knows reports whether p is the owner, Claude or one of the people.
func (r Rules) knows(p Person) bool {
	return slices.Contains(r.everyone(), p)
}

// ParsePerson reads who as someone who decides or answers: the owner,
// Claude or one of the people. field names what gave it, in the refusal.
func (r Rules) ParsePerson(field, who string) (Person, error) {
	if p := Person(who); r.knows(p) {
		return p, nil
	}
	return "", r.unknown(field, Person(who))
}

// EnsurePeople refuses an entry that names, as who made it or who answers
// a question, someone who isn't the owner, Claude or one of the people now.
// Only a new entry is held to it: one already in the record keeps whoever
// it names, though they have since left the people.
func (r Rules) EnsurePeople(e Entry) error {
	named := []struct {
		field string
		who   Person
	}{{"by", e.By}, {"for", e.For}}
	for _, n := range named {
		if n.who != "" && !r.knows(n.who) {
			return r.unknown(n.field, n.who)
		}
	}
	return nil
}

// unknown is the error for a field naming someone the rules don't know.
func (r Rules) unknown(field string, p Person) error {
	names := make([]string, 0, len(r.everyone()))
	for _, q := range r.everyone() {
		names = append(names, string(q))
	}
	return fmt.Errorf("%s must be %s, not %q", field, oneOf(names), p)
}

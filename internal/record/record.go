// Package record is the design record: its entries, the line format of its
// log, and the rules a replay of the log holds every entry to.
package record

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// LogFile is the log's name in .ledger/, and how an error names its lines.
const LogFile = "record.jsonl"

// Format is the record's format this Ledger writes. A record of another
// format is read, but written only once migrate has moved it to this one.
const Format = 1

// Claude is always one of the people who decide and answer.
const Claude Person = "Claude"

// ClaudesCall marks a decision of Claude's that the owner hasn't agreed,
// right after its id, wherever it is cited.
const ClaudesCall = "(Claude's call)"

// Rules are what a replay judges entries by: the kinds of entry, and who
// may decide and answer.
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

// unknown is the error for a field naming someone the rules don't know.
func (r Rules) unknown(field string, p Person) error {
	names := make([]string, 0, len(r.everyone()))
	for _, q := range r.everyone() {
		names = append(names, string(q))
	}
	return fmt.Errorf("%s must be %s, not %q", field, oneOf(names), p)
}

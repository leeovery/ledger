package record

import (
	"fmt"
	"slices"
	"strings"
)

// Kind is one kind of entry: the prefix its ids take, its name, the entry
// type that makes one, the entry types that change one, and how one stands.
type Kind struct {
	Prefix    Prefix
	Name      string
	MadeBy    Type
	ChangedBy []Type
	Stands    Standing
}

// Standing is how an entry of a kind stands.
type Standing int

// The ways an entry stands.
const (
	StandingUnknown Standing = iota
	StandingForce            // in force until replaced
	StandingAnswer           // open until answered
	StandingStatus           // at a status it moves through
)

// changedBy reports whether an entry of type t may change an entry of k.
func (k Kind) changedBy(t Type) bool {
	return slices.Contains(k.ChangedBy, t)
}

// Kinds is the table of the kinds of entry a record holds. Every rule that
// asks what kind an id is, or what may change it, reads it here, so a kind
// of a project's own can join later as a setting.
type Kinds struct {
	table []Kind
}

// DefaultKinds are Ledger's four: decisions, questions, findings and
// experiments.
func DefaultKinds() Kinds {
	return Kinds{table: []Kind{
		{Prefix: "D", Name: "decision", MadeBy: TypeDecision, ChangedBy: []Type{TypeNote, TypeAgree, TypeRetag, TypeDecision, TypeKeep, TypeWithdraw}, Stands: StandingForce},
		{Prefix: "Q", Name: "question", MadeBy: TypeQuestion, ChangedBy: []Type{TypeNote, TypeAnswer, TypeAssign, TypeRetag, TypeKeep, TypeWithdraw}, Stands: StandingAnswer},
		{Prefix: "F", Name: "finding", MadeBy: TypeFinding, ChangedBy: []Type{TypeRetag, TypeFinding, TypeKeep, TypeWithdraw}, Stands: StandingForce},
		{Prefix: "E", Name: "experiment", MadeBy: TypeExperiment, ChangedBy: []Type{TypeProgress, TypeRetag, TypeKeep, TypeWithdraw}, Stands: StandingStatus},
	}}
}

// All are the kinds, in the table's order.
func (ks Kinds) All() []Kind {
	out := make([]Kind, len(ks.table))
	for i, k := range ks.table {
		k.ChangedBy = slices.Clone(k.ChangedBy)
		out[i] = k
	}
	return out
}

// Of is the kind an id names, by its prefix.
func (ks Kinds) Of(id ID) (Kind, bool) {
	return ks.find(func(k Kind) bool { return k.Prefix == id.Prefix() })
}

// Parse reads a kind from a word, in any case: its name, its name plural,
// or its prefix, as decision, decisions or D. It refuses any other word.
func (ks Kinds) Parse(word string) (Kind, error) {
	k, ok := ks.find(func(k Kind) bool {
		return strings.EqualFold(word, k.Name) || strings.EqualFold(word, k.Name+"s") || strings.EqualFold(word, string(k.Prefix))
	})
	if !ok {
		words := make([]string, len(ks.table))
		for i, k := range ks.table {
			words[i] = k.Name
		}
		return Kind{}, fmt.Errorf("%q is no kind of entry: %s", word, OrList(words))
	}
	return k, nil
}

// EntryOf is the kind of entry id names, refusing an id that names no
// entry: a research report's, or one whose prefix no kind takes.
func (ks Kinds) EntryOf(id ID) (Kind, error) {
	if id.Prefix() == ResearchPrefix {
		return Kind{}, fmt.Errorf("%s is a research report, in research/, not an entry", id)
	}
	k, ok := ks.Of(id)
	if !ok {
		prefixes := make([]string, len(ks.table))
		for i, k := range ks.table {
			prefixes[i] = string(k.Prefix)
		}
		return Kind{}, fmt.Errorf("%s is no entry's id: an entry's id starts %s", id, OrList(prefixes))
	}
	return k, nil
}

// MadeBy is the kind an entry of type t makes, if it makes one.
func (ks Kinds) MadeBy(t Type) (Kind, bool) {
	return ks.find(func(k Kind) bool { return k.MadeBy == t })
}

// changedBy are the kinds an entry of type t may change.
func (ks Kinds) changedBy(t Type) []Kind {
	var out []Kind
	for _, k := range ks.table {
		if k.changedBy(t) {
			out = append(out, k)
		}
	}
	return out
}

func (ks Kinds) find(match func(Kind) bool) (Kind, bool) {
	i := slices.IndexFunc(ks.table, match)
	if i < 0 {
		return Kind{}, false
	}
	return ks.All()[i], true
}

// names words kinds as a choice of one: "a decision", "a decision or a
// finding".
func names(kinds []Kind) string {
	words := make([]string, len(kinds))
	for i, k := range kinds {
		words[i] = article(k.Name)
	}
	return OrList(words)
}

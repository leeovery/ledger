package record

import (
	"slices"
	"strings"
)

// fieldSet is the fields an entry type holds, by their names in the log.
type fieldSet struct {
	required []string
	optional []string
	oneOf    []string // exactly one of these is given
	choice   string   // why exactly one of oneOf is given, as a refusal says it
}

// fieldsOf are an entry type's fields. Every entry has type, date and by,
// and may have with and from; every entry but a retag has said; an entry
// that makes an id has id and area. The rest are each type's own, as the
// spec's table lists them.
func fieldsOf(t Type, ks Kinds) fieldSet {
	own := ownFields(t)
	own.optional = append(own.optional, "with", "from")
	head := []string{"type", "date", "by"}
	if t != TypeRetag {
		head = append(head, "said")
	}
	if _, ok := ks.MadeBy(t); ok {
		head = append(head, "id", "area")
	}
	own.required = append(head, own.required...)
	return own
}

func ownFields(t Type) fieldSet {
	switch t {
	case TypeDecision:
		return fields("title text",
			"why rules_out alternatives grounds replaces updates reason relies_on sources evidence commits specs agreed related cites product_wide origin")
	case TypeQuestion:
		return fields("text", "for ask related relies_on part_of cites origin")
	case TypeNote:
		return fields("id text", "commits")
	case TypeAnswer:
		f := fields("id", "origin")
		f.oneOf = strings.Fields("decision decisions dropped")
		f.choice = "an answer names a decision, or a list of decisions, or says why the question was dropped: exactly one"
		return f
	case TypeAssign:
		return fields("ids for", "ask")
	case TypeAgree:
		return fields("ids", "")
	case TypeFinding:
		return fields("text known",
			"how command result relies_on replaces reason evidence commits specs sources related cites product_wide origin")
	case TypeExperiment:
		return fields("title question method status", "prediction rule results evidence commits specs sources why related relies_on")
	case TypeProgress:
		return fields("id", "status results why evidence commits specs sources related")
	case TypeRetag:
		return fields("ids area why", "")
	case TypeKeep:
		return fields("id relies_on", "")
	case TypeWithdraw:
		return fields("id why", "")
	case TypeMoved:
		f := fields("to", "")
		f.oneOf = strings.Fields("path commit")
		f.choice = "a moved entry moves a path or a commit: exactly one"
		return f
	case TypeRead:
		return fields("since", "")
	}
	return fieldSet{}
}

func fields(required, optional string) fieldSet {
	return fieldSet{required: strings.Fields(required), optional: strings.Fields(optional)}
}

// holds reports whether the type may hold the field.
func (f fieldSet) holds(name string) bool {
	return slices.Contains(f.required, name) || slices.Contains(f.optional, name) || slices.Contains(f.oneOf, name)
}

// unknown are the names among given that the type doesn't hold, sorted.
func (f fieldSet) unknown(given map[string]bool) []string {
	var out []string
	for name := range given {
		if !f.holds(name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// missing are the required fields not filled, in the table's order, leaving
// out those excused.
func (f fieldSet) missing(filled map[string]bool, excused ...string) []string {
	var out []string
	for _, name := range f.required {
		if !filled[name] && !slices.Contains(excused, name) {
			out = append(out, name)
		}
	}
	return out
}

// chosen is how many of the one-of fields are filled.
func (f fieldSet) chosen(filled map[string]bool) int {
	n := 0
	for _, name := range f.oneOf {
		if filled[name] {
			n++
		}
	}
	return n
}

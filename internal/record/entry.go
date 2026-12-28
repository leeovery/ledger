package record

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
)

// Entry is one line of the record. Which fields an entry may hold, and which
// it must, depends on its type (fields.go).
type Entry struct {
	Type Type
	// ID is the id the entry makes, or for a note, answer, progress, keep or
	// withdraw the id it changes.
	ID   ID
	Date Date
	By   Person
	With Person  // whose session made an entry of Claude's (D8vx7x)
	From Contact // whose word the entry records, where a contact's (D5pgvw)
	Said Place   // where it was said: a session file's section, or a frozen file's heading path
	Area Area

	// A moved entry's: the path, from .ledger/, or the commit, by its full
	// hash, that moved, and where it moved to: a path, a research report's
	// id or a commit (D4rrfd, D9aa3p). A path ending in / is a folder.
	Path   string
	Commit Commit
	To     string

	Since Date // the day a closing read of the whole record read from (D7sv2s)

	IDs []ID    // what an agree, assign or retag changes
	For Person  // who answers a question
	Ask Contact // whom a question's person asks, where a contact (D5pgvw)

	Title, Text string

	Question, Method string // an experiment's
	Status           Status
	Prediction, Rule string
	Results          string

	Known                Known // a finding's
	How, Command, Result string

	Why                             string
	RulesOut, Alternatives, Grounds []string
	Replaces, Updates               []ID
	Reason                          Reason
	ReliesOn                        []ID
	PartOf                          ID

	Decision  ID // an answer's
	Decisions []ID
	Dropped   string

	Sources     []ID // research reports
	Evidence    []string
	Commits     []Commit   // code, config included, by its commits (D8c446)
	Specs       []SpecName // specs, by name, live or built (D2raru)
	Agreed      []Person
	Related     []ID
	Cites       []Place // further places, in said's form
	ProductWide bool
	// Origin is free-form provenance from an import, kept and shown. Only
	// its was is read, by OldID; nothing else of it ever is.
	Origin jsontext.Value

	// line is the line of the log the entry is on, from 1, as ParseLog read
	// it; 0 for an entry not yet written, which comes after every line. The
	// moves after it are those its evidence and commits are read through.
	line int
}

// OldID is the id an import kept for the entry in its origin's was, such as
// B22: none where origin is no object holding was as a string.
func (e Entry) OldID() string {
	var o struct {
		Was string `json:"was"`
	}
	if e.Origin.Kind() != '{' || json.Unmarshal(e.Origin, &o) != nil {
		return ""
	}
	return o.Was
}

// Answered are the decisions an answer names: none where the question was
// dropped.
func (e Entry) Answered() []ID {
	if e.Decision != "" {
		return []ID{e.Decision}
	}
	return slices.Clone(e.Decisions)
}

// Label is what the entry is called: its title, or its text where it has
// none, as a question's or a finding's.
func (e Entry) Label() string {
	return cmp.Or(e.Title, e.Text)
}

// prose are the entry's words written for people: every field of text, and
// none of its ids, names, places or dates.
func (e Entry) prose() []string {
	fields := e.proseFields()
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = *f
	}
	return out
}

// proseFields are where e keeps its words written for people, each field of
// text and each item of a list of them.
func (e *Entry) proseFields() []*string {
	out := []*string{
		&e.Title, &e.Text, &e.Question, &e.Method, &e.Prediction, &e.Rule, &e.Results,
		&e.How, &e.Command, &e.Result, &e.Why, &e.Dropped,
	}
	for _, list := range [][]string{e.RulesOut, e.Alternatives, e.Grounds} {
		for i := range list {
			out = append(out, &list[i])
		}
	}
	return out
}

// idList is a field of e that lists ids.
type idList struct {
	field string
	ids   *[]ID
}

// idLists are e's fields that list ids, each by its name in the log.
func (e *Entry) idLists() []idList {
	return []idList{
		{"ids", &e.IDs}, {"replaces", &e.Replaces}, {"updates", &e.Updates}, {"relies_on", &e.ReliesOn},
		{"decisions", &e.Decisions}, {"sources", &e.Sources}, {"related", &e.Related},
	}
}

// personField is a field of an entry naming one of the people, and
// whether it may name Claude.
type personField struct {
	field  string
	who    Person
	claude bool
}

// persons are e's fields that name one of the people, by id, each with the
// field's name in the log: by and for, which may name Claude, with, and each
// in agreed. A said or cites names a person too, whose session file it is,
// but as a place, which stays theirs once they leave (D90), so it is none
// of these.
func (e Entry) persons() []personField {
	out := []personField{{"by", e.By, true}, {"for", e.For, true}, {"with", e.With, false}}
	for _, a := range e.Agreed {
		out = append(out, personField{"agreed", a, false})
	}
	return out
}

// contactField is a field of an entry naming one of the contacts.
type contactField struct {
	field string
	who   Contact
}

// contacts are e's fields naming one of the contacts, by their names in the
// log.
func (e Entry) contacts() []contactField {
	return []contactField{{"ask", e.Ask}, {"from", e.From}}
}

// About are the ids the entry makes or changes.
func (e Entry) About() []ID {
	if e.ID != "" {
		return []ID{e.ID}
	}
	return slices.Clone(e.IDs)
}

// clone is e with its own copy of every list, so what a caller does to one
// changes nothing in the record it came from.
func (e Entry) clone() Entry {
	e.IDs = slices.Clone(e.IDs)
	e.RulesOut = slices.Clone(e.RulesOut)
	e.Alternatives = slices.Clone(e.Alternatives)
	e.Grounds = slices.Clone(e.Grounds)
	e.Replaces = slices.Clone(e.Replaces)
	e.Updates = slices.Clone(e.Updates)
	e.ReliesOn = slices.Clone(e.ReliesOn)
	e.Decisions = slices.Clone(e.Decisions)
	e.Sources = slices.Clone(e.Sources)
	e.Evidence = slices.Clone(e.Evidence)
	e.Commits = slices.Clone(e.Commits)
	e.Specs = slices.Clone(e.Specs)
	e.Agreed = slices.Clone(e.Agreed)
	e.Related = slices.Clone(e.Related)
	e.Cites = slices.Clone(e.Cites)
	e.Origin = slices.Clone(e.Origin)
	return e
}

// makes reports whether the entry makes an id of a kind in ks.
func (e Entry) makes(ks Kinds) bool {
	_, ok := ks.MadeBy(e.Type)
	return ok
}

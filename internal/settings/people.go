package settings

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// PeopleFormat is the format from which the settings list the people and
// the contacts, each an id with a name, and name no owner (D49yqu, D5pgvw).
// Before it, they name an owner and the people beyond them, by name.
const PeopleFormat = 7

// namedTOML is a person or a contact as a table of people or contacts
// holds them.
type namedTOML struct {
	ID   string `toml:"id"`
	Name string `toml:"name"`
}

// peopleTOML is people, or contacts, as written: from format 7, tables of
// ids and names; before it, people as a list of names. Which it holds is
// judged against the format by who.
type peopleTOML struct {
	tables []namedTOML
	names  []string
	// problems are what's wrong with a table's keys, as decoding by hand
	// leaves them for Parse to name.
	problems []string
}

// UnmarshalTOML reads a list of names, or of tables, each with an id and a
// name.
func (p *peopleTOML) UnmarshalTOML(v any) error {
	switch list := v.(type) {
	case []map[string]any:
		for _, t := range list {
			p.table(t)
		}
		return nil
	case []any:
		for _, item := range list {
			switch item := item.(type) {
			case string:
				p.names = append(p.names, item)
			case map[string]any:
				p.table(item)
			default:
				return fmt.Errorf("holds %v, which is neither a name nor a table of an id and a name", item)
			}
		}
		return nil
	}
	return fmt.Errorf("must be a list, not %v", v)
}

// table reads one table of an id and a name.
func (p *peopleTOML) table(t map[string]any) {
	id, idOK := t["id"].(string)
	name, nameOK := t["name"].(string)
	if !idOK || !nameOK {
		p.problems = append(p.problems, fmt.Sprintf("holds a table without an id and a name, as strings: %v", t))
	}
	for _, key := range slices.Sorted(maps.Keys(t)) {
		if key != "id" && key != "name" {
			p.problems = append(p.problems, fmt.Sprintf("holds a table with the setting %q, which it doesn't know", key))
		}
	}
	p.tables = append(p.tables, namedTOML{ID: id, Name: name})
}

// given reports whether the settings list anyone here.
func (p peopleTOML) given() bool {
	return len(p.tables) > 0 || len(p.names) > 0
}

// who are the people and the contacts the settings list, at their format,
// and every problem with them.
func who(w settingsTOML) ([]record.Named[record.Person], []record.Named[record.Contact], []string) {
	if w.Format < PeopleFormat {
		return nil, nil, former7(w)
	}
	var problems []string
	if w.Owner != "" {
		problems = append(problems, fmt.Sprintf("owner is a setting before format %d, and the record is format %d, which names no owner: list each person under [[people]]", PeopleFormat, w.Format))
	}
	if len(w.People.names) > 0 {
		problems = append(problems, fmt.Sprintf("people lists names, as before format %d, and the record is format %d: list each person under [[people]], with an id and a name", PeopleFormat, w.Format))
	}
	if len(w.Contacts.names) > 0 {
		problems = append(problems, "contacts lists names: list each contact under [[contacts]], with an id and a name")
	}
	persons, personProblems := named("people", w.People, record.ParsePersonID)
	contacts, contactProblems := named("contacts", w.Contacts, record.ParseContactID)
	problems = slices.Concat(problems, personProblems, contactProblems, twice(persons, contacts))
	return persons, contacts, problems
}

// former7 are the problems with who the settings of a record before format
// 7 name: people as tables, contacts at all, or a person with no name.
func former7(w settingsTOML) []string {
	var problems []string
	if len(w.People.tables) > 0 || w.Contacts.given() {
		problems = append(problems, fmt.Sprintf("people and contacts with ids are settings from format %d, and the record is format %d: ledger migrate moves it on", PeopleFormat, w.Format))
	}
	for _, name := range w.People.names {
		if strings.TrimSpace(name) == "" {
			problems = append(problems, "people holds an empty name")
		}
	}
	return problems
}

// former is who the settings of a record before format 7 name, by name.
func former(w settingsTOML) Former {
	if w.Format >= PeopleFormat {
		return Former{}
	}
	return Former{Owner: w.Owner, People: w.People.names}
}

// named reads each table of key as an id, which parse reads, and a name,
// and names every problem with them.
func named[T ~string](key string, list peopleTOML, parse func(string) (T, error)) ([]record.Named[T], []string) {
	problems := make([]string, 0, len(list.problems))
	for _, p := range list.problems {
		problems = append(problems, key+" "+p)
	}
	var out []record.Named[T]
	for _, t := range list.tables {
		id, err := parse(t.ID)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", key, err))
		}
		name := strings.TrimSpace(t.Name)
		switch {
		case name == "":
			problems = append(problems, fmt.Sprintf("%s: %s has no name", key, t.ID))
		case strings.EqualFold(name, string(record.Claude)):
			problems = append(problems, fmt.Sprintf("%s: %s is named Claude, the name Claude goes by", key, t.ID))
		}
		out = append(out, record.Named[T]{ID: id, Name: name})
	}
	return out, problems
}

// twice are the problems of an id listed twice, among the people and the
// contacts together.
func twice(persons []record.Named[record.Person], contacts []record.Named[record.Contact]) []string {
	seen := make(map[string]bool)
	var problems []string
	ids := make([]string, 0, len(persons)+len(contacts))
	for _, p := range persons {
		ids = append(ids, string(p.ID))
	}
	for _, c := range contacts {
		ids = append(ids, string(c.ID))
	}
	for _, id := range ids {
		if id != "" && seen[id] {
			problems = append(problems, fmt.Sprintf("the id %s is listed twice", id))
		}
		seen[id] = true
	}
	return problems
}

// encoder writes TOML to w as a person writes .ledger.toml by hand: each
// table's keys flush with its header.
func encoder(w io.Writer) *toml.Encoder {
	enc := toml.NewEncoder(w)
	enc.Indent = ""
	return enc
}

// namedOut is each of list as a table writes it.
func namedOut[T ~string](list []record.Named[T]) []namedTOML {
	out := make([]namedTOML, len(list))
	for i, n := range list {
		out[i] = namedTOML{ID: string(n.ID), Name: n.Name}
	}
	return out
}

// AddPerson is text, the text of .ledger.toml, with a person added: a table
// under [[people]], at its end, every other line kept as written.
func AddPerson(text []byte, p record.Named[record.Person]) ([]byte, error) {
	return addTable(text, "people", string(p.ID), p.Name)
}

// AddContact is text, the text of .ledger.toml, with a contact added: a
// table under [[contacts]], at its end, every other line kept as written.
func AddContact(text []byte, c record.Named[record.Contact]) ([]byte, error) {
	return addTable(text, "contacts", string(c.ID), c.Name)
}

// addTable is text with a table of id and name added under key, at its end,
// and read back to check it parses.
func addTable(text []byte, key, id, name string) ([]byte, error) {
	var table bytes.Buffer
	if err := encoder(&table).Encode(map[string][]namedTOML{key: {{ID: id, Name: name}}}); err != nil {
		return nil, fmt.Errorf("encode %s: %w", File, err)
	}
	out := slices.Clone(text)
	if len(out) > 0 {
		out = append(withNewline(out), '\n')
	}
	out = append(out, table.Bytes()...)
	if _, err := Parse(out); err != nil {
		return nil, err
	}
	return out, nil
}

// formerLine is a line setting the owner, or people as a list of names on
// the one line, as before format 7: its key, then anything to its end.
var formerLine = regexp.MustCompile(`^[ \t]*(?:owner|people)[ \t]*=[^\n]*\n?$`)

// MovePeople is text, the text of .ledger.toml before format 7, with its
// owner and its people, each on a line of its own, taken out, and persons
// and contacts added at its end, as tables, every other line kept as
// written: the settings of format 7, as its migration makes them. It
// refuses settings whose people run over more than one line.
func MovePeople(text []byte, persons []record.Named[record.Person], contacts []record.Named[record.Contact]) ([]byte, error) {
	var out []byte
	for line := range bytes.Lines(text) {
		if !formerLine.Match(line) {
			out = append(out, line...)
		}
	}
	var w settingsTOML
	if _, err := toml.Decode(string(out), &w); err != nil || w.Owner != "" || w.People.given() {
		return nil, fmt.Errorf("%s: owner and people aren't each on a line of their own, as people = [\"Dalia\"], so they can't be moved: put each on one line, then run ledger migrate again", File)
	}
	var tables bytes.Buffer
	if err := encoder(&tables).Encode(struct {
		People   []namedTOML `toml:"people,omitempty"`
		Contacts []namedTOML `toml:"contacts,omitempty"`
	}{namedOut(persons), namedOut(contacts)}); err != nil {
		return nil, fmt.Errorf("encode %s: %w", File, err)
	}
	if len(out) > 0 && tables.Len() > 0 {
		out = append(withNewline(out), '\n')
	}
	return append(out, tables.Bytes()...), nil
}

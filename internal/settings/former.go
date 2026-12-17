package settings

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// Former is who the settings of a record before format 7 name: its owner,
// whose agreement Claude's calls waited on, and the people beyond them.
type Former struct {
	Owner  string
	People []string
}

// peopleTOML is the people .ledger.toml lists before format 7, by name; from
// format 7, it lists none.
type peopleTOML struct {
	names  []string
	tables bool // a table, as in PeopleFile, which .ledger.toml never holds
}

// UnmarshalTOML reads a list of names, noting any table among them.
func (p *peopleTOML) UnmarshalTOML(v any) error {
	switch list := v.(type) {
	case []map[string]any:
		p.tables = len(list) > 0
		return nil
	case []any:
		for _, item := range list {
			switch item := item.(type) {
			case string:
				p.names = append(p.names, item)
			default:
				p.tables = true
			}
		}
		return nil
	}
	return fmt.Errorf("must be a list, not %v", v)
}

// given reports whether the settings list anyone here.
func (p peopleTOML) given() bool {
	return len(p.names) > 0 || p.tables
}

// former7 are the problems with who the settings of a record before format
// 7 name: anything but names, contacts at all, or an empty name.
func former7(w settingsTOML) []string {
	var problems []string
	if w.People.tables || w.Contacts.given() {
		problems = append(problems, fmt.Sprintf("people and contacts with ids are listed in %s from format %d, and the record is format %d: ledger migrate moves it on", PeopleFile, PeopleFormat, w.Format))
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

// formerLine is a line setting the owner, or people as a list of names on
// the one line, as before format 7: its key, then anything to its end.
var formerLine = regexp.MustCompile(`^[ \t]*(?:owner|people)[ \t]*=[^\n]*\n?$`)

// DropFormer is text, the text of .ledger.toml before format 7, with its
// owner and its people, each on a line of its own, taken out, every other
// line kept as written: the settings of format 7, as its migration makes
// them, PeopleFile listing the people. It refuses settings whose people run
// over more than one line.
func DropFormer(text []byte) ([]byte, error) {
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
	return out, nil
}

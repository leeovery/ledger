package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// PeopleFormat is the format from which the people and the contacts are
// listed in PeopleFile, each an id with a name, and the settings name no
// owner (D49yqu, D5pgvw). Before it, .ledger.toml names an owner and the
// people beyond them, by name.
const PeopleFormat = 7

// PeopleFile lists a project's people and contacts, from format 7, merged
// by union as the log is, so two people joining on one day keep both
// (D6qbqw). It is kept plain where the record is encrypted, so a machine
// with no key can join.
const PeopleFile = record.Dir + "/people.toml"

// Who are the people and the contacts PeopleFile lists.
type Who struct {
	People   []record.Named[record.Person]
	Contacts []record.Named[record.Contact]
}

// namedTOML is a person or a contact as PeopleFile lists them.
type namedTOML struct {
	ID   string `toml:"id"`
	Name string `toml:"name"`
}

// whoTOML is PeopleFile as it is read.
type whoTOML struct {
	People   []namedTOML `toml:"people"`
	Contacts []namedTOML `toml:"contacts"`
}

// ParsePeople reads the people and the contacts from the text of
// PeopleFile, naming every problem it finds: a key it doesn't know, an id
// of the wrong shape or listed twice, and a name that's empty or Claude's.
func ParsePeople(text []byte) (Who, error) {
	var w whoTOML
	meta, err := toml.Decode(string(text), &w)
	if err != nil {
		return Who{}, fmt.Errorf("%s: %w", PeopleFile, err)
	}
	var problems []string
	for _, key := range meta.Undecoded() {
		problems = append(problems, fmt.Sprintf("unknown key %q", key.String()))
	}
	persons, personProblems := named("people", w.People, record.ParsePersonID)
	contacts, contactProblems := named("contacts", w.Contacts, record.ParseContactID)
	problems = slices.Concat(problems, personProblems, contactProblems, twice(persons, contacts))
	if len(problems) > 0 {
		errs := make([]error, len(problems))
		for i, p := range problems {
			errs[i] = fmt.Errorf("%s: %s", PeopleFile, p)
		}
		return Who{}, errors.Join(errs...)
	}
	return Who{People: persons, Contacts: contacts}, nil
}

// EncodePeople is the text of PeopleFile listing w: each person, then each
// contact, one a line with a blank line after it, the last included. Git's
// union merge then keeps both lines of two people added on one day whole,
// and merges a rename beside another change, on two branches, listing each
// id once: the blank lines keep each entry's change a hunk of its own.
func EncodePeople(w Who) []byte {
	var b bytes.Buffer
	writeList(&b, "people", lines(w.People))
	b.WriteString("\n")
	writeList(&b, "contacts", lines(w.Contacts))
	return b.Bytes()
}

// writeList writes the list key, each of items a line of its own with a
// blank line after it.
func writeList(w io.Writer, key string, items []string) {
	_, _ = fmt.Fprintf(w, "%s = [\n", key)
	for _, item := range items {
		_, _ = fmt.Fprintf(w, "%s\n\n", item)
	}
	_, _ = fmt.Fprint(w, "]\n")
}

// lines are list's people or contacts, each as its line in PeopleFile.
func lines[T ~string](list []record.Named[T]) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = line(string(n.ID), n.Name)
	}
	return out
}

// line is one person or contact as PeopleFile lists them: an inline table
// of their id and their name, with a comma after it, as every item has.
func line(id, name string) string {
	return fmt.Sprintf("  { id = %s, name = %s },", quoted(id), quoted(name))
}

// quoted is s as a TOML basic string.
func quoted(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			_, _ = fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// AddPerson is text, the text of PeopleFile, with a person added as the
// last of the people, every other line kept as written.
func AddPerson(text []byte, p record.Named[record.Person]) ([]byte, error) {
	return addLine(text, "people", line(string(p.ID), p.Name))
}

// AddContact is text, the text of PeopleFile, with a contact added as the
// last of the contacts, every other line kept as written.
func AddContact(text []byte, c record.Named[record.Contact]) ([]byte, error) {
	return addLine(text, "contacts", line(string(c.ID), c.Name))
}

// listStart is the line opening the list key, as EncodePeople writes it.
func listStart(key string) *regexp.Regexp {
	return regexp.MustCompile(`^[ \t]*` + key + `[ \t]*=[ \t]*\[[ \t]*(#.*)?$`)
}

// listEnd is the line closing a list, as EncodePeople writes it.
var listEnd = regexp.MustCompile(`^[ \t]*\][ \t]*(#.*)?$`)

// addLine is text with item, and a blank line after it, added before the
// line closing the list key, or with the list added at its end where text
// has none, and read back to check it parses. It refuses a list in a shape
// it can't add a line to.
func addLine(text []byte, key, item string) ([]byte, error) {
	held := record.LineTexts(text)
	start := slices.IndexFunc(held, listStart(key).MatchString)
	if start < 0 {
		var w whoTOML
		if _, err := toml.Decode(string(text), &w); err != nil {
			return nil, fmt.Errorf("%s: %w", PeopleFile, err)
		}
		if (key == "people" && w.People != nil) || (key == "contacts" && w.Contacts != nil) {
			return nil, fmt.Errorf("%s: %s isn't listed one a line, as %s = [ on a line of its own, then each on a line, then ], so nothing can be added to it: write it so, then run the command again", PeopleFile, key, key)
		}
		var out bytes.Buffer
		out.Write(text)
		if len(text) > 0 {
			if text[len(text)-1] != '\n' {
				out.WriteByte('\n')
			}
			out.WriteByte('\n')
		}
		writeList(&out, key, []string{item})
		return checked(out.Bytes())
	}
	end := slices.IndexFunc(held[start+1:], listEnd.MatchString)
	if end < 0 {
		return nil, fmt.Errorf("%s: %s = [ has no ] on a line of its own after it, so nothing can be added to it", PeopleFile, key)
	}
	at := start + 1 + end
	out := slices.Concat(held[:at], []string{item, ""}, held[at:])
	return checked([]byte(strings.Join(out, "\n") + "\n"))
}

// checked is text, once it parses as PeopleFile.
func checked(text []byte) ([]byte, error) {
	if _, err := ParsePeople(text); err != nil {
		return nil, err
	}
	return text, nil
}

// who are the problems with who .ledger.toml names, at its format: before
// format 7, an owner and the people beyond them, by name; from it, no one,
// as PeopleFile lists them.
func who(w settingsTOML) []string {
	if w.Format < PeopleFormat {
		return former7(w)
	}
	var problems []string
	if w.Owner != "" {
		problems = append(problems, fmt.Sprintf("owner is a setting before format %d, and the record is format %d, which names no owner: %s lists the people", PeopleFormat, w.Format, PeopleFile))
	}
	if w.People.given() || w.Contacts.given() {
		problems = append(problems, fmt.Sprintf("people and contacts are listed in %s from format %d, never here", PeopleFile, PeopleFormat))
	}
	return problems
}

// named reads each of list as an id, which parse reads, and a name, as
// record.CheckName judges it, and names every problem with them. An entry
// whose name is a problem is read with none.
func named[T ~string](key string, list []namedTOML, parse func(string) (T, error)) ([]record.Named[T], []string) {
	var problems []string
	var out []record.Named[T]
	for _, t := range list {
		id, err := parse(t.ID)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", key, err))
		}
		name := strings.TrimSpace(t.Name)
		if err := record.CheckName(name); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %s: %v", key, t.ID, err))
			name = ""
		}
		out = append(out, record.Named[T]{ID: id, Name: name})
	}
	return out, problems
}

// twice are the problems of one person or contact listed twice, as a
// union merge of one entry changed on both sides leaves them: an id on two
// lines, and a name both a person's and a contact's. Each names the lines,
// to keep one. An entry whose id or name is a problem of its own is passed over, so
// only that problem is named.
func twice(persons []record.Named[record.Person], contacts []record.Named[record.Contact]) []string {
	all := slices.DeleteFunc(slices.Concat(asStrings(persons), asStrings(contacts)), unread)
	var problems []string
	for i, n := range all {
		if slices.ContainsFunc(all[:i], func(m record.Named[string]) bool { return m.ID == n.ID }) {
			continue
		}
		var names []string
		for _, m := range all[i:] {
			if m.ID == n.ID {
				names = append(names, m.Name)
			}
		}
		if len(names) > 1 {
			problems = append(problems, listedTwice(n.ID, names, "keep the line with the name they go by now"))
		}
	}
	people := record.NewPeople(slices.DeleteFunc(slices.Clone(persons), func(p record.Named[record.Person]) bool { return unread(asString(p)) }), nil)
	for _, c := range contacts {
		if unread(asString(c)) {
			continue
		}
		if shared, ok := errors.AsType[*record.SharedNameError](people.CheckContactName(c.Name)); ok {
			problems = append(problems, listedTwice(shared.Name, append(shared.IDs, string(c.ID)), "keep one line"))
		}
	}
	return problems
}

// unread reports whether n is an entry whose id didn't read, or whose name
// is empty: named reports each as a problem of its own.
func unread(n record.Named[string]) bool { return n.ID == "" || n.Name == "" }

// listedTwice is the problem of what, an id or a name, listed on the lines
// of each of as, and mend, its mend.
func listedTwice(what string, as []string, mend string) string {
	times := "twice"
	if len(as) > 2 {
		times = fmt.Sprintf("%d times", len(as))
	}
	return fmt.Sprintf("%s is listed %s, as %s: %s", what, times, record.AndList(as), mend)
}

// asStrings are list's people or contacts, their ids as strings.
func asStrings[T ~string](list []record.Named[T]) []record.Named[string] {
	out := make([]record.Named[string], len(list))
	for i, n := range list {
		out[i] = asString(n)
	}
	return out
}

// asString is a person or a contact, their id as a string.
func asString[T ~string](n record.Named[T]) record.Named[string] {
	return record.Named[string]{ID: string(n.ID), Name: n.Name}
}

// encoder writes TOML to w as a person writes .ledger.toml by hand: each
// table's keys flush with its header.
func encoder(w io.Writer) *toml.Encoder {
	enc := toml.NewEncoder(w)
	enc.Indent = ""
	return enc
}

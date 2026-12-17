package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// PeopleFormat is the format from which the people and the contacts are
// listed in PeopleFile, each an id with a name, and the settings name no
// owner (D49yqu, D5pgvw). Before it, .ledger.toml names an owner and the
// people beyond them, by name.
const PeopleFormat = 7

// PeopleFile lists a project's people and contacts, from format 7, and its
// services, from format 8, merged by union as the log is, so two people
// joining on one day keep both (D6qbqw). It is kept plain where the record
// is encrypted, so a machine with no key can join.
const PeopleFile = record.PeopleFile

// Who are the people, the contacts and the services PeopleFile lists.
type Who struct {
	People   []record.Named[record.Person]
	Contacts []record.Named[record.Contact]
	Services []record.Named[record.Service]
}

// namedTOML is a contact as PeopleFile lists them.
type namedTOML struct {
	ID   string `toml:"id"`
	Name string `toml:"name"`
}

// personTOML is one of the people as PeopleFile lists them: a contact's
// fields, and the day they left, where they have, as a TOML date, which
// the decoder reads as a time.Time in its own location for dates (D3nyz2).
type personTOML struct {
	ID   string `toml:"id"`
	Name string `toml:"name"`
	Left any    `toml:"left"`
}

// serviceTOML is a service as PeopleFile lists them: a contact's fields,
// and the day it was removed, where it has been, as a person's left is
// read (D3kx4v).
type serviceTOML struct {
	ID      string `toml:"id"`
	Name    string `toml:"name"`
	Removed any    `toml:"removed"`
}

func (p personTOML) plain() namedTOML  { return namedTOML{ID: p.ID, Name: p.Name} }
func (p personTOML) day() any          { return p.Left }
func (s serviceTOML) plain() namedTOML { return namedTOML{ID: s.ID, Name: s.Name} }
func (s serviceTOML) day() any         { return s.Removed }

// datedTOML is a line of PeopleFile that may mark the day its one left the
// project: one of the people's, or a service's.
type datedTOML interface {
	plain() namedTOML
	day() any
}

// marking is how a kind's line in PeopleFile marks the day its one left
// the project, and the words for them: left for one of the people, removed
// for a service (D3nyz2, D3kx4v). A contact's line marks nothing, so it is
// worded as a person's.
type marking struct {
	key  string // the key that marks the day
	when string // what the day is, in words: "they left"
	goes string // who goes by the line's name, in words: "they go"
}

var (
	personMarking  = marking{key: "left", when: "they left", goes: "they go"}
	serviceMarking = marking{key: "removed", when: "it was removed", goes: "it goes"}
)

// whoTOML is PeopleFile as it is read.
type whoTOML struct {
	People   []personTOML  `toml:"people"`
	Contacts []namedTOML   `toml:"contacts"`
	Services []serviceTOML `toml:"services"`
}

// misplacedMarks say why a mark on another kind's line is refused, by its
// key: only the people leave, and only services are removed (D3nyz2,
// D3kx4v).
var misplacedMarks = map[string]string{
	"people.removed":   "only a service is removed, and one of the people leaves, marked left",
	"services.left":    "only the people leave, and a service is removed, marked removed",
	"contacts.left":    "a contact never leaves, nor is removed",
	"contacts.removed": "a contact never leaves, nor is removed",
}

// tomlDate is the name of the location the TOML decoder gives a time.Time
// read from a date alone, such as 2026-12-17, with no time of day.
const tomlDate = "date-local"

// ParsePeople reads the people, the contacts and the services from the
// text of PeopleFile, naming every problem it finds: a key it doesn't know,
// a contact's left or removed, a service's left and a person's removed
// among them, as only people leave and only services are removed; an id of
// the wrong shape or listed twice; a name that's empty or Claude's; and a
// left or a removed that isn't a date.
func ParsePeople(text []byte) (Who, error) {
	var w whoTOML
	meta, err := toml.Decode(string(text), &w)
	if err != nil {
		return Who{}, fmt.Errorf("%s: %w", PeopleFile, err)
	}
	var problems []string
	for _, key := range meta.Undecoded() {
		problem := fmt.Sprintf("unknown key %q", key.String())
		if why, ok := misplacedMarks[key.String()]; ok {
			problem += ": " + why
		}
		problems = append(problems, problem)
	}
	persons, personProblems := datedNamed("people", personMarking, w.People, record.ParsePersonID)
	contacts, contactProblems := named("contacts", w.Contacts, record.ParseContactID)
	services, serviceProblems := datedNamed("services", serviceMarking, w.Services, record.ParseServiceID)
	problems = slices.Concat(problems, personProblems, contactProblems, serviceProblems, twice(persons, contacts, services))
	if len(problems) > 0 {
		errs := make([]error, len(problems))
		for i, p := range problems {
			errs[i] = fmt.Errorf("%s: %s", PeopleFile, p)
		}
		return Who{}, errors.Join(errs...)
	}
	return Who{People: persons, Contacts: contacts, Services: services}, nil
}

// datedNamed reads list, the lines listed under key, as named reads them,
// and the day each marks as m says, as dayOn reads it.
func datedNamed[L datedTOML, T ~string](key string, m marking, list []L, parse func(string) (T, error)) ([]record.Named[T], []string) {
	plain := make([]namedTOML, len(list))
	for i, l := range list {
		plain[i] = l.plain()
	}
	out, problems := named(key, plain, parse)
	for i, l := range list {
		var err error
		if out[i].Left, err = m.dayOn(l.day()); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %s: %v", key, plain[i].ID, err))
		}
	}
	return out, problems
}

// dayOn reads day, as a line gives it under m's key, as the day it marks:
// the day one of the people left, or a service was removed; "" where it
// gives none. It refuses anything but a TOML date, and words text in its
// quotes, which a date never has.
func (m marking) dayOn(day any) (record.Date, error) {
	if day == nil {
		return "", nil
	}
	if t, ok := day.(time.Time); ok && t.Location().String() == tomlDate {
		return record.DateOf(t), nil
	}
	given := fmt.Sprint(day)
	if text, ok := day.(string); ok {
		given = strconv.Quote(text)
	}
	return "", fmt.Errorf("%s is %s, and is the day %s, as a date, with no quotes, such as %s = 2026-12-17", m.key, given, m.when, m.key)
}

// EncodePeople is the text of PeopleFile listing w: each person, then each
// contact, then each service, one a line with a blank line after it, the
// last included. Git's union merge then keeps both lines of two people
// added on one day whole, and merges a rename beside another change, on two
// branches, listing each id once: the blank lines keep each entry's change
// a hunk of its own.
func EncodePeople(w Who) []byte {
	b := bytes.NewBuffer(EncodeFormat7People(w))
	b.WriteString("\n")
	writeList(b, servicesKey, lines(w.Services, serviceMarking.key))
	return b.Bytes()
}

// EncodeFormat7People is the text of PeopleFile listing w as format 7 lists
// them, as its migration writes it: each person, then each contact, as
// EncodePeople writes them, and no services, which format 8 brings.
func EncodeFormat7People(w Who) []byte {
	var b bytes.Buffer
	writeList(&b, "people", lines(w.People, personMarking.key))
	b.WriteString("\n")
	writeList(&b, "contacts", lines(w.Contacts, ""))
	return b.Bytes()
}

// servicesKey is the key of the services' list in PeopleFile.
const servicesKey = "services"

// WithServices is text, the text of PeopleFile at format 7, with an empty
// list of services after the rest, as EncodePeople writes one, and every
// other line kept as written: as the migration to format 8 makes it.
func WithServices(text []byte) []byte {
	out := slices.Clone(text)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	b := bytes.NewBuffer(append(out, '\n'))
	writeList(b, servicesKey, nil)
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

// lines are list's people, contacts or services, each as its line in
// PeopleFile, the day one left marked under mark: "" for contacts, which
// never leave.
func lines[T ~string](list []record.Named[T], mark string) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = line(string(n.ID), n.Name, mark, n.Left)
	}
	return out
}

// line is one person, contact or service as PeopleFile lists them: an
// inline table of their id, their name, and the day they left, a date
// under mark, where they have, with a comma after it, as every item has.
func line(id, name, mark string, left record.Date) string {
	if left == "" {
		return fmt.Sprintf("  { id = %s, name = %s },", quoted(id), quoted(name))
	}
	return fmt.Sprintf("  { id = %s, name = %s, %s = %s },", quoted(id), quoted(name), mark, left)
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
// last of the people, the whole file written as EncodePeople writes it.
// A union merge sets two lines added on two branches together; each write
// gives back the blank line between them.
func AddPerson(text []byte, p record.Named[record.Person]) ([]byte, error) {
	return rewrite(text, func(w *Who) { w.People = append(w.People, p) })
}

// AddContact is text, the text of PeopleFile, with a contact added as the
// last of the contacts, the whole file written as EncodePeople writes it.
func AddContact(text []byte, c record.Named[record.Contact]) ([]byte, error) {
	return rewrite(text, func(w *Who) { w.Contacts = append(w.Contacts, c) })
}

// AddService is text, the text of PeopleFile, with a service added as the
// last of the services, the whole file written as EncodePeople writes it
// (D7nsx4).
func AddService(text []byte, s record.Named[record.Service]) ([]byte, error) {
	return rewrite(text, func(w *Who) { w.Services = append(w.Services, s) })
}

// MarkRemoved is text, the text of PeopleFile, with the line of the
// service with id marked removed on day, the whole file written as
// EncodePeople writes it. The line stays, as a person's does once they
// leave: a line taken out comes back in a merge by union (D3kx4v). It
// refuses an id no service has.
func MarkRemoved(text []byte, id record.Service, day record.Date) ([]byte, error) {
	return markService(text, id, day)
}

// BringBack is text, the text of PeopleFile, with the line of the removed
// service with id no longer marked removed, the whole file written as
// EncodePeople writes it, as ledger service add brings it back (D3kx4v). It
// refuses an id no service has.
func BringBack(text []byte, id record.Service) ([]byte, error) {
	return markService(text, id, "")
}

// markService is text, the text of PeopleFile, with the line of the service
// with id marked removed on day, or with no mark where day is "".
func markService(text []byte, id record.Service, day record.Date) ([]byte, error) {
	var listed bool
	out, err := rewrite(text, func(w *Who) {
		for i, s := range w.Services {
			if s.ID == id {
				w.Services[i].Left, listed = day, true
			}
		}
	})
	if err == nil && !listed {
		return nil, fmt.Errorf("%s lists no service as %s", PeopleFile, id)
	}
	return out, err
}

// MarkLeft is text, the text of PeopleFile, with the line of the person
// with id marked as having left on day, the whole file written as
// EncodePeople writes it (D3nyz2). It refuses an id none of the people has.
func MarkLeft(text []byte, id record.Person, day record.Date) ([]byte, error) {
	var listed bool
	out, err := rewrite(text, func(w *Who) {
		for i, p := range w.People {
			if p.ID == id {
				w.People[i].Left, listed = day, true
			}
		}
	})
	if err == nil && !listed {
		return nil, fmt.Errorf("%s lists no one of the people as %s", PeopleFile, id)
	}
	return out, err
}

// rewrite is text, the text of PeopleFile, read, changed by change, and
// written whole as EncodePeople writes it, once it reads back.
func rewrite(text []byte, change func(*Who)) ([]byte, error) {
	w, err := ParsePeople(text)
	if err != nil {
		return nil, err
	}
	change(&w)
	out := EncodePeople(w)
	if _, err := ParsePeople(out); err != nil {
		return nil, err
	}
	return out, nil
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

// twice are the problems of one person, contact or service listed twice, as
// a union merge of one entry changed on both sides leaves them: an id on two
// lines, and a name two kinds share, or two services, as sharedNames finds
// them. Each names the lines, to keep one. An entry whose id or name is a
// problem of its own is passed over, so only that problem is named.
func twice(persons []record.Named[record.Person], contacts []record.Named[record.Contact], services []record.Named[record.Service]) []string {
	problems := slices.Concat(
		idsTwice(asStrings(persons), personMarking),
		idsTwice(asStrings(contacts), personMarking),
		idsTwice(asStrings(services), serviceMarking),
	)
	return append(problems, sharedNames(readable(persons), readable(contacts), readable(services))...)
}

// idsTwice are the problems of an id on two lines or more of list, one
// kind's, each mended as m words it, passing over those unread.
func idsTwice(list []record.Named[string], m marking) []string {
	all := slices.DeleteFunc(list, unread)
	var problems []string
	for i, n := range all {
		if slices.ContainsFunc(all[:i], func(o record.Named[string]) bool { return o.ID == n.ID }) {
			continue
		}
		var names []string
		var left record.Date
		for _, o := range all[i:] {
			if o.ID == n.ID {
				names = append(names, o.Name)
				left = earlier(left, o.Left)
			}
		}
		if len(names) > 1 {
			problems = append(problems, listedTwice(n.ID, names, m.keepOne(left)))
		}
	}
	return problems
}

// sharedNames are the problems of a name listed twice: a contact's that one
// of the people goes by, a service's that one of the people or a contact
// goes by, and one two services go by (D5pgvw, D7nsx4). One service listed
// twice under one name is no such problem: twice names it as an id listed
// twice.
func sharedNames(persons []record.Named[record.Person], contacts []record.Named[record.Contact], services []record.Named[record.Service]) []string {
	var problems []string
	people := record.NewPeople(persons, nil)
	for _, c := range contacts {
		problems = appendShared(problems, people.CheckContactName(c.Name), string(c.ID))
	}
	people = record.NewPeople(persons, contacts)
	for i, s := range services {
		others := slices.DeleteFunc(slices.Clone(services[:i]), func(o record.Named[record.Service]) bool { return o.ID == s.ID })
		problems = appendShared(problems, people.WithServices(others).CheckServiceName(s.Name), string(s.ID))
	}
	return problems
}

// appendShared is problems with the name listed twice that err, a check of
// the name of the one with id, finds, where it finds one.
func appendShared(problems []string, err error, id string) []string {
	if shared, ok := errors.AsType[*record.SharedNameError](err); ok {
		return append(problems, listedTwice(shared.Name, append(shared.IDs, id), "keep one line"))
	}
	return problems
}

// readable are those of list whose id and name read, as named reads them.
func readable[T ~string](list []record.Named[T]) []record.Named[T] {
	return slices.DeleteFunc(slices.Clone(list), func(n record.Named[T]) bool { return unread(asString(n)) })
}

// earlier is the earlier of two days someone left, either "" where they
// hadn't.
func earlier(a, b record.Date) record.Date {
	switch {
	case a == "":
		return b
	case b == "" || a < b: // dates written as 2026-12-17 sort as the days do
		return a
	}
	return b
}

// keepOne is the mend of one listed twice, their lines marked as m says:
// one line kept, with the name they go by now; and where either line marks
// the day they left, left, the earlier day, kept too, so the merge that
// listed them twice never undoes a leaving or a removal (D3nyz2, D3kx4v).
func (m marking) keepOne(left record.Date) string {
	if left == "" {
		return "keep the line with the name " + m.goes + " by now"
	}
	return fmt.Sprintf("keep one line, with the name %s by now and %s = %s, the earlier day %s", m.goes, m.key, left, m.when)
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
	return record.Named[string]{ID: string(n.ID), Name: n.Name, Left: n.Left}
}

// encoder writes TOML to w as a person writes .ledger.toml by hand: each
// table's keys flush with its header.
func encoder(w io.Writer) *toml.Encoder {
	enc := toml.NewEncoder(w)
	enc.Indent = ""
	return enc
}

package migrate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// toFormat7 is the migration to format 7, which brings people by id, with
// no owner, and contacts (D2pdsm, D49yqu, D5pgvw, D9rhpz). It gives the
// owner a person's id, and each of the people listed beyond them a
// contact's id, each made from their name, so every machine makes the same;
// lists them in the settings as the one person and the contacts; and
// rewrites every line of the log naming them to name them by id, each entry
// by a contact the former owner's, from them, each question for a contact
// the former owner's, asking them, each of Claude's entries with the former
// owner, and each question for no one the former owner's. It adds no
// machine's person: the first session after it onboards whoever is at the
// keyboard (D3hvyr). Knowing the owner lives only here.
func toFormat7() Migration {
	return Migration{
		To: 7,
		Brings: "people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, " +
			"and each of Claude's calls waits on the person whose session made it; and contacts, outside Ledger, whom a question asks, or whose word an entry records",
		Reads: []Part{Log, Settings},
		Apply: applyFormat7,
	}
}

func applyFormat7(in Texts) (Change, error) {
	s, err := settings.Parse(in[settings.File])
	if err != nil {
		return Change{}, err
	}
	m := newPeopleMove(s.Former)
	log, n, err := m.log(in[record.LogPath])
	if err != nil {
		return Change{}, err
	}
	text, err := settings.MovePeople(in[settings.File], []record.Named[record.Person]{m.owner}, m.contacts)
	if err != nil {
		return Change{}, err
	}
	return Change{Write: Texts{record.LogPath: log, settings.File: text}, Did: m.did(n)}, nil
}

// peopleMove is who the migration to format 7 names by id: the former owner,
// as a person, and the people beyond them, as contacts.
type peopleMove struct {
	owner    record.Named[record.Person]
	contacts []record.Named[record.Contact]
}

// newPeopleMove gives the owner a person's id, and each of the people
// beyond them a contact's, each made from their name, each once, in the
// order listed. Claude, and the owner listed among the people, are no
// contact.
func newPeopleMove(former settings.Former) peopleMove {
	m := peopleMove{owner: record.Named[record.Person]{ID: record.PersonFromName(former.Owner), Name: former.Owner}}
	for _, name := range former.People {
		if name == former.Owner || record.Person(name) == record.Claude || m.contact(name) != "" {
			continue
		}
		m.contacts = append(m.contacts, record.Named[record.Contact]{ID: record.ContactFromName(name), Name: name})
	}
	return m
}

// contact is the id of the contact named name, or "" where none is.
func (m peopleMove) contact(name string) record.Contact {
	if i := slices.IndexFunc(m.contacts, func(c record.Named[record.Contact]) bool { return c.Name == name }); i >= 0 {
		return m.contacts[i].ID
	}
	return ""
}

// person is who name is: the former owner's id, Claude, or as written, as
// for someone taken out of the people before (D90).
func (m peopleMove) person(name record.Person) record.Person {
	if string(name) == m.owner.Name {
		return m.owner.ID
	}
	return name
}

// counts are how many lines of the log the migration rewrote, and took
// out.
type counts struct {
	rewritten, gone int
}

// log is the log's text with each line naming the people rewritten, and how
// many it rewrote and took out. A line it doesn't change keeps its bytes; an
// agree left naming nothing, as each decision it named became its own
// author's, goes.
func (m peopleMove) log(text []byte) ([]byte, counts, error) {
	ks := record.DefaultKinds()
	byOf := make(map[record.ID]record.Person)
	var out []byte
	var n counts
	for i, raw := range record.LineTexts(text) {
		if strings.TrimSpace(raw) == "" {
			out = append(out, raw+"\n"...)
			continue
		}
		e, err := record.ParseLine([]byte(raw), ks)
		if err != nil {
			return nil, counts{}, fmt.Errorf("%s:%d: %w", record.LogPath, i+1, err)
		}
		after, keep := m.entry(e, byOf)
		if e.Type == record.TypeDecision {
			byOf[after.ID] = after.By
		}
		if !keep {
			n.gone++
			continue
		}
		line, err := m.line(raw, e, after)
		if err != nil {
			return nil, counts{}, err
		}
		if line != raw {
			n.rewritten++
		}
		out = append(out, line+"\n"...)
	}
	return out, n, nil
}

// line is raw, e's line, as it reads once e becomes after: its bytes where
// nothing changed.
func (m peopleMove) line(raw string, e, after record.Entry) (string, error) {
	before, err := record.Encode(e)
	if err != nil {
		return "", err
	}
	now, err := record.Encode(after)
	if err != nil {
		return "", err
	}
	if string(now) == string(before) {
		return raw, nil
	}
	return string(now), nil
}

// entry is e naming its people by id, and whether it stays: an agree whose
// every decision became its own author's goes. byOf holds the author of
// each decision before it, by id, as rewritten.
func (m peopleMove) entry(e record.Entry, byOf map[record.ID]record.Person) (record.Entry, bool) {
	if c := m.contact(string(e.By)); c != "" {
		e.By, e.From = m.owner.ID, c
	}
	e.By = m.person(e.By)
	if c := m.contact(string(e.For)); c != "" {
		e.For, e.Ask = m.owner.ID, c
	}
	e.For = m.person(e.For)
	if e.Type == record.TypeQuestion && e.For == "" {
		e.For = m.owner.ID
	}
	if e.By == record.Claude {
		e.With = m.owner.ID
	}
	var agreed []record.Person
	for _, a := range e.Agreed {
		if who := m.person(a); who != e.By && m.contact(string(a)) == "" {
			agreed = append(agreed, who)
		}
	}
	e.Agreed = agreed
	if e.Type != record.TypeAgree {
		return e, true
	}
	e.IDs = slices.DeleteFunc(e.IDs, func(id record.ID) bool { return byOf[id] == e.By })
	return e, len(e.IDs) > 0
}

// did says what the migration did.
func (m peopleMove) did(n counts) string {
	did := fmt.Sprintf("gave %s the person's id %s", m.owner.Name, m.owner.ID)
	if len(m.contacts) > 0 {
		named := make([]string, len(m.contacts))
		for i, c := range m.contacts {
			named[i] = fmt.Sprintf("%s %s", c.Name, c.ID)
		}
		did += ", and made each of the people beyond them a contact: " + record.AndList(named)
	}
	did += fmt.Sprintf("; rewrote %s of the log to name them by id", lineCount(n.rewritten))
	if n.gone > 0 {
		did += fmt.Sprintf(", and took out %s agreeing only decisions now their agreer's own", lineCount(n.gone))
	}
	return did + "; next, each person joins at their first session after this, as the summary says, as no machine knows its person yet"
}

// lineCount words a number of lines: "1 line", "3 lines".
func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

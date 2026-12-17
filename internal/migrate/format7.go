package migrate

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// toFormat7 is the migration to format 7, which brings people by id, with
// no owner, and contacts (D2pdsm, D49yqu, D5pgvw, D9rhpz). It gives the
// owner a person's id, and each of the people listed beyond them, and each
// other name the log uses, a contact's id, each made from their name, so
// every machine makes the same (D90). It lists them in the people file, as
// the one person and the contacts, merged by union, as its line in the
// record's attributes says, and kept plain where the record is encrypted
// (D6qbqw); takes the owner and the people out of the settings; renames an
// access file named for the owner to their id; and rewrites every line of
// the log naming them to name them by id, each entry by a contact the
// former owner's, from them, each question for a contact the former
// owner's, asking them, each of Claude's entries with the former owner, and
// each question for no one the former owner's. It adds no machine's person:
// the first session after it onboards whoever is at the keyboard (D3hvyr).
// Knowing the owner lives only here.
func toFormat7() Migration {
	return Migration{
		To: 7,
		Brings: "people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, " +
			"and each of Claude's calls waits on the person whose session made it; and contacts, outside Ledger, whom a question asks, or whose word an entry records",
		Reads: []Part{Log, Settings, Access},
		Files: []string{attributes.File, settings.PeopleFile},
		Apply: applyFormat7,
	}
}

func applyFormat7(in Texts) (Change, error) {
	s, err := settings.Parse(in[settings.File])
	if err != nil {
		return Change{}, err
	}
	used, err := namesIn(in[record.LogPath])
	if err != nil {
		return Change{}, err
	}
	m := newPeopleMove(s.Former, used)
	log, n, err := m.log(in[record.LogPath])
	if err != nil {
		return Change{}, err
	}
	text, err := settings.DropFormer(in[settings.File])
	if err != nil {
		return Change{}, err
	}
	c := Change{
		Write: Texts{
			record.LogPath:      log,
			settings.File:       text,
			settings.PeopleFile: settings.EncodePeople(settings.Who{People: []record.Named[record.Person]{m.owner}, Contacts: m.contacts}),
			attributes.File:     peopleAttributes(in[attributes.File]),
		},
		Move: m.ownersAccess(in),
	}
	c.Did = m.did(n, c.Move)
	return c, nil
}

// peopleAttributes are the record's attributes with the people file's union
// line, and, where they send the record through the filter, the line that
// keeps the people file plain.
func peopleAttributes(text []byte) []byte {
	out := attributes.With(text, attributes.Union())
	if bytes.Contains(text, filter.Attributes()[:bytes.IndexByte(filter.Attributes(), '\n')]) {
		out = attributes.With(out, filter.Attributes())
	}
	return out
}

// ownersAccess moves the former owner's access file to their id, as a
// person's access file is named by their id, where no file has that name
// already: the only access file, else the one named for them, matched
// without case. It reads nothing of the machine it runs on, such as its
// keys, so it moves the same file everywhere; an owner's file it leaves,
// named for a key, join renames once the owner joins holding that key.
func (m peopleMove) ownersAccess(in Texts) map[string]string {
	to := path.Join(access.Dir, string(m.owner.ID))
	if _, there := in[to]; there {
		return nil
	}
	files := slices.Sorted(func(yield func(string) bool) {
		for f := range maps.Keys(in) {
			if path.Dir(f) == access.Dir && !yield(f) {
				return
			}
		}
	})
	if len(files) == 1 {
		return map[string]string{files[0]: to}
	}
	for _, f := range files {
		if strings.EqualFold(path.Base(f), m.owner.Name) {
			return map[string]string{f: to}
		}
	}
	return nil
}

// namesIn are the names the log's entries use, in by, for and agreed, in
// the order the log first uses each.
func namesIn(log []byte) ([]string, error) {
	var names []string
	add := func(name string) {
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for i, raw := range record.LineTexts(log) {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		e, err := record.ParseLine([]byte(raw), record.DefaultKinds())
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", record.LogPath, i+1, err)
		}
		add(string(e.By))
		add(string(e.For))
		for _, a := range e.Agreed {
			add(string(a))
		}
	}
	return names, nil
}

// peopleMove is who the migration to format 7 names by id: the former owner,
// as a person, and the people beyond them, as contacts.
type peopleMove struct {
	owner    record.Named[record.Person]
	contacts []record.Named[record.Contact]
}

// newPeopleMove gives the owner a person's id, and each of the people
// beyond them, then each other name the log uses, a contact's, each made
// from their name, each once, in the order listed, then used. Claude, and
// the owner, are no contact.
func newPeopleMove(former settings.Former, used []string) peopleMove {
	m := peopleMove{owner: record.Named[record.Person]{ID: record.PersonFromName(former.Owner), Name: former.Owner}}
	for _, name := range slices.Concat(former.People, used) {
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

// person is who name is: the former owner's id, or Claude, as every other
// name the log uses is a contact's.
func (m peopleMove) person(name record.Person) record.Person {
	if string(name) == m.owner.Name {
		return m.owner.ID
	}
	return name
}

// counts are how many lines of the log the migration rewrote, and took
// out, and the agreements it dropped, each a contact's, worded.
type counts struct {
	rewritten, gone int
	dropped         []string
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
		after, keep, dropped := m.entry(e, byOf)
		n.dropped = append(n.dropped, dropped...)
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

// entry is e naming its people by id, whether it stays, and the agreements
// it dropped, each worded: an agree whose every decision became its own
// author's goes, and so does each agreement e records of a contact, as only
// a person agrees. byOf holds the author of each decision before it, by
// id, as rewritten.
func (m peopleMove) entry(e record.Entry, byOf map[record.ID]record.Person) (record.Entry, bool, []string) {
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
	var dropped []string
	for _, a := range e.Agreed {
		switch who := m.person(a); {
		case m.contact(string(a)) != "":
			dropped = append(dropped, fmt.Sprintf("%s on %s", a, e.ID))
		case who != e.By:
			agreed = append(agreed, who)
		}
	}
	e.Agreed = agreed
	if e.Type != record.TypeAgree {
		return e, true, dropped
	}
	e.IDs = slices.DeleteFunc(e.IDs, func(id record.ID) bool { return byOf[id] == e.By })
	return e, len(e.IDs) > 0, dropped
}

// did says what the migration did, of the log's lines counted, and of the
// access files moved, the owner's alone.
func (m peopleMove) did(n counts, moved map[string]string) string {
	var did strings.Builder
	fmt.Fprintf(&did, "gave %s the person's id %s, in %s", m.owner.Name, m.owner.ID, settings.PeopleFile)
	if len(m.contacts) > 0 {
		named := make([]string, len(m.contacts))
		for i, c := range m.contacts {
			named[i] = fmt.Sprintf("%s %s", c.Name, c.ID)
		}
		did.WriteString(", and made each of the people beyond them, and each other name the log uses, a contact: " + record.AndList(named))
	}
	for _, from := range slices.Sorted(maps.Keys(moved)) {
		fmt.Fprintf(&did, "; renamed %s to %s", from, moved[from])
	}
	fmt.Fprintf(&did, "; rewrote %s of the log to name them by id", lineCount(n.rewritten))
	if n.gone > 0 {
		fmt.Fprintf(&did, ", and took out %s agreeing only decisions now their agreer's own", lineCount(n.gone))
	}
	if len(n.dropped) > 0 {
		fmt.Fprintf(&did, "; dropped each contact's agreement, as only a person agrees: %s", record.AndList(n.dropped))
	}
	return did.String() + "; next, each person joins at their first session after this, as the summary says, as no machine knows its person yet"
}

// lineCount words a number of lines: "1 line", "3 lines".
func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

package migrate

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// toFormat7 is the migration to format 7, which brings people by id, with no
// owner, and contacts (D2pdsm, D49yqu, D5pgvw, D9rhpz); and session files by
// year, month and person, which the record names, with its specs, instead
// of giving their paths (D2ye9r, D2raru). It gives the owner a
// person's id, and each of the people listed beyond them, and each other
// name the log uses, a contact's id, each made from their name, so every
// machine makes the same (D90). It lists them in the people file, as the one
// person and the contacts, merged by union, as its line in the record's
// attributes says, and kept plain where the record is encrypted (D6qbqw);
// takes the owner and the people out of the settings; renames the owner's
// access file to their id, refusing any other; and rewrites every line of
// the log naming them to name them by id, each entry by a contact the former
// owner's, from them, each question for a contact the former owner's, asking
// them, each of Claude's entries with the former owner, and each question
// for no one the former owner's. It rewrites each said and cites naming a
// session file's heading by its path into its section, by its day, the
// former owner, whose session files they all were, and its heading; each
// spec's path in evidence into specs, by its name; and each session file's
// path in evidence into the path it moves to. It moves each session file
// into the layout, under the former owner's id, and names each other file
// under sessions/, to be moved out by hand. It adds no
// machine's person: the first session after it onboards whoever is at the
// keyboard (D3hvyr). Knowing the owner, and the paths before format 7,
// lives only here.
func toFormat7() Migration {
	return Migration{
		To: 7,
		Brings: "people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, " +
			"and each of Claude's calls waits on the person whose session made it; contacts, outside Ledger, whom a question asks, or whose word an entry records; " +
			"and a session file for each person each day, at sessions/<year>/<month>/<day>-<person id>.md, a said naming its heading, and specs named in specs by name",
		Reads: []Part{Log, Settings, Access, Sessions},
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
	m.sessions = m.sessionMoves(in)
	log, n, err := m.log(in[record.LogPath])
	if err != nil {
		return Change{}, err
	}
	text, err := settings.DropFormer(in[settings.File])
	if err != nil {
		return Change{}, err
	}
	moved, err := m.ownersAccess(in)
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
		Move: make(map[string]string),
	}
	maps.Copy(c.Move, moved)
	maps.Copy(c.Move, m.sessions)
	c.Did = m.did(n, moved, leftUnder(in))
	return c, nil
}

// daySession is a session file as the layout before format 7 named it, by
// its day alone: .ledger/sessions/<YYYY-MM-DD>.md.
var daySession = regexp.MustCompile(`^` + regexp.QuoteMeta(project.SessionsDir) + `/(\d{4}-\d{2}-\d{2})\.md$`)

// daySaid is a said or cites naming a session file's heading by its path,
// as before format 7: sessions/<YYYY-MM-DD>.md#<slug>.
var daySaid = regexp.MustCompile(`^` + record.SessionsDir + `/(\d{4}-\d{2}-\d{2})\.md#(` + markdown.SlugPattern + `)$`)

// dayOf is the day of the session file at f, as the layout before format 7
// named it, and whether f is one.
func dayOf(f string) (record.Date, bool) {
	m := daySession.FindStringSubmatch(f)
	if m == nil {
		return "", false
	}
	day, err := record.ParseDate(m[1])
	return day, err == nil
}

// sessionMoves are where each session file in, the texts the migration was
// handed, moves to: the layout by year, month and person, under the former
// owner's id, as they wrote them all (D2ye9r). Each is keyed by its path
// before, so every machine moves each file alike.
func (m peopleMove) sessionMoves(in Texts) map[string]string {
	moves := make(map[string]string)
	for f := range in {
		if day, ok := dayOf(f); ok {
			moves[f] = project.SessionFile(record.Session{Day: day, Person: m.owner.ID})
		}
	}
	return moves
}

// leftUnder are the files under sessions/ in, the texts the migration was
// handed, that are no session file, which it leaves where they are, in
// order: only session files may lie there from format 7.
func leftUnder(in Texts) []string {
	var left []string
	for f := range in {
		if _, ok := dayOf(f); !ok && strings.HasPrefix(f, project.SessionsDir+"/") {
			left = append(left, f)
		}
	}
	slices.Sort(left)
	return left
}

// movedSession is the day of the session file ev, an evidence path from
// .ledger/, names, as the layout before format 7 named it, and whether it
// names one.
func movedSession(ev string) (record.Date, bool) {
	root, inRepo := record.EvidencePath(ev)
	if !inRepo {
		return "", false
	}
	return dayOf(root)
}

// movedEvidence is ev, an evidence path from .ledger/, naming a session file
// as the layout before format 7 named it, as the path the migration moves
// it to, whether or not the file is there still; any other path as it is.
func (m peopleMove) movedEvidence(ev string) string {
	day, ok := movedSession(ev)
	if !ok {
		return ev
	}
	return strings.TrimPrefix(project.SessionFile(record.Session{Day: day, Person: m.owner.ID}), project.Dir+"/")
}

// dayPlace is the day and the heading of the session file's section p, a
// said or cites, named by its path before format 7, and whether it names
// one.
func dayPlace(p record.Place) (record.Date, string, bool) {
	match := daySaid.FindStringSubmatch(p.Frozen)
	if match == nil {
		return "", "", false
	}
	day, err := record.ParseDate(match[1])
	return day, match[2], err == nil
}

// place is p, a said or cites, naming the session file's section it named
// by its path before format 7: its day, the former owner, and its heading
// (D9rhpz). Any other place is as it is.
func (m peopleMove) place(p record.Place) record.Place {
	day, heading, ok := dayPlace(p)
	if !ok {
		return p
	}
	return record.SectionAt(record.Session{Day: day, Person: m.owner.ID}, heading)
}

// specsOutOf are evidence, each path naming a spec, live or built, taken
// out, and specs, with the name of each such spec added, each once, in the
// order given (D2raru).
func specsOutOf(evidence []string, specs []record.SpecName) ([]string, []record.SpecName) {
	var kept []string
	named := slices.Clone(specs)
	for _, ev := range evidence {
		name, ok := record.SpecNameOf(ev)
		switch {
		case !ok:
			kept = append(kept, ev)
		case !slices.Contains(named, name):
			named = append(named, name)
		}
	}
	return kept, named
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

// ownersAccess moves the former owner's access file to their id, as every
// access file is named by its person's id from format 7 (D34w9t): the only
// access file, else the one named by their id, or for them, matched without
// case. It reads nothing of the machine it runs on, such as its keys, so it
// moves the same file everywhere. It refuses, before anything changes, every
// other access file, as the owner is the one person the migration names,
// and none can be named for anyone else.
func (m peopleMove) ownersAccess(in Texts) (map[string]string, error) {
	to := access.Path(m.owner.ID)
	files := slices.Sorted(func(yield func(string) bool) {
		for f := range maps.Keys(in) {
			if path.Dir(f) == access.Dir && !yield(f) {
				return
			}
		}
	})
	owners := m.ownersAmong(files, to)
	others := slices.DeleteFunc(files, func(f string) bool { return f == owners })
	switch {
	case len(others) > 0:
		return nil, &othersAccessError{owner: m.owner.Name, files: others, found: owners != ""}
	case owners == "" || owners == to:
		return nil, nil
	}
	return map[string]string{owners: to}, nil
}

// ownersAmong is which of files, the access files, is the former owner's:
// the only one, else the one at to, their id's path, else the one named for
// them, matched without case; "" where none is, or two are named for them.
func (m peopleMove) ownersAmong(files []string, to string) string {
	switch {
	case len(files) == 1:
		return files[0]
	case slices.Contains(files, to):
		return to
	}
	named := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !strings.EqualFold(path.Base(f), m.owner.Name) })
	if len(named) != 1 {
		return ""
	}
	return named[0]
}

// othersAccessError is the access files the migration to format 7 refuses:
// each but the owner's, as from format 7 an access file is named by its
// person's id, and the owner is the one person the migration names. Where
// the owner's isn't found among several, it is all of them.
type othersAccessError struct {
	owner string
	files []string
	found bool // whether the owner's was found, and isn't among files
}

func (e *othersAccessError) Error() string {
	why := fmt.Sprintf("from format 7 each access file is named by its person's id, and %s, the owner, is the one person the migration names, "+
		"whose access file is the only one, or the one named for them", e.owner)
	if !e.found {
		return fmt.Sprintf("%s; none of %s is named for %s, so which is theirs can't be told", why, record.AndList(e.files), e.owner)
	}
	return fmt.Sprintf("%s; it can't name %s", why, record.AndList(e.files))
}

// Fix is how to mend it by hand: take out each but the owner's, naming
// theirs for them where it isn't, then migrate, and commit it together.
func (e *othersAccessError) Fix() string {
	then := "then run ledger migrate again, and commit it all together; once migrated, whoever each gave access joins with ledger join, for someone with access to grant them"
	if !e.found {
		return fmt.Sprintf("where one is %s's, rename it to %s/%s with git mv, and take out each other with git rm; %s", e.owner, access.Dir, e.owner, then)
	}
	return fmt.Sprintf("take each out with git rm %s, %s", strings.Join(e.files, " "), then)
}

// namesIn are the names the log's entries use, in by, for and agreed, as
// byName tells a name, in the order the log first uses each.
func namesIn(log []byte) ([]string, error) {
	var names []string
	add := func(who record.Person) {
		if byName(who) && !slices.Contains(names, string(who)) {
			names = append(names, string(who))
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
		add(e.By)
		add(e.For)
		for _, a := range e.Agreed {
			add(a)
		}
	}
	return names, nil
}

// peopleMove is who the migration to format 7 names by id: the former owner,
// as a person, under whom it places every session file, and the people
// beyond them, as contacts.
type peopleMove struct {
	owner    record.Named[record.Person]
	contacts []record.Named[record.Contact]
	sessions map[string]string // where each session file moves to, by its path before, each from the repository's root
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

// entry is e as format 7 writes it: each part only a log before format 7
// writes, as oldParts lists them, rewritten; whether it stays; and the
// agreements it dropped, each worded. An agree whose every decision became
// its own author's goes. byOf holds the author of each decision before it,
// by id, as rewritten. An entry with no such part is as it is.
func (m peopleMove) entry(e record.Entry, byOf map[record.ID]record.Person) (record.Entry, bool, []string) {
	if !BeforeFormat7(e) {
		return e, true, nil
	}
	var dropped []string
	for _, part := range oldParts {
		if part.in(e) {
			var gone []string
			e, gone = part.rewrite(m, e)
			dropped = append(dropped, gone...)
		}
	}
	if e.Type != record.TypeAgree {
		return e, true, dropped
	}
	e.IDs = slices.DeleteFunc(slices.Clone(e.IDs), func(id record.ID) bool { return byOf[id] == e.By })
	return e, len(e.IDs) > 0, dropped
}

// BeforeFormat7 reports whether e is written as only a log before format 7
// writes an entry: it holds a part the migration to format 7 rewrites, as
// oldParts lists them. Format 7 writes none, so its line came from before
// it; and the migration rewrites exactly the lines it tells, as oldParts is
// the one rule of both.
func BeforeFormat7(e record.Entry) bool {
	return slices.ContainsFunc(oldParts, func(part oldPart) bool { return part.in(e) })
}

// oldPart is a part of a line of the log that only a log before format 7
// writes: how BeforeFormat7 tells it, and how the migration rewrites it,
// by the move m, with the agreements it dropped, each worded.
type oldPart struct {
	in      func(e record.Entry) bool
	rewrite func(m peopleMove, e record.Entry) (record.Entry, []string)
}

// oldParts are the parts of a line only a log before format 7 writes, in
// the order the migration rewrites them: a person named by their name, a
// question for no one, Claude's entry with no one in with, a session file's
// heading named by its path, or its section's person by name, and a spec or
// a session file's path in evidence (D2pdsm, D8vx7x, D9rhpz, D2raru).
var oldParts = []oldPart{
	{func(e record.Entry) bool { return byName(e.By) }, peopleMove.byID},
	{func(e record.Entry) bool { return byName(e.For) }, peopleMove.forID},
	{func(e record.Entry) bool { return e.Type == record.TypeQuestion && e.For == "" }, peopleMove.forOwner},
	{func(e record.Entry) bool { return e.By == record.Claude && e.With == "" }, peopleMove.withOwner},
	{func(e record.Entry) bool { return slices.ContainsFunc(e.Agreed, byName) }, peopleMove.agreedByID},
	{func(e record.Entry) bool { return slices.ContainsFunc(placesOf(e), sectionByName) }, peopleMove.sectionsByID},
	{func(e record.Entry) bool { return slices.ContainsFunc(placesOf(e), byDayPath) }, peopleMove.sectionsOfDays},
	{func(e record.Entry) bool { return slices.ContainsFunc(e.Evidence, specPath) }, specsOutOfEvidence},
	{func(e record.Entry) bool { return slices.ContainsFunc(e.Evidence, dayEvidence) }, peopleMove.movedSessions},
}

// byName reports whether who names someone by their name, as only a log
// before format 7 does: not by a person's id, nor as Claude.
func byName(who record.Person) bool {
	if who == "" || who == record.Claude {
		return false
	}
	_, err := record.ParsePersonID(string(who))
	return err != nil
}

// placesOf are e's said, where it has one, and each cites.
func placesOf(e record.Entry) []record.Place {
	if e.Said.IsZero() {
		return e.Cites
	}
	return append([]record.Place{e.Said}, e.Cites...)
}

// sectionByName reports whether p is a session file's section naming its
// person by their name.
func sectionByName(p record.Place) bool {
	return p.Frozen == "" && byName(p.Section.Person)
}

// byDayPath reports whether p names a session file's heading by its path,
// as the layout before format 7 named the file, by its day.
func byDayPath(p record.Place) bool {
	_, _, ok := dayPlace(p)
	return ok
}

// specPath reports whether ev, a path in evidence, names a spec.
func specPath(ev string) bool {
	_, ok := record.SpecNameOf(ev)
	return ok
}

// dayEvidence reports whether ev, a path in evidence, names a session file
// as the layout before format 7 named it, by its day.
func dayEvidence(ev string) bool {
	_, ok := movedSession(ev)
	return ok
}

// byID names e's author by id: a contact's entry becomes the former
// owner's, from them; the former owner's, by their id.
func (m peopleMove) byID(e record.Entry) (record.Entry, []string) {
	if c := m.contact(string(e.By)); c != "" {
		e.By, e.From = m.owner.ID, c
		return e, nil
	}
	e.By = m.person(e.By)
	return e, nil
}

// forID names whom e is for by id: a question for a contact becomes the
// former owner's, asking them; one for the former owner, by their id.
func (m peopleMove) forID(e record.Entry) (record.Entry, []string) {
	if c := m.contact(string(e.For)); c != "" {
		e.For, e.Ask = m.owner.ID, c
		return e, nil
	}
	e.For = m.person(e.For)
	return e, nil
}

// forOwner makes a question for no one the former owner's.
func (m peopleMove) forOwner(e record.Entry) (record.Entry, []string) {
	e.For = m.owner.ID
	return e, nil
}

// withOwner names the former owner in with of Claude's entry, as each
// session was theirs.
func (m peopleMove) withOwner(e record.Entry) (record.Entry, []string) {
	e.With = m.owner.ID
	return e, nil
}

// agreedByID names each person who agreed e by id, dropping an agreement of
// a contact, worded, as only a person agrees, and one of e's own author.
func (m peopleMove) agreedByID(e record.Entry) (record.Entry, []string) {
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
	return e, dropped
}

// sectionsByID names the person of each section e's said and cites name by
// the former owner's id, as every session file was theirs.
func (m peopleMove) sectionsByID(e record.Entry) (record.Entry, []string) {
	return withPlaces(e, func(p record.Place) record.Place {
		if sectionByName(p) {
			p.Section.Person = m.owner.ID
		}
		return p
	}), nil
}

// sectionsOfDays names each session file's heading e's said and cites name
// by its path by its section instead.
func (m peopleMove) sectionsOfDays(e record.Entry) (record.Entry, []string) {
	return withPlaces(e, m.place), nil
}

// withPlaces is e with its said, where it has one, and each cites as f
// gives it.
func withPlaces(e record.Entry, f func(record.Place) record.Place) record.Entry {
	if !e.Said.IsZero() {
		e.Said = f(e.Said)
	}
	if len(e.Cites) > 0 {
		cites := make([]record.Place, len(e.Cites))
		for i, c := range e.Cites {
			cites[i] = f(c)
		}
		e.Cites = cites
	}
	return e
}

// specsOutOfEvidence names each spec e's evidence names by its path in
// specs instead, by its name.
func specsOutOfEvidence(_ peopleMove, e record.Entry) (record.Entry, []string) {
	e.Evidence, e.Specs = specsOutOf(e.Evidence, e.Specs)
	return e, nil
}

// movedSessions names each session file e's evidence names by its path
// before format 7 by the path it moves to.
func (m peopleMove) movedSessions(e record.Entry) (record.Entry, []string) {
	e.Evidence = slices.Clone(e.Evidence)
	for i, ev := range e.Evidence {
		e.Evidence[i] = m.movedEvidence(ev)
	}
	return e, nil
}

// did says what the migration did, of the log's lines counted, of the
// access files moved, the owner's alone, of the session files moved, and of
// the files left under sessions/ that are no session file, with how to
// mend them.
func (m peopleMove) did(n counts, moved map[string]string, left []string) string {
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
	if len(m.sessions) > 0 {
		fmt.Fprintf(&did, "; moved %s into %s/<year>/<month>/<day>-%s.md, as %s's", countOf(len(m.sessions), "session file"), project.SessionsDir, m.owner.ID, m.owner.Name)
	}
	if len(left) > 0 {
		fmt.Fprintf(&did, "; left each file under sessions/ that is no session file where it is: %s; only session files may lie there, "+
			"so move each out of sessions/, with git mv where git tracks it", record.AndList(left))
	}
	fmt.Fprintf(&did, "; rewrote %s of the log to name the people by id, the sections of session files and the specs by name, "+
		"and the session files evidence names by the paths they moved to", countOf(n.rewritten, "line"))
	if n.gone > 0 {
		fmt.Fprintf(&did, ", and took out %s agreeing only decisions now their agreer's own", countOf(n.gone, "line"))
	}
	if len(n.dropped) > 0 {
		fmt.Fprintf(&did, "; dropped each contact's agreement, as only a person agrees: %s", record.AndList(n.dropped))
	}
	return did.String() + "; next, each person joins at their first session after this, as the summary says, as no machine knows its person yet"
}

// countOf words n of noun: "1 line", "3 lines".
func countOf(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

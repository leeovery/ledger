package record

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// entryJSON is an entry as a line of the log holds it, every type's fields
// in one struct. Its field order is the line's: type, id, date, by, with,
// from, said and area first, then a moved entry's path or commit and to,
// a read's since, then the rest. Its vocabularies are typed as the entry's are;
// the mapper refuses a word outside one.
type entryJSON struct {
	Type         Type             `json:"type"`
	ID           string           `json:"id,omitempty"`
	Date         string           `json:"date,omitempty"`
	By           string           `json:"by,omitempty"`
	With         string           `json:"with,omitempty"`
	From         string           `json:"from,omitempty"`
	Said         jsontext.Value   `json:"said,omitzero"` // a place, as placeValue writes it
	Area         string           `json:"area,omitempty"`
	Path         string           `json:"path,omitempty"`
	Commit       string           `json:"commit,omitempty"`
	To           string           `json:"to,omitempty"`
	Since        string           `json:"since,omitempty"`
	IDs          []string         `json:"ids,omitempty"`
	For          string           `json:"for,omitempty"`
	Ask          string           `json:"ask,omitempty"`
	Title        string           `json:"title,omitempty"`
	Text         string           `json:"text,omitempty"`
	Question     string           `json:"question,omitempty"`
	Method       string           `json:"method,omitempty"`
	Status       Status           `json:"status,omitempty"`
	Prediction   string           `json:"prediction,omitempty"`
	Rule         string           `json:"rule,omitempty"`
	Results      string           `json:"results,omitempty"`
	Known        Known            `json:"known,omitempty"`
	How          string           `json:"how,omitempty"`
	Command      string           `json:"command,omitempty"`
	Result       string           `json:"result,omitempty"`
	Why          string           `json:"why,omitempty"`
	RulesOut     []string         `json:"rules_out,omitempty"`
	Alternatives []string         `json:"alternatives,omitempty"`
	Grounds      []string         `json:"grounds,omitempty"`
	Replaces     []string         `json:"replaces,omitempty"`
	Updates      []string         `json:"updates,omitempty"`
	Reason       Reason           `json:"reason,omitempty"`
	ReliesOn     []string         `json:"relies_on,omitempty"`
	PartOf       string           `json:"part_of,omitempty"`
	Decision     string           `json:"decision,omitempty"`
	Decisions    []string         `json:"decisions,omitempty"`
	Dropped      string           `json:"dropped,omitempty"`
	Sources      []string         `json:"sources,omitempty"`
	Evidence     []string         `json:"evidence,omitempty"`
	Commits      []string         `json:"commits,omitempty"`
	Specs        []string         `json:"specs,omitempty"`
	Agreed       []string         `json:"agreed,omitempty"`
	Related      []string         `json:"related,omitempty"`
	Cites        []jsontext.Value `json:"cites,omitempty"`
	ProductWide  bool             `json:"product_wide,omitzero"`
	Origin       jsontext.Value   `json:"origin,omitzero"`
}

// readEntry reads one entry's JSON object. It refuses text that isn't one
// object, a field the entry's type doesn't hold, and a field of the wrong
// shape, and returns the fields given a value, for its caller to say which
// it needed: a line of the log and add's input need different ones.
func readEntry(data []byte, ks Kinds) (Entry, map[string]bool, error) {
	members, err := objectMembers(data)
	if err != nil {
		return Entry{}, nil, err
	}
	t, err := typeOf(members["type"])
	if err != nil {
		return Entry{}, nil, err
	}
	given := make(map[string]bool, len(members))
	filled := make(map[string]bool, len(members))
	for name, v := range members {
		given[name] = true
		filled[name] = hasValue(v)
	}
	if unknown := fieldsOf(t, ks).unknown(given); len(unknown) > 0 {
		return Entry{}, nil, fmt.Errorf("unknown %s %s on %s", plural("field", len(unknown)), AndList(unknown), article(string(t)))
	}
	var w entryJSON
	if err := json.Unmarshal(data, &w); err != nil {
		return Entry{}, nil, shapeError(err)
	}
	e, err := entryFromJSON(w)
	// A said whose members all hold nothing, as {}, names no place.
	filled["said"] = filled["said"] && !e.Said.IsZero()
	return e, filled, err
}

// complete refuses an entry missing a field its type requires, but those
// excused.
func complete(t Type, ks Kinds, filled map[string]bool, excused ...string) error {
	f := fieldsOf(t, ks)
	if missing := f.missing(filled, excused...); len(missing) > 0 {
		return fmt.Errorf("missing %s", AndList(missing))
	}
	if len(f.oneOf) > 0 && f.chosen(filled) != 1 {
		return errors.New(f.choice)
	}
	return nil
}

// ErrNotAnObject is returned, wrapped, for text that isn't one JSON object,
// as an entry is.
var ErrNotAnObject = errors.New("not one JSON object")

// objectError is text that isn't one JSON object: what is wrong with it,
// matching ErrNotAnObject.
type objectError struct{ err error }

func (e *objectError) Error() string   { return e.err.Error() }
func (e *objectError) Unwrap() []error { return []error{ErrNotAnObject, e.err} }

// objectMembers are the members of the one JSON object data holds, by name.
// Text that isn't one is an *objectError.
func objectMembers(data []byte) (map[string]jsontext.Value, error) {
	members, err := readObject(data)
	if err != nil {
		return nil, &objectError{err: err}
	}
	return members, nil
}

// readObject reads the members of the one JSON object data holds.
func readObject(data []byte) (map[string]jsontext.Value, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, notJSON(err)
	}
	if tok.Kind() != '{' {
		return nil, errors.New("not a JSON object")
	}
	members := make(map[string]jsontext.Value)
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, notJSON(err)
		}
		name := tok.String() // the next read voids the token, as it does a value
		v, err := dec.ReadValue()
		if err != nil {
			return nil, notJSON(err)
		}
		members[name] = v.Clone()
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, notJSON(err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON object: an entry is one")
	}
	return members, nil
}

// notJSON words a syntax error by what was wrong and where.
func notJSON(err error) error {
	if errors.Is(err, jsontext.ErrDuplicateName) {
		if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
			return fmt.Errorf("field %s is given twice", se.JSONPointer.LastToken())
		}
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return errors.New("not JSON: it ends before the object does")
	}
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		return fmt.Errorf("not JSON: %w, at byte %d", se.Err, se.ByteOffset)
	}
	return fmt.Errorf("not JSON: %w", err)
}

func typeOf(v jsontext.Value) (Type, error) {
	if v == nil {
		return "", errors.New("missing type")
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return "", errors.New("type must be a string")
	}
	return ParseType(s)
}

// hasValue reports whether a field was given a value: not null, "", [] or
// false.
func hasValue(v jsontext.Value) bool {
	switch v.Kind() {
	case 'n', 'f':
		return false
	case '"':
		return string(v) != `""`
	case '[':
		return strings.TrimSpace(string(v[1:len(v)-1])) != ""
	}
	return true
}

// shapeError words a field of the wrong shape by what it must be.
func shapeError(err error) error {
	se, ok := errors.AsType[*json.SemanticError](err)
	if !ok {
		return fmt.Errorf("not an entry: %w", err)
	}
	var field string
	for tok := range se.JSONPointer.Tokens() {
		field = tok
		break
	}
	return fmt.Errorf("%s must be %s", field, shapeOf(field))
}

// shapeOf words what a field of entryJSON holds.
func shapeOf(field string) string {
	t := reflect.TypeFor[entryJSON]()
	for f := range t.Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != field {
			continue
		}
		if f.Type.Kind() == reflect.Bool {
			return "true or false"
		}
		if f.Type == reflect.TypeFor[[]jsontext.Value]() {
			return "a list, each " + placeShape
		}
		if f.Type.Kind() == reflect.Slice {
			return "a list of strings"
		}
		return "a string"
	}
	return "something else"
}

func plural(noun string, n int) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

// entryFromJSON maps an entry from its line into the domain. It parses and
// does nothing else.
func entryFromJSON(w entryJSON) (Entry, error) {
	p := parser{}
	e := Entry{
		Type:         w.Type,
		ID:           p.id("id", w.ID),
		Date:         p.date("date", w.Date),
		By:           Person(w.By),
		With:         Person(w.With),
		From:         Contact(w.From),
		Said:         p.place("said", w.Said),
		Area:         Area(w.Area),
		Path:         w.Path,
		Commit:       Commit(w.Commit),
		To:           w.To,
		Since:        p.date("since", w.Since),
		IDs:          p.ids("ids", w.IDs),
		For:          Person(w.For),
		Ask:          Contact(w.Ask),
		Title:        w.Title,
		Text:         w.Text,
		Question:     w.Question,
		Method:       w.Method,
		Status:       optional(&p, "status", w.Status, Statuses()),
		Prediction:   w.Prediction,
		Rule:         w.Rule,
		Results:      w.Results,
		Known:        optional(&p, "known", w.Known, Knowns()),
		How:          w.How,
		Command:      w.Command,
		Result:       w.Result,
		Why:          w.Why,
		RulesOut:     none(w.RulesOut),
		Alternatives: none(w.Alternatives),
		Grounds:      none(w.Grounds),
		Replaces:     p.ids("replaces", w.Replaces),
		Updates:      p.ids("updates", w.Updates),
		Reason:       optional(&p, "reason", w.Reason, Reasons()),
		ReliesOn:     p.ids("relies_on", w.ReliesOn),
		PartOf:       p.id("part_of", w.PartOf),
		Decision:     p.id("decision", w.Decision),
		Decisions:    p.ids("decisions", w.Decisions),
		Dropped:      w.Dropped,
		Sources:      p.ids("sources", w.Sources),
		Evidence:     none(w.Evidence),
		Commits:      commits(w.Commits),
		Specs:        specNames(w.Specs),
		Agreed:       persons(w.Agreed),
		Related:      p.ids("related", w.Related),
		Cites:        p.places("cites", w.Cites),
		ProductWide:  w.ProductWide,
		Origin:       origin(w.Origin),
	}
	return e, p.err
}

// entryToJSON maps an entry into its line.
func entryToJSON(e Entry) entryJSON {
	agreed := make([]string, len(e.Agreed))
	for i, a := range e.Agreed {
		agreed[i] = string(a)
	}
	return entryJSON{
		Type:         e.Type,
		ID:           string(e.ID),
		Date:         string(e.Date),
		By:           string(e.By),
		With:         string(e.With),
		From:         string(e.From),
		Said:         placeValue(e.Said),
		Area:         string(e.Area),
		Path:         e.Path,
		Commit:       string(e.Commit),
		To:           e.To,
		Since:        string(e.Since),
		IDs:          idStrings(e.IDs),
		For:          string(e.For),
		Ask:          string(e.Ask),
		Title:        e.Title,
		Text:         e.Text,
		Question:     e.Question,
		Method:       e.Method,
		Status:       e.Status,
		Prediction:   e.Prediction,
		Rule:         e.Rule,
		Results:      e.Results,
		Known:        e.Known,
		How:          e.How,
		Command:      e.Command,
		Result:       e.Result,
		Why:          e.Why,
		RulesOut:     e.RulesOut,
		Alternatives: e.Alternatives,
		Grounds:      e.Grounds,
		Replaces:     idStrings(e.Replaces),
		Updates:      idStrings(e.Updates),
		Reason:       e.Reason,
		ReliesOn:     idStrings(e.ReliesOn),
		PartOf:       string(e.PartOf),
		Decision:     string(e.Decision),
		Decisions:    idStrings(e.Decisions),
		Dropped:      e.Dropped,
		Sources:      idStrings(e.Sources),
		Evidence:     e.Evidence,
		Commits:      commitStrings(e.Commits),
		Specs:        specStrings(e.Specs),
		Agreed:       agreed,
		Related:      idStrings(e.Related),
		Cites:        placeValues(e.Cites),
		ProductWide:  e.ProductWide,
		Origin:       e.Origin,
	}
}

// parser reads a line's values, keeping the first error it meets.
type parser struct {
	err error
}

func (p *parser) keep(err error) {
	if p.err == nil {
		p.err = err
	}
}

func (p *parser) id(field, s string) ID {
	id, err := parseOptionalID(field, s)
	p.keep(err)
	return id
}

func (p *parser) ids(field string, list []string) []ID {
	ids, err := parseIDs(field, list)
	p.keep(err)
	return ids
}

func (p *parser) date(field, s string) Date {
	if s == "" {
		return ""
	}
	d, err := parseDate(field, s)
	p.keep(err)
	return d
}

// optional reads a field holding one of members, or nothing.
func optional[E ~string](p *parser, field string, v E, members []E) E {
	if v == "" {
		return ""
	}
	member, err := parseEnum(field, string(v), members)
	p.keep(err)
	return member
}

// place reads a said or a cites, given in field, as placeOf does.
func (p *parser) place(field string, v jsontext.Value) Place {
	pl, err := placeOf(field, v)
	p.keep(err)
	return pl
}

// places reads a list of cites, given in field, as placeOf reads each.
func (p *parser) places(field string, list []jsontext.Value) []Place {
	if len(list) == 0 {
		return nil
	}
	out := make([]Place, len(list))
	for i, v := range list {
		out[i] = p.place(field, v)
	}
	return out
}

// sectionJSON is a session file's section as a line of the log holds it,
// and as add may be given it, in part (D2raru).
type sectionJSON struct {
	Day     string `json:"day,omitempty"`
	Person  string `json:"person,omitempty"`
	Heading string `json:"heading,omitempty"`
}

// placeOf reads v, a said or a cites given in field: a string holding a #
// as a frozen file's heading path; any other string as a heading alone; an
// object as a section, whole or in part; nothing as no place.
func placeOf(field string, v jsontext.Value) (Place, error) {
	switch v.Kind() {
	case 0, 'n':
		return Place{}, nil
	case '"':
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return Place{}, fmt.Errorf("%s must be %s", field, placeShape)
		}
		if strings.Contains(s, "#") {
			return Place{Frozen: s}, nil
		}
		return Place{Section: Section{Heading: s}}, nil
	case '{':
		var w sectionJSON
		if err := json.Unmarshal(v, &w, json.RejectUnknownMembers(true)); err != nil {
			return Place{}, fmt.Errorf("%s must be %s", field, placeShape)
		}
		return sectionFromJSON(field, w)
	}
	return Place{}, fmt.Errorf("%s must be %s", field, placeShape)
}

// sectionFromJSON maps a section from its JSON into the domain.
func sectionFromJSON(field string, w sectionJSON) (Place, error) {
	var day Date
	if w.Day != "" {
		var err error
		if day, err = parseDate(field+"'s day", w.Day); err != nil {
			return Place{}, err
		}
	}
	return Place{Section: Section{Session: Session{Day: day, Person: Person(w.Person)}, Heading: w.Heading}}, nil
}

// placeValue is p as a line of the log holds it: a frozen file's heading
// path as a string, a section as an object, and no place as nothing.
func placeValue(p Place) jsontext.Value {
	if p.IsZero() {
		return nil
	}
	var v any = p.Frozen
	if p.Frozen == "" {
		v = sectionJSON{Day: string(p.Section.Day), Person: string(p.Section.Person), Heading: p.Section.Heading}
	}
	b, _ := json.Marshal(v) // a string, or a struct of strings, always encodes
	return b
}

// placeValues are each of list as placeValue writes it.
func placeValues(list []Place) []jsontext.Value {
	if len(list) == 0 {
		return nil
	}
	out := make([]jsontext.Value, len(list))
	for i, p := range list {
		out[i] = placeValue(p)
	}
	return out
}

func specNames(list []string) []SpecName {
	if len(list) == 0 {
		return nil
	}
	out := make([]SpecName, len(list))
	for i, s := range list {
		out[i] = SpecName(s)
	}
	return out
}

func specStrings(list []SpecName) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = string(n)
	}
	return out
}

// none reads an empty list as no list, as the line writes it.
func none(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	return list
}

func persons(list []string) []Person {
	if len(list) == 0 {
		return nil
	}
	out := make([]Person, len(list))
	for i, s := range list {
		out[i] = Person(s)
	}
	return out
}

// origin keeps an import's provenance as it came but for its spacing, which
// the line drops, and a null as none.
func origin(v jsontext.Value) jsontext.Value {
	if v.Kind() == 'n' {
		return nil
	}
	compact := v.Clone()
	if err := compact.Compact(); err != nil {
		return v
	}
	return compact
}

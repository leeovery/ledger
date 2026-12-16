// Package claudehooks holds the Claude Code hooks Ledger installs, merges
// them into a project's .claude/settings.json, and reads what the guard hook
// is given.
package claudehooks

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// SettingsFile is Claude Code's settings for the project, from the
// repository's root.
const SettingsFile = ".claude/settings.json"

// Hook is one Claude Code hook Ledger installs: the event it runs on, the
// matcher that narrows the event, and the command it runs.
type Hook struct {
	Event   string
	Matcher string
	Command string
}

// The events Ledger's hooks run on.
const (
	SessionStart = "SessionStart"
	PreToolUse   = "PreToolUse"
)

// Hooks are the hooks Ledger installs. SessionStart prints the summary and
// the practice at startup, after /clear and after a compaction; PreToolUse
// refuses an edit of the record's log. Each SessionStart source is a hook of
// its own, so no matcher depends on how Claude Code reads one.
func Hooks() []Hook {
	return []Hook{
		{Event: SessionStart, Matcher: "startup", Command: "ledger hook session-start"},
		{Event: SessionStart, Matcher: "clear", Command: "ledger hook session-start"},
		{Event: SessionStart, Matcher: "compact", Command: "ledger hook session-start"},
		{Event: PreToolUse, Matcher: "Edit|Write|MultiEdit|NotebookEdit", Command: "ledger hook guard"},
	}
}

// Events names the events hooks run on, each once: "SessionStart and
// PreToolUse".
func Events(hooks []Hook) string {
	var names []string
	for _, h := range hooks {
		if !slices.Contains(names, h.Event) {
			names = append(names, h.Event)
		}
	}
	return strings.Join(names, " and ")
}

// group is one matcher's hooks under an event, as Claude Code's settings
// hold them.
type group struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []command `json:"hooks"`
}

type command struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// holds reports whether the group runs h: its command, under a matcher
// that matches each of the sources h's matcher names.
func (g group) holds(h Hook) bool {
	if !slices.ContainsFunc(g.Hooks, func(c command) bool { return c.Command == h.Command }) {
		return false
	}
	for source := range strings.SplitSeq(h.Matcher, "|") {
		if !matches(g.Matcher, source) {
			return false
		}
	}
	return true
}

// matches reports whether a matcher matches source, a tool's name or a
// session's start, as Claude Code reads one: empty or "*" matches every
// source, and any other is a regular expression the whole source must
// match. One that isn't a regular expression matches only itself.
func matches(matcher, source string) bool {
	if matcher == "" || matcher == "*" {
		return true
	}
	re, err := regexp.Compile("^(?:" + matcher + ")$")
	if err != nil {
		return matcher == source
	}
	return re.MatchString(source)
}

// Merge adds Ledger's hooks to settings, the text of .claude/settings.json,
// nil where there is none. It keeps every key and every other hook as it
// was, in its order, and adds a hook only where the same matcher under the
// same event doesn't already run its command, so merging twice changes
// nothing. It gives the new text, indented as Claude Code writes it, and the
// hooks it added; none means settings stands as it was.
func Merge(settings []byte) ([]byte, []Hook, error) {
	if settings == nil {
		settings = []byte("{}")
	}
	top, err := readObject(settings)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", SettingsFile, err)
	}
	hooks := object{}
	if v, ok := top.get("hooks"); ok {
		if hooks, err = readObject(v); err != nil {
			return nil, nil, fmt.Errorf("%s: hooks: %w", SettingsFile, err)
		}
	}
	added, err := addHooks(&hooks)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", SettingsFile, err)
	}
	if len(added) == 0 {
		return settings, nil, nil
	}
	v, err := hooks.value()
	if err != nil {
		return nil, nil, err
	}
	top.set("hooks", v)
	text, err := top.value()
	if err != nil {
		return nil, nil, err
	}
	if err := text.Indent(jsontext.WithIndent("  ")); err != nil {
		return nil, nil, err
	}
	return append(text, '\n'), added, nil
}

// addHooks adds each of Ledger's hooks not already in hooks, its events'
// lists by name, and gives those it added.
func addHooks(hooks *object) ([]Hook, error) {
	var added []Hook
	for _, h := range Hooks() {
		var groups []jsontext.Value
		if v, ok := hooks.get(h.Event); ok {
			var err error
			if groups, err = readList(v); err != nil {
				return nil, fmt.Errorf("hooks.%s isn't a list of hooks: %w", h.Event, err)
			}
		}
		held, err := holds(groups, h)
		if err != nil {
			return nil, fmt.Errorf("hooks.%s: %w", h.Event, err)
		}
		if held {
			continue
		}
		g, err := json.Marshal(group{Matcher: h.Matcher, Hooks: []command{{Type: "command", Command: h.Command}}})
		if err != nil {
			return nil, err
		}
		list, err := writeList(append(groups, g))
		if err != nil {
			return nil, err
		}
		hooks.set(h.Event, list)
		added = append(added, h)
	}
	return added, nil
}

// holds reports whether any of groups runs h.
func holds(groups []jsontext.Value, h Hook) (bool, error) {
	for i, v := range groups {
		var g group
		if err := json.Unmarshal(v, &g); err != nil {
			return false, fmt.Errorf("hook %d isn't a matcher and its hooks: %w", i+1, err)
		}
		if g.holds(h) {
			return true, nil
		}
	}
	return false, nil
}

// object is a JSON object's members in their order, each value as it was
// written.
type object struct {
	members []member
}

type member struct {
	name  string
	value jsontext.Value
}

// readObject reads the one JSON object text holds.
func readObject(text []byte) (object, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(text))
	tok, err := dec.ReadToken()
	if errors.Is(err, io.EOF) {
		return object{}, errors.New("not JSON: it's empty")
	}
	if err != nil {
		return object{}, notJSON(err)
	}
	if tok.Kind() != '{' {
		return object{}, errors.New("not a JSON object")
	}
	var o object
	for dec.PeekKind() != '}' {
		tok, err := dec.ReadToken()
		if err != nil {
			return object{}, notJSON(err)
		}
		name := tok.String() // the next read voids the token
		v, err := dec.ReadValue()
		if err != nil {
			return object{}, notJSON(err)
		}
		o.members = append(o.members, member{name: name, value: v.Clone()})
	}
	if _, err := dec.ReadToken(); err != nil {
		return object{}, notJSON(err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return object{}, errors.New("not JSON: more follows the object")
	}
	return o, nil
}

// notJSON words a failure to read JSON.
func notJSON(err error) error {
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("not JSON: it ends before the object does")
	}
	return fmt.Errorf("not JSON: %w", err)
}

func (o object) get(name string) (jsontext.Value, bool) {
	for _, m := range o.members {
		if m.name == name {
			return m.value, true
		}
	}
	return nil, false
}

// set gives name the value, in its place where it has one, else last.
func (o *object) set(name string, v jsontext.Value) {
	for i, m := range o.members {
		if m.name == name {
			o.members[i].value = v
			return
		}
	}
	o.members = append(o.members, member{name: name, value: v})
}

// readList reads the one JSON array v holds, each element as it was
// written.
func readList(v jsontext.Value) ([]jsontext.Value, error) {
	if v.Kind() == 'n' {
		return nil, nil
	}
	dec := jsontext.NewDecoder(bytes.NewReader(v))
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, notJSON(err)
	}
	if tok.Kind() != '[' {
		return nil, fmt.Errorf("it's %s", kindName(tok.Kind()))
	}
	var list []jsontext.Value
	for dec.PeekKind() != ']' {
		e, err := dec.ReadValue()
		if err != nil {
			return nil, notJSON(err)
		}
		list = append(list, e.Clone())
	}
	return list, nil
}

// kindName words a JSON value's kind.
func kindName(k jsontext.Kind) string {
	switch k {
	case '{':
		return "an object"
	case '"':
		return "a string"
	case '0':
		return "a number"
	case 't', 'f':
		return "true or false"
	}
	return "not a list"
}

// writeList is the JSON array of list, each element as it was written.
func writeList(list []jsontext.Value) (jsontext.Value, error) {
	var buf bytes.Buffer
	enc := newEncoder(&buf)
	err := enc.WriteToken(jsontext.BeginArray)
	for _, e := range list {
		err = errors.Join(err, enc.WriteValue(e))
	}
	if err = errors.Join(err, enc.WriteToken(jsontext.EndArray)); err != nil {
		return nil, fmt.Errorf("encode %s: %w", SettingsFile, err)
	}
	return jsontext.Value(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

// newEncoder writes values back as they were written: by default, an
// encoder rewrites a string's escapes, as "\/" to "/".
func newEncoder(w io.Writer) *jsontext.Encoder {
	return jsontext.NewEncoder(w, jsontext.PreserveRawStrings(true))
}

// value is the object as JSON, its members in order.
func (o object) value() (jsontext.Value, error) {
	var buf bytes.Buffer
	enc := newEncoder(&buf)
	err := enc.WriteToken(jsontext.BeginObject)
	for _, m := range o.members {
		err = errors.Join(err, enc.WriteToken(jsontext.String(m.name)), enc.WriteValue(m.value))
	}
	if err = errors.Join(err, enc.WriteToken(jsontext.EndObject)); err != nil {
		return nil, fmt.Errorf("encode %s: %w", SettingsFile, err)
	}
	return jsontext.Value(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

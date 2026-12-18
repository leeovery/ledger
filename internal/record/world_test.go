package record

import (
	"context"
	"encoding/json/v2"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/markdown"
)

// leesFirst is Lee's session file of 1 Dec, which holds session.
var leesFirst = Session{Day: "2026-12-01", Person: lee}

// said is where the builders' entries were said: a heading of leesFirst.
var said = SectionAt(leesFirst, "the-ipad-key")

// saidJSON is said as a line of the log holds it.
var saidJSON = obj{"day": "2026-12-01", "person": string(lee), "heading": "the-ipad-key"}

const session = "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n"

// today is the day the test clock gives.
var today = time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)

// The people and the contact of the world's record, by id.
const (
	lee     Person  = "p4tq8n"
	dalia   Person  = "p7dxw2"
	counsel Contact = "c7hw2d"
)

// people are the world's: Lee and Dalia, and counsel among the contacts.
func people() People {
	return NewPeople(
		[]Named[Person]{{ID: lee, Name: "Lee"}, {ID: dalia, Name: "Dalia"}},
		[]Named[Contact]{{ID: counsel, Name: "counsel"}},
	)
}

// world is a record, its files and its rules: Lee and Dalia among the
// people, and counsel among the contacts. Lee is at the keyboard, unless a
// test seats another.
type world struct {
	t     *testing.T
	log   *memoryLog
	files *fakeFiles
	rules Rules
	// keyboard is the machine's person, whose session adds entries.
	keyboard Person
}

func newWorld(t *testing.T) *world {
	t.Helper()
	files := &fakeFiles{text: map[string]string{leesFirst.Path(): session}, reports: NewReports(6)}
	return &world{t: t, log: &memoryLog{}, files: files, rules: NewRules(people()), keyboard: lee}
}

func (w *world) adder() Adder {
	return Adder{
		Log: w.log, Files: w.files, Commits: w.files, Rules: w.rules, Now: func() time.Time { return today },
		NewID: numbered(w.log, w.rules.Kinds), Keyboard: w.keyboard,
	}
}

// numbered is a source of new ids that gives the number after the highest
// of its kind the log holds, as Ledger did before ids were random, so a
// test's record stays numbered; recordtest.Numbered is the same for other
// packages' tests. It reads the log at each draw, which add makes under the
// log's lock.
func numbered(log *memoryLog, ks Kinds) func(Prefix) ID {
	return func(p Prefix) ID {
		lines, _ := ParseLog(log.text, ks) // add refuses a log that doesn't parse before it draws
		highest := 0
		for _, l := range lines {
			if l.Entry.ID.Prefix() == p {
				highest = max(highest, l.Entry.ID.Number())
			}
		}
		return newID(p, highest+1)
	}
}

// newID is the numbered id n of the kind with prefix p.
func newID(p Prefix, n int) ID {
	return ID(string(p) + strconv.Itoa(n))
}

// add adds an entry built as JSON, as add is given it.
func (w *world) add(o obj) (Entry, error) {
	w.t.Helper()
	return w.adder().Add(w.t.Context(), o.json(w.t))
}

// must adds each entry, failing the test if any is refused.
func (w *world) must(entries ...obj) {
	w.t.Helper()
	for _, o := range entries {
		if _, err := w.add(o); err != nil {
			w.t.Fatalf("add(%s) error = %v", o.json(w.t), err)
		}
	}
}

// raw appends a line by hand, past add's checks, as an editor would.
func (w *world) raw(o obj) {
	w.t.Helper()
	w.log.text = append(w.log.text, append(o.json(w.t), '\n')...)
}

// state is the record replayed.
func (w *world) state() *State {
	w.t.Helper()
	s, err := Loader{Log: w.log, Rules: w.rules}.Load(w.t.Context())
	if err != nil {
		w.t.Fatalf("Load() error = %v", err)
	}
	return s
}

// history is the history of id, an entry the record holds.
func (w *world) history(s *State, id ID) History {
	w.t.Helper()
	h, err := s.History(id)
	if err != nil {
		w.t.Fatalf("History(%s) error = %v", id, err)
	}
	return h
}

// obj is an entry as JSON: a field's name and its value.
type obj map[string]any

func (o obj) json(t *testing.T) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any(o), json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// line is o as a line of the log. The builders hold strings, lists, bools
// and objs, which always encode.
func (o obj) line() string {
	b, _ := json.Marshal(map[string]any(o), json.Deterministic(true))
	return string(b) + "\n"
}

// with is o with these fields set, each a name then its value, and a nil
// value leaving the field out.
func (o obj) with(kv ...any) obj {
	out := maps.Clone(o)
	for i := 0; i+1 < len(kv); i += 2 {
		name, _ := kv[i].(string)
		if kv[i+1] == nil {
			delete(out, name)
			continue
		}
		out[name] = kv[i+1]
	}
	return out
}

func dec(kv ...any) obj {
	return obj{"type": "decision", "by": "Lee", "said": saidJSON, "area": "ipad", "title": "t", "text": "x"}.with(kv...)
}

func question(kv ...any) obj {
	return obj{"type": "question", "by": "Lee", "said": saidJSON, "area": "ipad", "text": "t"}.with(kv...)
}

func finding(kv ...any) obj {
	return obj{"type": "finding", "by": "Claude", "said": saidJSON, "area": "ipad", "text": "Media keys reach Fumi hidden.", "known": "measured"}.with(kv...)
}

func exp(kv ...any) obj {
	return obj{
		"type": "experiment", "by": "Claude", "said": saidJSON, "area": "ipad", "title": "Media keys",
		"question": "Do the media keys reach Fumi hidden?", "method": "Logged each press.", "status": "planned",
	}.with(kv...)
}

// designed is an experiment with its prediction and rule, so it may run.
func designed(kv ...any) obj {
	return exp("prediction", "every press arrives", "rule", "ship if 20 of 20 arrive").with(kv...)
}

func change(t string, kv ...any) obj {
	return obj{"type": t, "by": "Lee", "said": saidJSON}.with(kv...)
}

func retag(kv ...any) obj {
	return obj{"type": "retag", "by": "Lee", "area": "engine", "why": "w"}.with(kv...)
}

func ids(list ...string) []string { return list }

// memoryLog is the log in memory, its lock a no-op: one goroutine uses it.
type memoryLog struct {
	text []byte
}

func (m *memoryLog) Read(context.Context) ([]byte, error) { return m.text, nil }

func (m *memoryLog) Append(_ context.Context, next func([]byte) ([]byte, error)) error {
	added, err := next(m.text)
	if err != nil {
		return err
	}
	m.text = append(m.text, added...)
	return nil
}

// fakeFiles are files beside the log, by path, with frozen folders and
// research reports.
type fakeFiles struct {
	text       map[string]string // the files in .ledger/, by path from there
	beyond     []string          // the files beyond .ledger/, by path from the repository's root
	ignored    []string          // the files on disk git ignores, by path from the repository's root
	frozen     []string
	reports    Reports
	unreported map[int]string      // the report files the working tree holds but the subject lacks, by number
	commits    map[Commit][]string // the commits the repository holds, by full hash, each with the files it holds, by path from the repository's root
	shallow    bool                // whether the repository is a shallow clone
	asked      [][]Object          // what each call of Holds was asked
}

func (f *fakeFiles) Headings(p string) ([]markdown.Heading, error) {
	text, ok := f.text[p]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return markdown.Headings(text), nil
}

func (f *fakeFiles) Frozen(p string) bool {
	for _, dir := range f.frozen {
		if p == dir || strings.HasPrefix(p, path.Clean(dir)+"/") {
			return true
		}
	}
	return false
}

func (f *fakeFiles) Reports() (Reports, error) { return f.reports, nil }

// Absent is why the subject, a working tree, lacks a file at p, a path from
// the repository's root, or a folder holding one.
func (f *fakeFiles) Absent(_ context.Context, p string) (Absence, error) {
	names := slices.Clone(f.beyond)
	for name := range f.text {
		names = append(names, path.Join(Dir, name))
	}
	at := func(name string) bool { return name == p || strings.HasPrefix(name, p+"/") }
	switch {
	case slices.ContainsFunc(names, at):
		return Absence{}, nil
	case slices.ContainsFunc(f.ignored, at):
		return Absence{Words: "is ignored by git, so no commit holds it"}, nil
	}
	return Absence{Words: "is not in the working tree", Nowhere: true}, nil
}

func (f *fakeFiles) Unreported(_ context.Context, n int) (string, Absence, error) {
	file, ok := f.unreported[n]
	if !ok {
		return "", Absence{}, nil
	}
	return file, Absence{Words: "is not in the index: git add " + path.Join(Dir, file)}, nil
}

// Commit is the commit the repository holds whose full hash starts with c,
// where only one does, as git reads a short hash.
func (f *fakeFiles) Commit(_ context.Context, c string) (Commit, bool, error) {
	var found []Commit
	for full := range f.commits {
		if c != "" && strings.HasPrefix(string(full), c) {
			found = append(found, full)
		}
	}
	if len(found) != 1 {
		return "", false, nil
	}
	return found[0], true, nil
}

func (f *fakeFiles) Holds(_ context.Context, objects []Object) (map[Object]bool, error) {
	f.asked = append(f.asked, objects)
	held := make(map[Object]bool)
	for _, o := range objects {
		files, ok := f.commits[o.Commit]
		held[o] = ok && (o.Path == "" || slices.Contains(files, o.Path))
	}
	return held, nil
}

func (f *fakeFiles) Shallow(context.Context) (bool, error) { return f.shallow, nil }

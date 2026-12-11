package record

import (
	"context"
	"encoding/json/v2"
	"io/fs"
	"maps"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/markdown"
)

// said is where the builders' entries were said: a heading of session.
const said = "sessions/2026-12-01.md#the-ipad-key"

const session = "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n"

// today is the day the test clock gives.
var today = time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)

// world is a record, its files and its rules: owner Lee, and Dalia among
// the people.
type world struct {
	t     *testing.T
	log   *memoryLog
	files *fakeFiles
	rules Rules
}

func newWorld(t *testing.T) *world {
	t.Helper()
	rules, err := NewRules("Lee", []Person{"Dalia"})
	if err != nil {
		t.Fatal(err)
	}
	files := &fakeFiles{text: map[string]string{"sessions/2026-12-01.md": session}, reports: NewReports(6)}
	return &world{t: t, log: &memoryLog{}, files: files, rules: rules}
}

func (w *world) adder() Adder {
	return Adder{Log: w.log, Files: w.files, Rules: w.rules, Now: func() time.Time { return today }}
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
	return obj{"type": "decision", "by": "Lee", "said": said, "area": "ipad", "title": "t", "text": "x"}.with(kv...)
}

func question(kv ...any) obj {
	return obj{"type": "question", "by": "Lee", "said": said, "area": "ipad", "text": "t"}.with(kv...)
}

func finding(kv ...any) obj {
	return obj{"type": "finding", "by": "Claude", "said": said, "area": "ipad", "text": "Media keys reach Fumi hidden.", "known": "measured"}.with(kv...)
}

func exp(kv ...any) obj {
	return obj{
		"type": "experiment", "by": "Claude", "said": said, "area": "ipad", "title": "Media keys",
		"question": "Do the media keys reach Fumi hidden?", "method": "Logged each press.", "status": "planned",
	}.with(kv...)
}

// designed is an experiment with its prediction and rule, so it may run.
func designed(kv ...any) obj {
	return exp("prediction", "every press arrives", "rule", "ship if 20 of 20 arrive").with(kv...)
}

func change(t string, kv ...any) obj {
	return obj{"type": t, "by": "Lee", "said": said}.with(kv...)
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
	text    map[string]string
	frozen  []string
	reports Reports
}

func (f *fakeFiles) Headings(p string) ([][]string, error) {
	text, ok := f.text[p]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	var out [][]string
	for _, h := range markdown.Headings(text) {
		out = append(out, h.Path)
	}
	return out, nil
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

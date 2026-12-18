package record

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseLogRefuses(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "a line that isn't JSON, naming it",
			text: dec("id", "D1", "date", "2026-12-01").line() + "\nnope\n",
			want: ".ledger/record.jsonl:3: not JSON: invalid character 'o' in literal null (expecting 'u'), at byte 1",
		},
		{
			name: "a line holding JSON that isn't an object",
			text: "[1, 2]\n",
			want: ".ledger/record.jsonl:1: not a JSON object",
		},
		{
			name: "a line holding two objects",
			text: `{"type":"decision"} {}` + "\n",
			want: ".ledger/record.jsonl:1: more than one JSON object: an entry is one",
		},
		{
			name: "a line cut short",
			text: `{"type":"decision","id":"D1"` + "\n",
			want: ".ledger/record.jsonl:1: not JSON: it ends before the object does",
		},
		{
			name: "a field given twice",
			text: `{"type":"decision","type":"question"}` + "\n",
			want: ".ledger/record.jsonl:1: field type is given twice",
		},
		{
			name: "an entry without the id and date add gives",
			text: dec().line(),
			want: ".ledger/record.jsonl:1: missing date and id",
		},
		{
			name: "a retag without its own fields",
			text: obj{"type": "retag", "date": "2026-12-01", "by": "Lee"}.line(),
			want: ".ledger/record.jsonl:1: missing ids, area and why",
		},
		{
			name: "an entry without said",
			text: dec("id", "D1", "date", "2026-12-01", "said", nil).line(),
			want: ".ledger/record.jsonl:1: missing said",
		},
		{
			name: "an entry whose said holds nothing",
			text: dec("id", "D1", "date", "2026-12-01", "said", obj{"day": ""}).line(),
			want: ".ledger/record.jsonl:1: missing said",
		},
		{
			name: "a date that isn't a day",
			text: dec("id", "D1", "date", "1 Dec 2026").line(),
			want: `.ledger/record.jsonl:1: date must be a day, such as 2026-12-11, not "1 Dec 2026"`,
		},
		{
			name: "an impossible day",
			text: dec("id", "D1", "date", "2026-02-30").line(),
			want: `.ledger/record.jsonl:1: date must be a day, such as 2026-12-11, not "2026-02-30"`,
		},
		{
			name: "an id that isn't one",
			text: dec("id", "d1", "date", "2026-12-01").line(),
			want: `.ledger/record.jsonl:1: id: "d1" is not an id, such as D7k2mx or D12`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseLog([]byte(tt.text), DefaultKinds())

			if err == nil || err.Error() != tt.want {
				t.Errorf("ParseLog(%q) error = %v,\nwant %s", tt.text, err, tt.want)
			}
		})
	}
}

func TestParseLogSkipsBlankLinesYetCountsThem(t *testing.T) {
	text := "\n" + dec("id", "D1", "date", "2026-12-01").line() + "   \n" +
		string(bytes.TrimSuffix([]byte(dec("id", "D2", "date", "2026-12-01").line()), []byte("\n"))) + "\r\n"

	lines, err := ParseLog([]byte(text), DefaultKinds())

	var got []string
	for _, l := range lines {
		got = append(got, l.Where()+" "+string(l.Entry.ID))
	}
	if want := []string{".ledger/record.jsonl:2 D1", ".ledger/record.jsonl:4 D2"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseLog() = %q, %v; want %q", got, err, want)
	}
}

func TestParseLogReadsALineExactlyAsOneBeforeItOnce(t *testing.T) {
	first, second := dec("id", "D7k2mx", "date", "2026-12-01").line(), dec("id", "D8abcd", "date", "2026-12-01").line()
	text := first + second + first + strings.TrimSuffix(second, "\n") + "\r\n"

	lines, err := ParseLog([]byte(text), DefaultKinds())

	var got []string
	for _, l := range lines {
		got = append(got, l.Where()+" "+string(l.Entry.ID))
	}
	if want := []string{".ledger/record.jsonl:1 D7k2mx", ".ledger/record.jsonl:2 D8abcd"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseLog() of a log holding each line twice = %q, %v; want each once, where it first is: %q", got, err, want)
	}
}

func TestParseLogReadsTwoEntriesTakingOneIDAsTwo(t *testing.T) {
	text := dec("id", "D7k2mx", "date", "2026-12-01").line() + dec("id", "D7k2mx", "date", "2026-12-02").line()

	lines, err := ParseLog([]byte(text), DefaultKinds())

	if err != nil || len(lines) != 2 {
		t.Errorf("ParseLog() of two entries taking D7k2mx = %d lines, %v; want both", len(lines), err)
	}
}

func TestMakersAreTheLinesMakingEachID(t *testing.T) {
	first, second := dec("id", "D7k2mx", "date", "2026-12-01").line(), dec("id", "D7k2mx", "date", "2026-12-02").line()
	note := change("note", "date", "2026-12-01", "id", "D7k2mx", "text", "x").line()
	text := first + note + first + second

	made, err := Makers([]byte(text), DefaultKinds())

	want := map[ID][]string{"D7k2mx": {strings.TrimSuffix(first, "\n"), strings.TrimSuffix(second, "\n")}}
	if err != nil || !maps.EqualFunc(made, want, slices.Equal) {
		t.Errorf("Makers() = %q, %v; want %q: each line making D7k2mx, a line twice once, a note on it none", made, err, want)
	}
}

func TestAClashSaysHowToMendItByHand(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01"))
	w.raw(dec("id", "D7k2mx", "date", "2026-12-02"))

	_, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())

	dup, ok := errors.AsType[*DuplicateIDError](err)
	want := "mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, " +
		"a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, " +
		"leaving each session file's lines as they are"
	if !ok || dup.Fix() != want {
		t.Errorf("Replay() of a clash = %v; want a *DuplicateIDError whose fix is %q", err, want)
	}
	held := "mend the log by hand: give one of the two an id the log doesn't hold, its kind's letter, " +
		"a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, change its mentions in the log and the pages to match, " +
		"leaving each session file's lines as they are, and commit and push the mend with --no-verify, because it changes what the default branch holds"
	if ok && dup.HeldFix() != held {
		t.Errorf("HeldFix() = %q, want %q", dup.HeldFix(), held)
	}
}

func TestReplayRefuses(t *testing.T) {
	tests := []struct {
		name  string
		lines []obj
		want  string
	}{
		{
			name:  "an id two entries take, naming both lines",
			lines: []obj{dec("id", "D7k2mx", "date", "2026-12-01"), dec("id", "D7k2mx", "date", "2026-12-02")},
			want:  ".ledger/record.jsonl:2: D7k2mx is already the id of line 1: two entries have one id",
		},
		{
			name:  "an id of another kind's prefix",
			lines: []obj{dec("id", "Q1", "date", "2026-12-01")},
			want:  ".ledger/record.jsonl:1: a decision's id starts D, so Q1 is not one",
		},
		{
			name:  "an entry naming itself, which add never writes",
			lines: []obj{dec("id", "D1", "date", "2026-12-01"), question("id", "Q1", "date", "2026-12-01", "part_of", "Q1")},
			want:  ".ledger/record.jsonl:2: part of Q1, its own id: no entry names itself",
		},
		{
			name: "an agree before the decision it names",
			lines: []obj{
				dec("id", "D1", "date", "2026-12-01"),
				change("agree", "date", "2026-12-01", "ids", ids("D2")),
				dec("id", "D2", "date", "2026-12-01", "by", "Claude", "replaces", ids("D1"), "reason", "changed-mind"),
			},
			want: ".ledger/record.jsonl:2: agreeing D2, which isn't recorded yet: an agree comes after the decisions it agrees",
		},
		{
			name:  "an id named twice in one list",
			lines: []obj{dec("id", "D1", "date", "2026-12-01"), dec("id", "D2", "date", "2026-12-01", "relies_on", ids("D1", "D1"))},
			want:  ".ledger/record.jsonl:2: relies_on names D1 twice",
		},
		{
			name:  "a rule broken by a line, naming it",
			lines: []obj{dec("id", "D1", "date", "2026-12-01"), change("assign", "date", "2026-12-01", "ids", ids("Q9"), "for", "Dalia")},
			want:  ".ledger/record.jsonl:2: assigning Q9, which does not exist",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			for _, o := range tt.lines {
				w.raw(o)
			}

			_, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())

			if err == nil || err.Error() != tt.want {
				t.Errorf("Load() error = %v,\nwant %s", err, tt.want)
			}
		})
	}
}

func TestReferencesAreJudgedOnTheWholeRecord(t *testing.T) {
	w := newWorld(t)
	on := "date"
	w.raw(finding("id", "F1", on, "2026-12-01", "relies_on", ids("D1", "Q1")))
	w.raw(dec("id", "D1", on, "2026-12-01", "relies_on", ids("F1", "Q1", "E1")))
	w.raw(exp("id", "E1", on, "2026-12-01", "relies_on", ids("D1", "F1", "Q2")))
	w.raw(question("id", "Q1", on, "2026-12-01", "relies_on", ids("D1", "F1", "E1"), "part_of", "Q2"))
	w.raw(change("answer", "id", "Q1", on, "2026-12-01", "decision", "D2"))
	w.raw(question("id", "Q2", on, "2026-12-01"))
	w.raw(dec("id", "D2", on, "2026-12-01", "by", "Claude"))
	w.raw(change("agree", on, "2026-12-01", "ids", ids("D2")))

	s, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	for _, l := range s.Lines() {
		if problems := s.References(l); len(problems) > 0 {
			t.Errorf("References(%s) = %v, want none: each names an entry somewhere in the record", l.Where(), problems)
		}
	}
	if got, want := w.history(s, "D1").ReliedOnBy, []Reliant{{ID: "F1"}, {ID: "E1"}, {ID: "Q1"}}; !slices.Equal(got, want) {
		t.Errorf("D1 relied on by %v, want %v", got, want)
	}
	if s.ClaudesCall("D2") {
		t.Errorf("ClaudesCall(D2) = true, want agreed by the agree after it")
	}
}

func TestReferencesNameEachProblemByItsLine(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D1", "date", "2026-12-01"))
	w.raw(finding("id", "F1", "date", "2026-12-01", "relies_on", ids("D9", "R6")))
	w.raw(question("id", "Q1", "date", "2026-12-01", "part_of", "D1"))
	w.raw(question("id", "Q2", "date", "2026-12-01", "part_of", "Q9"))
	s := w.state()

	var got []string
	for _, l := range s.Lines() {
		for _, err := range s.References(l) {
			got = append(got, err.Error())
		}
	}

	want := []string{
		".ledger/record.jsonl:2: relies on D9, which does not exist",
		".ledger/record.jsonl:2: relies on R6, which is not a decision, a question, a finding or an experiment",
		".ledger/record.jsonl:3: part of D1, which is not a question",
		".ledger/record.jsonl:4: part of Q9, which does not exist",
	}
	if !slices.Equal(got, want) {
		t.Errorf("References() = %q,\nwant %q", got, want)
	}
}

func FuzzParseLog(f *testing.F) {
	seeds, err := os.ReadFile(filepath.Join("testdata", "record.jsonl"))
	if err != nil {
		f.Fatalf("read seeds: %v", err)
	}
	for l := range bytes.Lines(seeds) {
		f.Add(bytes.TrimSuffix(l, []byte("\n")))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		lines, err := ParseLog(text, DefaultKinds())
		if err != nil {
			return
		}
		var written []byte
		for _, l := range lines {
			b, err := encodeLine(l.Entry)
			if err != nil {
				t.Fatalf("ParseLog(%q) read %+v, which doesn't encode: %v", text, l.Entry, err)
			}
			written = append(written, b...)
		}
		again, err := ParseLog(written, DefaultKinds())
		if err != nil || len(again) != len(lines) {
			t.Fatalf("ParseLog(%q) wrote %q, which reads back as %d entries, %v; want %d", text, written, len(again), err, len(lines))
		}
		for i := range lines {
			if !reflect.DeepEqual(again[i].Entry, lines[i].Entry) {
				t.Errorf("ParseLog(%q) entry %d = %+v, which reads back as %+v", text, i, lines[i].Entry, again[i].Entry)
			}
		}
	})
}

func TestTheFuzzSeedsAreARecordThatReplays(t *testing.T) {
	seeds, err := os.ReadFile(filepath.Join("testdata", "record.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	w.log.text = seeds
	w.files.text["history/space-homing/log.md"] = "# Space homing\n\n## Decision\n"
	w.files.text["research/06-willow.md"] = "# Willow\n"
	w.files.text["specs/keys.md"] = "# Keys\n"
	w.files.frozen = []string{"history"}

	s, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())
	if err != nil {
		t.Fatalf("Load(testdata/record.jsonl) error = %v, want a record that replays", err)
	}
	for _, l := range s.Lines() {
		if problems := append(s.References(l), Missing(t.Context(), l, w.files, w.files.reports, s.Moves())...); len(problems) > 0 {
			t.Errorf("testdata/record.jsonl: %v", problems)
		}
	}
}

func TestFirstDifference(t *testing.T) {
	tests := []struct {
		name     string
		now, old string
		want     int
	}{
		{"a line changed", "a\nb\n", "a\nc\n", 2},
		{"the last line removed", "a\n", "a\nb\n", 2},
		{"a line added", "a\nb\nc\n", "a\nb\n", 3},
		{"the first line changed", "x", "a", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FirstDifference([]byte(tt.now), []byte(tt.old)); got != tt.want {
				t.Errorf("FirstDifference(%q, %q) = %d, want %d", tt.now, tt.old, got, tt.want)
			}
		})
	}
}

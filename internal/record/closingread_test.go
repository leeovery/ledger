package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func readEntryOf(kv ...any) obj {
	return obj{"type": "read", "by": "Claude", "said": saidJSON, "since": "2026-12-10"}.with(kv...)
}

func TestAddTakesAReadEntryFromAnyoneMakingNoID(t *testing.T) {
	for _, by := range []string{"Claude", "Lee"} {
		t.Run(by, func(t *testing.T) {
			w := newWorld(t)

			e, err := w.add(readEntryOf("by", by, "since", "2026-12-11"))

			if err != nil || e.ID != "" || e.Since != "2026-12-11" {
				t.Fatalf("add(a read from the day of its entry) = %+v, %v; want it taken, making no id", e, err)
			}
			if line, want := string(w.log.text), `"heading":"the-ipad-key"},"since":"2026-12-11"}`+"\n"; !strings.HasSuffix(line, want) {
				t.Errorf("add(a read) wrote %q, want it to end %q", line, want)
			}
		})
	}
}

func TestAddRefusesARead(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"with no since", readEntryOf("since", nil), "missing since"},
		{"since no day", readEntryOf("since", "10 Dec"), `since must be a day, such as 2026-12-11, not "10 Dec"`},
		{"since a day no month has", readEntryOf("since", "2026-11-31"), `since must be a day, such as 2026-12-11, not "2026-11-31"`},
		{"since a day after its own", readEntryOf("since", "2026-12-12"),
			"since 2026-12-12 is later than the entry's own date, 2026-12-11: it is the day the closing read read from"},
		{"in an area", readEntryOf("area", "ipad"), "unknown field area on a read"},
		{"agreed", readEntryOf("agreed", ids("Lee")), "unknown field agreed on a read"},
		{"with an id", readEntryOf("id", "D1"), "unknown field id on a read"},
		{"with text", readEntryOf("text", "Nothing found."), "unknown field text on a read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)

			_, err := w.add(tt.entry)

			if want := "new entry: " + tt.want; err == nil || err.Error() != want || len(w.log.text) != 0 {
				t.Errorf("add(a read %s) error = %v, log %q; want %q and nothing written", tt.name, err, w.log.text, want)
			}
		})
	}
}

// decided are n decisions, as lines of the log, recorded on day, numbered
// from first, each with these fields set.
func decided(first, n int, day string, kv ...any) []obj {
	out := make([]obj, n)
	for i := range out {
		out[i] = dec("id", fmt.Sprintf("D%d", first+i), "date", day, "by", string(lee)).with(kv...)
	}
	return out
}

// readOn is a closing read, as a line of the log, recorded on day.
func readOn(day string, kv ...any) obj {
	return readEntryOf("date", day, "with", string(lee), "since", "2026-11-01").with(kv...)
}

// D68mwt: one is due at 100 decisions since the last read entry, or in all
// where there is none.
func TestAClosingReadIsDueEvery100Decisions(t *testing.T) {
	imported := []any{"origin", obj{"was": "B1"}}
	tests := []struct {
		name string
		log  [][]obj
		want ClosingRead // the zero ClosingRead where none is due
	}{
		{"an empty record", nil, ClosingRead{}},
		{"99 decisions", [][]obj{decided(1, 99, "2026-12-01")}, ClosingRead{}},
		{"100 decisions", [][]obj{decided(1, 100, "2026-12-01")}, ClosingRead{Decisions: 100, First: true, Since: "2026-12-01"}},
		{
			"99 decisions, and findings",
			[][]obj{decided(1, 99, "2026-12-01"), {finding("id", "F1", "date", "2026-12-01", "with", string(lee))}},
			ClosingRead{},
		},
		{
			"99 decisions beside 50 an import brought",
			[][]obj{decided(1, 50, "2026-12-01", imported...), decided(51, 99, "2026-12-02")},
			ClosingRead{},
		},
		{
			"100 decisions beside 50 an import brought, no day of theirs read from",
			[][]obj{decided(1, 100, "2026-12-02"), decided(101, 50, "2026-12-01", imported...)},
			ClosingRead{Decisions: 100, First: true, Since: "2026-12-02"},
		},
		{
			"150 decisions, read from the day of the earliest of the last 100",
			[][]obj{decided(1, 50, "2026-12-01"), decided(51, 1, "2026-12-02"), decided(52, 99, "2026-12-03")},
			ClosingRead{Decisions: 150, First: true, Since: "2026-12-02"},
		},
		{
			"100 decisions a merge left out of their days' order",
			[][]obj{decided(1, 50, "2026-12-05"), decided(51, 50, "2026-12-03")},
			ClosingRead{Decisions: 100, First: true, Since: "2026-12-03"},
		},
		{
			"one replaced and one withdrawn among the 100",
			[][]obj{
				decided(1, 99, "2026-12-01"),
				decided(100, 1, "2026-12-01", "replaces", ids("D1"), "reason", "new-fact"),
				{change("withdraw", "date", "2026-12-01", "by", string(lee), "id", "D2", "why", "Too soon.")},
			},
			ClosingRead{Decisions: 100, First: true, Since: "2026-12-01"},
		},
		{
			"99 decisions since a read",
			[][]obj{decided(1, 150, "2026-12-01"), {readOn("2026-12-04")}, decided(151, 99, "2026-12-05")},
			ClosingRead{},
		},
		{
			"100 decisions since a read, read from its own day",
			[][]obj{decided(1, 150, "2026-12-01"), {readOn("2026-12-04")}, decided(151, 100, "2026-12-05")},
			ClosingRead{Decisions: 100, Since: "2026-12-04"},
		},
		{
			"99 decisions since a person's read",
			[][]obj{decided(1, 150, "2026-12-01"), {readOn("2026-12-04", "by", string(lee), "with", nil)}, decided(151, 99, "2026-12-05")},
			ClosingRead{},
		},
		{
			"100 decisions since the last of two reads",
			[][]obj{{readOn("2026-12-02")}, decided(1, 100, "2026-12-03"), {readOn("2026-12-04")}, decided(101, 100, "2026-12-05")},
			ClosingRead{Decisions: 100, Since: "2026-12-04"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			for _, line := range slices.Concat(tt.log...) {
				w.raw(line)
			}

			got, due := w.state().ClosingReadDue()

			if got != tt.want || due != (tt.want != ClosingRead{}) {
				t.Errorf("ClosingReadDue() = %+v, %t; want %+v", got, due, tt.want)
			}
		})
	}
}

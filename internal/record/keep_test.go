package record

import (
	"bytes"
	"slices"
	"testing"
)

func keep(id string, on ...string) obj {
	return change("keep", "id", id, "relies_on", on)
}

func TestAddRefusesAKeep(t *testing.T) {
	tests := []struct {
		name  string
		given []obj // added first, each accepted
		entry obj
		want  string
	}{
		// its fields
		{
			name:  "no id",
			given: []obj{dec()},
			entry: keep("D1", "D1").with("id", nil),
			want:  "new entry: missing id",
		},
		{
			name:  "no relies_on",
			given: []obj{dec()},
			entry: keep("D1").with("relies_on", nil),
			want:  "new entry: missing relies_on",
		},
		{
			name:  "an empty relies_on",
			given: []obj{dec()},
			entry: keep("D1"),
			want:  "new entry: missing relies_on",
		},
		{
			name:  "no said",
			given: []obj{dec(), dec()},
			entry: keep("D1", "D2").with("said", nil),
			want:  "new entry: missing said",
		},
		{
			name:  "a field it doesn't take",
			given: []obj{dec(), dec()},
			entry: keep("D1", "D2").with("why", "it holds"),
			want:  "new entry: unknown field why on a keep",
		},
		{
			name:  "a date, which add gives",
			given: []obj{dec(), dec()},
			entry: keep("D1", "D2").with("date", "2026-12-01"),
			want:  "new entry: date is given, but add gives it",
		},
		{
			name:  "relies_on naming one id twice",
			given: []obj{dec(), dec()},
			entry: keep("D1", "D2", "D2"),
			want:  "new entry: relies_on names D2 twice",
		},

		// what it keeps
		{
			name:  "an entry that doesn't exist",
			given: []obj{dec()},
			entry: keep("D9", "D1"),
			want:  "new entry: keeping D9, which does not exist",
		},
		{
			name:  "a research report",
			given: []obj{dec()},
			entry: keep("R6", "D1"),
			want:  "new entry: keeping R6, which does not exist",
		},
		{
			name:  "a decision replaced",
			given: []obj{dec(), dec("replaces", ids("D1"), "reason", "changed-mind")},
			entry: keep("D1", "D2"),
			want:  "new entry: keeping D1, which is no longer in force, replaced by D2: a keep names an entry in force or open",
		},
		{
			name:  "a finding replaced",
			given: []obj{dec(), finding(), finding("replaces", ids("F1"), "reason", "new-fact")},
			entry: keep("F1", "D1"),
			want:  "new entry: keeping F1, which is no longer in force, replaced by F2: a keep names an entry in force or open",
		},
		{
			name:  "a question answered",
			given: []obj{dec(), question(), change("answer", "id", "Q1", "decision", "D1")},
			entry: keep("Q1", "D1"),
			want:  "new entry: keeping Q1, which is answered: a keep names an entry in force or open",
		},
		{
			name:  "an experiment done",
			given: []obj{dec(), designed("status", "done", "results", "heard")},
			entry: keep("E1", "D1"),
			want:  "new entry: keeping E1, which is done: a keep names an entry in force or open",
		},
		{
			name:  "an experiment dropped",
			given: []obj{dec(), exp("status", "dropped", "why", "moot")},
			entry: keep("E1", "D1"),
			want:  "new entry: keeping E1, which is dropped: a keep names an entry in force or open",
		},

		// what it rests on
		{
			name:  "an entry that doesn't exist",
			given: []obj{dec()},
			entry: keep("D1", "D9"),
			want:  "new entry: relies on D9, which does not exist",
		},
		{
			name:  "a research report",
			given: []obj{dec()},
			entry: keep("D1", "R6"),
			want:  "new entry: relies on R6, which is not a decision, a question, a finding or an experiment",
		},
		{
			name:  "the entry it keeps",
			given: []obj{dec(), dec()},
			entry: keep("D1", "D2", "D1"),
			want:  "new entry: relies on D1, the entry it keeps: no entry rests on itself",
		},
		{
			name:  "a decision replaced",
			given: []obj{dec(), dec(), dec("replaces", ids("D2"), "reason", "changed-mind")},
			entry: keep("D1", "D3", "D2"),
			want:  "new entry: relies on D2, which is no longer in force, replaced by D3: a keep rests on entries in force or open",
		},
		{
			name:  "a question answered",
			given: []obj{dec(), question(), change("answer", "id", "Q1", "dropped", "moot")},
			entry: keep("D1", "Q1"),
			want:  "new entry: relies on Q1, which is answered: a keep rests on entries in force or open",
		},

		// who keeps it
		{
			name:  "Claude keeping a person's decision",
			given: []obj{dec(), finding()},
			entry: keep("D1", "F1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and D1 is Lee's: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping a call agreed when made",
			given: []obj{dec("by", "Claude", "agreed", ids("Lee")), finding()},
			entry: keep("D1", "F1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and D1 is agreed by Lee: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping a call agreed later",
			given: []obj{dec("by", "Claude"), change("agree", "by", "Dalia", "ids", ids("D1")), finding()},
			entry: keep("D1", "F1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and D1 is agreed by Dalia: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping one of the people's decisions",
			given: []obj{dec("by", "Dalia"), finding()},
			entry: keep("D1", "F1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and D1 is Dalia's: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping a person's question",
			given: []obj{question(), finding()},
			entry: keep("Q1", "F1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and Q1 is Lee's: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping a person's finding",
			given: []obj{finding("by", "Lee"), dec()},
			entry: keep("F1", "D1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and F1 is Lee's: someone other than Claude keeps it",
		},
		{
			name:  "Claude keeping a person's experiment",
			given: []obj{exp("by", "Dalia"), dec()},
			entry: keep("E1", "D1").with("by", "Claude"),
			want:  "new entry: a keep by Claude names only an entry of Claude's own that no one agreed, and E1 is Dalia's: someone other than Claude keeps it",
		},
		{
			name:  "someone who isn't one of the people, nor Claude",
			given: []obj{dec(), finding()},
			entry: keep("D1", "F1").with("by", "Natasha"),
			want:  "new entry: by names Natasha, who isn't one of the people, nor Claude",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)
			before := bytes.Clone(w.log.text)

			_, err := w.add(tt.entry)

			if err == nil || err.Error() != tt.want {
				t.Errorf("add(%s) error = %v,\nwant %s", tt.entry.json(t), err, tt.want)
			}
			if !bytes.Equal(w.log.text, before) {
				t.Errorf("add(%s) refused, yet the log changed to %q", tt.entry.json(t), w.log.text)
			}
		})
	}
}

func TestWhoMayKeepAnEntry(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
		entry obj
	}{
		{"a person keeping their own decision", []obj{dec(), finding()}, keep("D1", "F1")},
		{"a person keeping Claude's call", []obj{dec("by", "Claude"), finding()}, keep("D1", "F1")},
		{"a person keeping an agreed call", []obj{dec("by", "Claude", "agreed", ids("Lee")), finding()}, keep("D1", "F1")},
		{"Claude keeping a call of Claude's own", []obj{dec("by", "Claude"), finding()}, keep("D1", "F1").with("by", "Claude")},
		{"a person keeping another's decision", []obj{dec(), finding()}, keep("D1", "F1").with("by", "Dalia")},
		{"a person keeping a call another agreed", []obj{dec("by", "Claude", "agreed", ids("Lee")), finding()}, keep("D1", "F1").with("by", "Dalia")},
		{"Claude keeping a question of Claude's own", []obj{question("by", "Claude"), finding()}, keep("Q1", "F1").with("by", "Claude")},
		{"Claude keeping a finding of Claude's own", []obj{finding(), dec()}, keep("F1", "D1").with("by", "Claude")},
		{"Claude keeping an experiment of Claude's own, running", []obj{designed(), progress("running", "id", "E1"), dec()}, keep("E1", "D1").with("by", "Claude")},
		{"a person keeping Claude's question", []obj{question("by", "Claude"), finding()}, keep("Q1", "F1")},
		{"a person keeping Claude's finding", []obj{finding(), dec()}, keep("F1", "D1")},
		{"a person keeping Claude's experiment", []obj{exp(), dec()}, keep("E1", "D1")},
		{"a keep resting on an open question and a planned experiment", []obj{dec(), question(), exp()}, keep("D1", "Q1", "E1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			e, err := w.add(tt.entry)

			if err != nil {
				t.Fatalf("add(%s) error = %v", tt.entry.json(t), err)
			}
			if e.Type != TypeKeep || e.Date != DateOf(today) {
				t.Errorf("add(%s) = %s dated %s, want a keep dated %s", tt.entry.json(t), e.Type, e.Date, DateOf(today))
			}
		})
	}
}

// supersededGround is a record in which D2 rests on D1, and D3 has replaced
// D1, so D2 is affected.
func supersededGround(w *world) {
	w.must(
		dec(), // D1
		dec("title", "rests on D1", "relies_on", ids("D1")),             // D2
		dec("replaces", ids("D1"), "reason", "changed-mind"),            // D3
		dec("title", "rests on D3, made later", "relies_on", ids("D3")), // D4
		finding(), // F1
	)
}

func TestAKeepSettlesAnAffectedEntry(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	if got := AffectedIDs(w.state().Affected()); !slices.Equal(got, ids2("D2")) {
		t.Fatalf("Affected() before the keep = %v, want [D2]", got)
	}

	w.must(keep("D2", "D3"))

	if got := w.state().Affected(); len(got) != 0 {
		t.Errorf("Affected() after keeping D2 on D3 = %v, want nothing: affected reads the keep's relies_on in place of D2's own", AffectedIDs(got))
	}
}

func TestAffectedReadsTheLatestKeep(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	w.must(
		keep("D2", "F1"),
		keep("D2", "D3"),
		finding("replaces", ids("F1"), "reason", "new-fact"), // F2
	)

	if got := w.state().Affected(); len(got) != 0 {
		t.Errorf("Affected() = %v, want nothing: D2's latest keep rests it on D3, in force, not on F1, since replaced", AffectedIDs(got))
	}
}

func TestAKeptEntryIsAffectedOnceWhatItNowRestsOnIsReplaced(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	w.must(
		keep("D2", "F1"),
		finding("replaces", ids("F1"), "reason", "new-fact"), // F2
	)

	got := w.state().Affected()

	if len(got) != 1 || got[0].History.Entry.ID != "D2" {
		t.Fatalf("Affected() = %v, want [D2]", AffectedIDs(got))
	}
	if want := []Lapsed{{ID: "F1", ReplacedBy: "F2", Head: "F2"}}; !slices.Equal(got[0].Lapsed, want) {
		t.Errorf("Affected()[0].Lapsed = %+v, want %+v: what the keep rests it on, not D1", got[0].Lapsed, want)
	}
}

func TestAKeepOfAnEntryNotAffectedIsAllowed(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), finding(), dec("relies_on", ids("D1")))

	if _, err := w.add(keep("D2", "D1", "F1")); err != nil {
		t.Fatalf("add(keep D2) error = %v, want it taken: grounds may be restated any time", err)
	}
}

func TestAKeepChangesNothingElseAboutTheEntry(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	before := w.history(w.state(), "D2")

	w.must(keep("D2", "D3"))

	after := w.history(w.state(), "D2")
	if !slices.Equal(after.Entry.ReliesOn, before.Entry.ReliesOn) {
		t.Errorf("D2's relies_on after a keep = %v, want %v as it was made", after.Entry.ReliesOn, before.Entry.ReliesOn)
	}
	if after.Area != before.Area || after.Force.InForce != before.Force.InForce || after.Force.Head != before.Force.Head {
		t.Errorf("D2 after a keep: area %s, in force %t, head %s; want %s, %t, %s as before",
			after.Area, after.Force.InForce, after.Force.Head, before.Area, before.Force.InForce, before.Force.Head)
	}
}

func TestAnEntrysHistoryListsItsKeepsInOrder(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	w.must(keep("D2", "F1"), keep("D2", "D3", "F1"))

	got := w.history(w.state(), "D2").Keeps

	if len(got) != 2 || !slices.Equal(got[0].ReliesOn, ids2("F1")) || !slices.Equal(got[1].ReliesOn, ids2("D3", "F1")) {
		t.Errorf("History(D2).Keeps = %+v, want the keep on F1, then the keep on D3 and F1", got)
	}
}

func TestWhatReliesOnAnEntryFollowsTheLatestKeep(t *testing.T) {
	w := newWorld(t)
	supersededGround(w)
	w.must(keep("D2", "D3"))
	s := w.state()

	if got := reliantIDs(w.history(s, "D1").ReliedOnBy); len(got) != 0 {
		t.Errorf("History(D1).ReliedOnBy = %v, want nothing: D2's keep rests it on D3 now", got)
	}
	if got := reliantIDs(w.history(s, "D3").ReliedOnBy); !slices.Equal(got, ids2("D2", "D4")) {
		t.Errorf("History(D3).ReliedOnBy = %v, want [D2 D4], in the order made", got)
	}
}

func reliantIDs(list []Reliant) []ID {
	out := make([]ID, len(list))
	for i, r := range list {
		out[i] = r.ID
	}
	return out
}

func TestAKeepGroundsAnEntryMadeWithoutReliesOn(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec(),     // D1, resting on nothing
		finding(), // F1
		keep("D1", "F1"),
	)
	if got := reliantIDs(w.history(w.state(), "F1").ReliedOnBy); !slices.Equal(got, ids2("D1")) {
		t.Errorf("History(F1).ReliedOnBy = %v, want [D1]: the keep rests D1 on F1", got)
	}

	w.must(finding("replaces", ids("F1"), "reason", "new-fact")) // F2

	got := w.state().Affected()
	if len(got) != 1 || got[0].History.Entry.ID != "D1" || !slices.Equal(got[0].Lapsed, []Lapsed{{ID: "F1", ReplacedBy: "F2", Head: "F2"}}) {
		t.Errorf("Affected() = %v, want D1 relying on F1, replaced by F2", AffectedIDs(got))
	}
}

// Claude's keep of its own call is judged as the record stood when Claude
// made it, so a person agreeing the call after leaves the keep standing.
func TestClaudesKeepOfItsCallStandsOnceAPersonAgreesTheCall(t *testing.T) {
	w := newWorld(t)
	w.must(dec("by", "Claude"), finding(), keep("D1", "F1").with("by", "Claude"), change("agree", "ids", ids("D1")))
	s := w.state()
	kept := s.Lines()[2]

	if got := s.Speaks(kept); len(got) != 0 {
		t.Errorf("Speaks(Claude's keep of D1, agreed after it) = %v, want none", got)
	}
}

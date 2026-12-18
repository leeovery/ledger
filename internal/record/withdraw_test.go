package record

import (
	"bytes"
	"slices"
	"testing"
)

func withdrawal(id string) obj {
	return change("withdraw", "id", id, "why", "Recorded before it was settled.")
}

func TestAddRefusesAWithdraw(t *testing.T) {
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
			entry: withdrawal("D1").with("id", nil),
			want:  "new entry: missing id",
		},
		{
			name:  "no why",
			given: []obj{dec()},
			entry: withdrawal("D1").with("why", nil),
			want:  "new entry: missing why",
		},
		{
			name:  "no said",
			given: []obj{dec()},
			entry: withdrawal("D1").with("said", nil),
			want:  "new entry: missing said",
		},
		{
			name:  "a field it doesn't take",
			given: []obj{dec()},
			entry: withdrawal("D1").with("ids", ids("D1")),
			want:  "new entry: unknown field ids on a withdraw",
		},
		{
			name:  "a date, which add gives",
			given: []obj{dec()},
			entry: withdrawal("D1").with("date", "2026-12-01"),
			want:  "new entry: date is given, but add gives it",
		},

		// what it withdraws
		{
			name:  "an entry that doesn't exist",
			given: []obj{dec()},
			entry: withdrawal("D9"),
			want:  "new entry: withdrawing D9, which does not exist",
		},
		{
			name:  "a research report",
			entry: withdrawal("R6"),
			want:  "new entry: withdrawing R6, which does not exist",
		},
		{
			name:  "a decision replaced",
			given: []obj{dec(), dec("replaces", ids("D1"), "reason", "changed-mind")},
			entry: withdrawal("D1"),
			want:  "new entry: withdrawing D1, which is no longer in force, replaced by D2: a withdraw names an entry in force or open",
		},
		{
			name:  "a finding replaced",
			given: []obj{finding(), finding("replaces", ids("F1"), "reason", "new-fact")},
			entry: withdrawal("F1"),
			want:  "new entry: withdrawing F1, which is no longer in force, replaced by F2: a withdraw names an entry in force or open",
		},
		{
			name:  "a question answered",
			given: []obj{dec(), question(), change("answer", "id", "Q1", "decision", "D1")},
			entry: withdrawal("Q1"),
			want:  "new entry: withdrawing Q1, which is answered: a withdraw names an entry in force or open",
		},
		{
			name:  "a question dropped",
			given: []obj{question(), change("answer", "id", "Q1", "dropped", "moot")},
			entry: withdrawal("Q1"),
			want:  "new entry: withdrawing Q1, which is answered: a withdraw names an entry in force or open",
		},
		{
			name:  "an experiment done",
			given: []obj{designed("status", "done", "results", "heard")},
			entry: withdrawal("E1"),
			want:  "new entry: withdrawing E1, which is done: a withdraw names an entry in force or open",
		},
		{
			name:  "an experiment dropped",
			given: []obj{exp("status", "dropped", "why", "moot")},
			entry: withdrawal("E1"),
			want:  "new entry: withdrawing E1, which is dropped: a withdraw names an entry in force or open",
		},
		{
			name:  "a decision withdrawn",
			given: []obj{dec(), withdrawal("D1")},
			entry: withdrawal("D1"),
			want:  "new entry: withdrawing D1, which is withdrawn: a withdraw names an entry in force or open",
		},
		{
			name:  "a question withdrawn",
			given: []obj{question(), withdrawal("Q1")},
			entry: withdrawal("Q1"),
			want:  "new entry: withdrawing Q1, which is withdrawn: a withdraw names an entry in force or open",
		},

		// who withdraws it
		{
			name:  "Claude withdrawing a person's decision",
			given: []obj{dec()},
			entry: withdrawal("D1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and D1 is Lee's: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing a call agreed when made",
			given: []obj{dec("by", "Claude", "agreed", ids("Lee"))},
			entry: withdrawal("D1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and D1 is agreed by Lee: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing a call agreed later",
			given: []obj{dec("by", "Claude"), change("agree", "by", "Dalia", "ids", ids("D1"))},
			entry: withdrawal("D1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and D1 is agreed by Dalia: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing one of the people's decisions",
			given: []obj{dec("by", "Dalia")},
			entry: withdrawal("D1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and D1 is Dalia's: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing a person's question",
			given: []obj{question()},
			entry: withdrawal("Q1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and Q1 is Lee's: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing a person's finding",
			given: []obj{finding("by", "Lee")},
			entry: withdrawal("F1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and F1 is Lee's: someone other than Claude withdraws it",
		},
		{
			name:  "Claude withdrawing a person's experiment",
			given: []obj{exp("by", "Dalia")},
			entry: withdrawal("E1").with("by", "Claude"),
			want:  "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and E1 is Dalia's: someone other than Claude withdraws it",
		},
		{
			name:  "someone who isn't one of the people, nor Claude",
			given: []obj{dec()},
			entry: withdrawal("D1").with("by", "Natasha"),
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

func TestWhoMayWithdrawAnEntry(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
		entry obj
	}{
		{"a person withdrawing their own decision", []obj{dec()}, withdrawal("D1")},
		{"a person withdrawing Claude's call", []obj{dec("by", "Claude")}, withdrawal("D1")},
		{"a person withdrawing an agreed call", []obj{dec("by", "Claude", "agreed", ids("Lee"))}, withdrawal("D1")},
		{"a person withdrawing another's decision", []obj{dec("by", "Dalia")}, withdrawal("D1")},
		{"a person withdrawing a decision another agreed", []obj{dec("by", "Claude", "agreed", ids("Lee"))}, withdrawal("D1").with("by", "Dalia")},
		{"a person withdrawing another's decision a third agreed", []obj{dec("by", "Dalia", "agreed", ids("Lee"))}, withdrawal("D1").with("by", "Dalia")},
		{"Claude withdrawing a call of Claude's own", []obj{dec("by", "Claude")}, withdrawal("D1").with("by", "Claude")},
		{"one of the people withdrawing Claude's call", []obj{dec("by", "Claude")}, withdrawal("D1").with("by", "Dalia")},
		{"one of the people withdrawing their own decision", []obj{dec("by", "Dalia")}, withdrawal("D1").with("by", "Dalia")},
		{"Claude withdrawing a question of Claude's own", []obj{question("by", "Claude")}, withdrawal("Q1").with("by", "Claude")},
		{"Claude withdrawing a finding of Claude's own", []obj{finding()}, withdrawal("F1").with("by", "Claude")},
		{"Claude withdrawing an experiment of Claude's own, planned", []obj{exp()}, withdrawal("E1").with("by", "Claude")},
		{"a person withdrawing Claude's finding", []obj{finding()}, withdrawal("F1")},
		{"one of the people withdrawing an experiment running", []obj{designed(), progress("running")}, withdrawal("E1").with("by", "Dalia")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			e, err := w.add(tt.entry)

			if err != nil {
				t.Fatalf("add(%s) error = %v", tt.entry.json(t), err)
			}
			if e.Type != TypeWithdraw || e.Date != DateOf(today) {
				t.Errorf("add(%s) = %s dated %s, want a withdraw dated %s", tt.entry.json(t), e.Type, e.Date, DateOf(today))
			}
		})
	}
}

func TestLaterEntriesRefuseAWithdrawnEntryWhereTheyNeedALiveOne(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
		entry obj
		want  string
	}{
		{
			name:  "a decision replacing it",
			given: []obj{dec(), withdrawal("D1")},
			entry: dec("replaces", ids("D1"), "reason", "changed-mind"),
			want:  "new entry: replaces D1, which is withdrawn, with nothing in its place",
		},
		{
			name:  "a decision updating it",
			given: []obj{dec(), withdrawal("D1")},
			entry: dec("updates", ids("D1")),
			want:  "new entry: updates D1, which is withdrawn, with nothing in its place",
		},
		{
			name:  "a finding replacing it",
			given: []obj{finding(), withdrawal("F1")},
			entry: finding("replaces", ids("F1"), "reason", "new-fact"),
			want:  "new entry: replaces F1, which is withdrawn, with nothing in its place",
		},
		{
			name:  "a keep of it",
			given: []obj{dec(), finding(), withdrawal("D1")},
			entry: keep("D1", "F1"),
			want:  "new entry: keeping D1, which is withdrawn: a keep names an entry in force or open",
		},
		{
			name:  "a keep resting on it",
			given: []obj{dec(), finding(), withdrawal("F1")},
			entry: keep("D1", "F1"),
			want:  "new entry: relies on F1, which is withdrawn: a keep rests on entries in force or open",
		},
		{
			name:  "an answer to it",
			given: []obj{dec(), question(), withdrawal("Q1")},
			entry: change("answer", "id", "Q1", "decision", "D1"),
			want:  "new entry: an answer to Q1, which is withdrawn: an answer closes an open question",
		},
		{
			name:  "an answer naming it",
			given: []obj{dec(), question(), withdrawal("D1")},
			entry: change("answer", "id", "Q1", "decision", "D1"),
			want:  "new entry: answered by D1, which is withdrawn, with nothing in its place",
		},
		{
			name:  "an answer naming it among decisions in force",
			given: []obj{dec(), dec(), question(), withdrawal("D2")},
			entry: change("answer", "id", "Q1", "decisions", ids("D1", "D2")),
			want:  "new entry: answered by D2, which is withdrawn, with nothing in its place",
		},
		{
			name:  "a progress moving it on",
			given: []obj{designed(), withdrawal("E1")},
			entry: progress("running"),
			want:  "new entry: E1 is withdrawn, so it can't become running",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			_, err := w.add(tt.entry)

			if err == nil || err.Error() != tt.want {
				t.Errorf("add(%s) error = %v,\nwant %s", tt.entry.json(t), err, tt.want)
			}
		})
	}
}

// A branch's answer can land after the default branch's withdraw of what it
// names once rebased, so replay holds the line to the rule, not only add.
func TestReplayRefusesAnAnswerNamingADecisionWithdrawnBeforeIt(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), question(), withdrawal("D1"))
	w.raw(change("answer", "id", "Q1", "decision", "D1").with("date", "2026-12-11"))

	_, err := Loader{Log: w.log, Rules: w.rules}.Load(t.Context())

	if want := ".ledger/record.jsonl:4: answered by D1, which is withdrawn, with nothing in its place"; err == nil || err.Error() != want {
		t.Errorf("Load() error = %v, want %q", err, want)
	}
}

func TestAnAnswerMayNameADecisionWithdrawnAfterIt(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), question(), change("answer", "id", "Q1", "decision", "D1"), withdrawal("D1"))

	if s := w.state(); !s.Open("Q1") {
		t.Errorf("Q1 closed, want it open again: its answer came before D1 was withdrawn")
	}
}

func TestAWithdrawnEntryIsNeitherInForceNorOpen(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
		id    ID
	}{
		{"a decision", []obj{dec()}, "D1"},
		{"a question", []obj{question()}, "Q1"},
		{"a finding", []obj{finding()}, "F1"},
		{"an experiment running", []obj{designed(), progress("running")}, "E1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)
			w.must(withdrawal(string(tt.id)))
			s := w.state()

			if s.Live(tt.id) || s.InForce(tt.id) || s.Open(tt.id) || !s.Withdrawn(tt.id) {
				t.Errorf("%s withdrawn: live %t, in force %t, open %t, withdrawn %t; want only withdrawn",
					tt.id, s.Live(tt.id), s.InForce(tt.id), s.Open(tt.id), s.Withdrawn(tt.id))
			}
			h := w.history(s, tt.id)
			if h.Withdrawal == nil || h.Withdrawal.Type != TypeWithdraw || h.Withdrawal.Why != "Recorded before it was settled." {
				t.Errorf("History(%s).Withdrawal = %+v, want the withdraw entry", tt.id, h.Withdrawal)
			}
		})
	}
}

func TestWithdrawingAReplacementBringsBackWhatItReplaced(t *testing.T) {
	tests := []struct {
		name      string
		given     []obj
		withdrawn string
		back      ID // in force again
		replaced  ID // still replaced, by what is back
	}{
		{
			name:      "a decision",
			given:     []obj{dec(), dec("replaces", ids("D1"), "reason", "changed-mind")},
			withdrawn: "D2",
			back:      "D1",
		},
		{
			name:      "a finding",
			given:     []obj{finding(), finding("replaces", ids("F1"), "reason", "new-fact")},
			withdrawn: "F2",
			back:      "F1",
		},
		{
			name: "the end of a line of replacements",
			given: []obj{
				dec(),
				dec("replaces", ids("D1"), "reason", "changed-mind"),
				dec("replaces", ids("D2"), "reason", "changed-mind"),
			},
			withdrawn: "D3",
			back:      "D2",
			replaced:  "D1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			w.must(withdrawal(tt.withdrawn))

			s := w.state()
			f := w.history(s, tt.back).Force
			if !f.InForce || f.ReplacedBy != nil || f.Head != tt.back {
				t.Errorf("%s once %s is withdrawn: in force %t, replaced by %v, head %s; want in force, as if never replaced",
					tt.back, tt.withdrawn, f.InForce, f.ReplacedBy, f.Head)
			}
			if tt.replaced != "" && s.Head(tt.replaced) != tt.back {
				t.Errorf("Head(%s) = %s, want %s, in force again", tt.replaced, s.Head(tt.replaced), tt.back)
			}
		})
	}
}

func TestWhatAWithdrawalBringsBackCanBeReplacedAgain(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec("replaces", ids("D1"), "reason", "changed-mind"), withdrawal("D2"))

	if _, err := w.add(dec("replaces", ids("D1"), "reason", "changed-mind")); err != nil {
		t.Errorf("add(D3 replacing D1) error = %v, want it taken: D1 is in force again", err)
	}
}

func TestAWithdrawnDecisionsUpdatesNoLongerApply(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec("updates", ids("D1")), dec("updates", ids("D1")))

	w.must(withdrawal("D2"))

	f := w.history(w.state(), "D1").Force
	if want := []Updater{{ID: "D3", Head: "D3"}}; !f.InForce || !slices.Equal(f.UpdatedBy, want) {
		t.Errorf("D1 once D2 is withdrawn: in force %t, updated by %+v; want in force, updated by %+v", f.InForce, f.UpdatedBy, want)
	}
}

func TestAQuestionOpensAgainOnceEveryDecisionItsAnswerNamedIsWithdrawn(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec(), // D1
		dec(), // D2
		question(),
		change("answer", "id", "Q1", "decisions", ids("D1", "D2")),
	)

	w.must(withdrawal("D1"))
	if s := w.state(); s.Open("Q1") {
		t.Fatalf("Q1 open once D1 is withdrawn, want it answered: its answer names D2 too, still in force")
	}

	w.must(withdrawal("D2"))
	s := w.state()
	if !s.Open("Q1") || !s.Live("Q1") {
		t.Fatalf("Q1 once D1 and D2 are withdrawn: open %t, want open again", s.Open("Q1"))
	}
	if a := w.history(s, "Q1").Answering; !a.Open || a.Answer != nil {
		t.Errorf("History(Q1).Answering = %+v, want open with no answer", a)
	}
	if want := ids2("Q1"); !slices.Equal(IDsOf(s.Waiting(lee).Questions), want) {
		t.Errorf("Waiting().Questions = %v, want %v", IDsOf(s.Waiting(lee).Questions), want)
	}

	w.must(dec(), change("answer", "id", "Q1", "decision", "D3"))
	if s := w.state(); s.Open("Q1") {
		t.Errorf("Q1 open after a new answer, want it answered by D3")
	}
}

func TestAWithdrawalLeavesAQuestionAnsweredOtherwiseAsItIs(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
	}{
		{"dropped", []obj{dec(), question(), change("answer", "id", "Q1", "dropped", "moot")}},
		{"answered by another decision", []obj{dec(), dec(), question(), change("answer", "id", "Q1", "decision", "D2")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			w.must(withdrawal("D1"))

			if s := w.state(); s.Open("Q1") {
				t.Errorf("Q1 open once D1 is withdrawn, want it as it was")
			}
		})
	}
}

func TestWhatRestsOnAWithdrawnEntryIsAffected(t *testing.T) {
	tests := []struct {
		name  string
		given []obj
	}{
		{"through its relies_on", []obj{finding(), dec("relies_on", ids("F1"))}},
		{"through a keep", []obj{finding(), dec(), keep("D1", "F1")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(tt.given...)

			w.must(withdrawal("F1"))

			got := w.state().Affected()
			if len(got) != 1 || got[0].History.Entry.ID != "D1" || !slices.Equal(got[0].Lapsed, []Lapsed{{ID: "F1", Withdrawn: true}}) {
				t.Errorf("Affected() = %+v, want D1 relying on F1, withdrawn", got)
			}
		})
	}
}

func TestAnEntryAffectedByAWithdrawalLeavesTheFlagAsByAReplacement(t *testing.T) {
	tests := []struct {
		name  string
		after obj
	}{
		{"kept on what stands", keep("D1", "F2")},
		{"replaced", dec("replaces", ids("D1"), "reason", "changed-mind")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(finding(), finding("text", "Another."), dec("relies_on", ids("F1")), withdrawal("F1"))

			w.must(tt.after)

			if got := w.state().Affected(); len(got) != 0 {
				t.Errorf("Affected() = %v, want nothing", AffectedIDs(got))
			}
		})
	}
}

func TestWithdrawingAReplacementSettlesWhatRestedOnWhatItReplaced(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec("relies_on", ids("D1")), dec("replaces", ids("D1"), "reason", "changed-mind"))

	w.must(withdrawal("D3"))

	if got := w.state().Affected(); len(got) != 0 {
		t.Errorf("Affected() = %v, want nothing: D1 is in force again", AffectedIDs(got))
	}
}

func TestTheReadsLeaveAWithdrawnEntryOut(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("by", "Claude"), // D1, Claude's call
		dec(),               // D2
		question(),          // Q1, for Lee
		finding(),
		designed(), // E1, running
		progress("running"),
		withdrawal("D1"),
		withdrawal("Q1"),
		withdrawal("F1"),
		withdrawal("E1"),
	)
	s := w.state()

	if got := s.Totals(); !slices.Equal(got[0].IDs, ids2("D2")) || len(got[1].IDs)+len(got[2].IDs)+len(got[3].IDs) != 0 {
		t.Errorf("Totals() = %+v, want D2 alone", got)
	}
	v, err := s.AreaView("ipad")
	if err != nil {
		t.Fatal(err)
	}
	var shown []ID
	for _, p := range v.Parts {
		shown = append(shown, IDsOf(p.Entries)...)
	}
	if !slices.Equal(shown, ids2("D2")) {
		t.Errorf("AreaView(ipad) shows %v, want D2 alone: an experiment withdrawn is left out at any status", shown)
	}
	listed, err := s.List(Filter{})
	if err != nil || !slices.Equal(IDsOf(listed), ids2("D2")) {
		t.Errorf("List() = %v, %v; want D2 alone", IDsOf(listed), err)
	}
	if got := s.Waiting(lee); len(got.Questions) != 0 || len(got.Calls) != 0 {
		t.Errorf("Waiting() = questions %v, calls %v; want neither", IDsOf(got.Questions), IDsOf(got.Calls))
	}
	words := Words{"media"}
	if got := s.Search(Query{Words: words}); len(got) != 0 {
		t.Errorf("Search(media) = %v, want nothing: F1 is withdrawn", IDsOf(got))
	}
	if got := s.Search(Query{Words: words, All: true}); !slices.Equal(IDsOf(got), ids2("F1", "E1")) {
		t.Errorf("Search(media, all) = %v, want [F1 E1]", IDsOf(got))
	}
}

// A record from before D8ueut may hold Claude's keep or withdrawal of a
// person's entry, which add then took: it still replays, and only a new
// entry is held to who may keep or withdraw.
func TestARecordHoldingClaudesKeepAndWithdrawalOfAPersonsQuestionLoads(t *testing.T) {
	w := newWorld(t)
	made := func(o obj, id string) obj { return o.with("id", id, "date", "2026-12-01") }
	byClaude := func(o obj) obj { return o.with("by", "Claude", "with", string(lee), "date", "2026-12-01") }
	w.raw(made(question("by", string(lee)), "Q1"))
	w.raw(made(question("by", string(lee)), "Q2"))
	w.raw(made(finding(), "F1").with("with", string(lee)))
	w.raw(byClaude(keep("Q1", "F1")))
	w.raw(byClaude(withdrawal("Q2")))

	s := w.state()

	if !s.Withdrawn("Q2") {
		t.Errorf("Load() of a record holding Claude's withdrawal of Lee's Q2: Q2 withdrawn = false, want true")
	}
	_, err := w.add(withdrawal("Q1").with("by", "Claude"))
	if want := "new entry: a withdrawal by Claude names only an entry of Claude's own that no one agreed, and Q1 is Lee's: someone other than Claude withdraws it"; errText(err) != want {
		t.Errorf("add(Claude's withdrawal of Lee's Q1) after the record loaded: error = %v, want %s", err, want)
	}
}

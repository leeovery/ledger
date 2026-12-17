package record

import (
	"reflect"
	"slices"
	"testing"
)

// standings is a record holding an entry in each standing the reads tell
// apart, in areas ipad, engine and keys.
func standings(t *testing.T) *State {
	t.Helper()
	w := newWorld(t)
	w.must(
		dec("title", "One key"), // D1, replaced by D2, then D8
		dec("title", "The globe key", "replaces", ids("D1"), "reason", "changed-mind"),
		dec("by", "Claude", "title", "Hold it", "relies_on", ids("D1")), // D3, Claude's call, affected
		dec("by", "Claude", "agreed", []string{"Lee"}, "title", "Agreed when made"),
		dec("by", "Claude", "title", "Agreed later", "why", "Lee nodded"), // D5
		change("agree", "ids", ids("D5")),
		dec("by", "Claude", "title", "A call replaced", "area", "engine"), // D6
		dec("title", "The owner's instead", "area", "engine", "replaces", ids("D6"), "reason", "was-wrong"),
		dec("title", "Any key", "replaces", ids("D2"), "reason", "new-fact", "rules_out", ids("a pedal")), // D8
		question("text", "Which key?"),                                                                    // Q1, open, for Lee
		question("text", "What does Dalia's keyboard send?", "for", "Dalia"),
		question("text", "Toggle?", "relies_on", ids("D8")), // Q3, answered
		change("answer", "id", "Q3", "decision", "D8"),
		question("text", "Media keys?", "for", "Dalia"), // Q4, handed to Lee
		change("assign", "ids", ids("Q4"), "for", "Lee"),
		change("note", "by", "Claude", "id", "Q1", "text", "Leaning to the Globe key"),
		finding("text", "The globe key reaches Fumi."), // F1
		finding("text", "Every key reaches Fumi.", "replaces", ids("F1"), "reason", "new-fact"),
		question("text", "Is it fast?", "relies_on", ids("F1", "D8")), // Q5, affected
		designed("title", "Planned"),                                  // E1
		designed("title", "Running", "area", "keys"),                  // E2
		progress("running", "id", "E2"),
		designed("title", "Done", "area", "keys"), // E3
		progress("running", "id", "E3"),
		progress("done", "id", "E3", "results", "twenty presses arrived"),
		designed("title", "Dropped", "area", "keys"), // E4
		progress("dropped", "id", "E4", "why", "the audio moved"),
		question("text", "A pedal?"), // Q6, dropped
		change("answer", "id", "Q6", "dropped", "No one asked for a pedal."),
		change("note", "by", "Claude", "id", "D8", "text", "Built in internal/keys/any.go"),
	)
	return w.state()
}

func TestLive(t *testing.T) {
	tests := []struct {
		name string
		id   ID
		want bool
	}{
		{"a decision in force", "D8", true},
		{"a decision replaced", "D1", false},
		{"a finding in force", "F2", true},
		{"a finding replaced", "F1", false},
		{"an open question", "Q1", true},
		{"an answered question", "Q3", false},
		{"a dropped question", "Q6", false},
		{"a planned experiment", "E1", true},
		{"a running experiment", "E2", true},
		{"a done experiment", "E3", false},
		{"a dropped experiment", "E4", false},
		{"an id never made", "D99", false},
	}
	s := standings(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := s.Live(tt.id); got != tt.want {
				t.Errorf("Live(%s) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   []ID
	}{
		{"every entry, in the order made", Filter{},
			ids2("D1", "D2", "D3", "D4", "D5", "D6", "D7", "D8", "Q1", "Q2", "Q3", "Q4", "F1", "F2", "Q5", "E1", "E2", "E3", "E4", "Q6")},
		{"a kind", Filter{Kind: "F"}, ids2("F1", "F2")},
		{"an area", Filter{Area: "keys"}, ids2("E2", "E3", "E4")},
		{"what is in force or open", Filter{Live: true}, ids2("D3", "D4", "D5", "D7", "D8", "Q1", "Q2", "Q4", "F2", "Q5", "E1", "E2")},
		{"questions for someone now, answered or not", Filter{For: lee}, ids2("Q1", "Q3", "Q4", "Q5", "Q6")},
		{"experiments of a status", Filter{Status: StatusDone}, ids2("E3")},
		{"Claude's calls in force not agreed", Filter{Unagreed: true}, ids2("D3")},
		{"filters together", Filter{Kind: "Q", Live: true, For: lee}, ids2("Q1", "Q4", "Q5")},
		{"filters no entry meets", Filter{Kind: "D", Status: StatusDone}, nil},
	}
	s := standings(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.List(tt.filter)

			if err != nil {
				t.Fatalf("List(%+v) error = %v", tt.filter, err)
			}
			if !slices.Equal(IDsOf(got), tt.want) {
				t.Errorf("List(%+v) = %v, want %v", tt.filter, IDsOf(got), tt.want)
			}
		})
	}
}

// No order of the ids' numbers or text would give the log's own.
func TestReadsOrderEntriesByTheirPlaceInTheLog(t *testing.T) {
	w := newWorld(t)
	for _, id := range []string{"D7k2mx", "D12", "D3abcd", "D2", "D23456"} {
		w.raw(dec("id", id, "date", "2026-12-01"))
	}
	s := w.state()
	want := ids2("D7k2mx", "D12", "D3abcd", "D2", "D23456")

	listed, err := s.List(Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if !slices.Equal(IDsOf(listed), want) {
		t.Errorf("List() = %v, want %v, as the log holds them", IDsOf(listed), want)
	}
	if got := summaries(s.Overview(lee).Areas); !sameSummaries(got, []summary{{"ipad", [][]ID{want, nil, nil, nil}}}) {
		t.Errorf("Overview() areas = %v, want the decisions %v, as the log holds them", got, want)
	}
}

func TestListRefuses(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   string
	}{
		{"an area no entry is in", Filter{Area: "iPad"}, `no entry is in area "iPad": the areas are engine, ipad and keys`},
	}
	s := standings(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.List(tt.filter)

			if err == nil || err.Error() != tt.want {
				t.Errorf("List(%+v) error = %v, want %q", tt.filter, err, tt.want)
			}
		})
	}
}

func TestListOfAnEmptyRecordRefusesAnyArea(t *testing.T) {
	s := newWorld(t).state()

	_, err := s.List(Filter{Area: "ipad"})

	if want := `no entry is in area "ipad": the record has no entries`; err == nil || err.Error() != want {
		t.Errorf("List(area ipad) error = %v, want %q", err, want)
	}
}

func TestWaiting(t *testing.T) {
	w := standings(t).Waiting(lee)

	if w.On != lee {
		t.Errorf("Waiting(%s) on = %s, want them", lee, w.On)
	}
	if want := ids2("Q1", "Q4", "Q5"); !slices.Equal(IDsOf(w.Questions), want) {
		t.Errorf("Waiting(%s) questions = %v, want %v: open, and for them now", lee, IDsOf(w.Questions), want)
	}
	if want := ids2("D3"); !slices.Equal(IDsOf(w.Calls), want) {
		t.Errorf("Waiting(%s) calls = %v, want %v: Claude's, made in their sessions, in force, not agreed", lee, IDsOf(w.Calls), want)
	}
	if want := ids2("D3", "Q5"); !slices.Equal(AffectedIDs(w.Affected), want) {
		t.Errorf("Waiting() affected = %v, want %v", AffectedIDs(w.Affected), want)
	}
}

func TestWaitingIsEachPersonsOwn(t *testing.T) {
	w := newWorld(t)
	w.must(question(), dec("by", "Claude"))
	w.keyboard = dalia
	w.must(question(), dec("by", "Claude"), question("for", "Lee"))
	s := w.state()

	for _, tt := range []struct {
		who              Person
		questions, calls []ID
	}{
		{lee, ids2("Q1", "Q3"), ids2("D1")},
		{dalia, ids2("Q2"), ids2("D2")},
	} {
		got := s.Waiting(tt.who)
		if !slices.Equal(IDsOf(got.Questions), tt.questions) || !slices.Equal(IDsOf(got.Calls), tt.calls) {
			t.Errorf("Waiting(%s) = questions %v, calls %v; want %v and %v", tt.who, IDsOf(got.Questions), IDsOf(got.Calls), tt.questions, tt.calls)
		}
	}
}

func TestListByWhomAQuestionAsks(t *testing.T) {
	w := newWorld(t)
	w.must(question("ask", "counsel"), question(), question(), change("assign", "ids", ids("Q3"), "for", "Dalia", "ask", "counsel"))
	s := w.state()

	got, err := s.List(Filter{Ask: counsel})

	if want := ids2("Q1", "Q3"); err != nil || !slices.Equal(IDsOf(got), want) {
		t.Errorf("List(ask %s) = %v, %v; want %v", counsel, IDsOf(got), err, want)
	}
}

func TestAffected(t *testing.T) {
	w := newWorld(t)
	w.must(
		finding(), // F1, replaced by F2
		finding("replaces", ids("F1"), "reason", "new-fact"),
		dec(), // D1, replaced by D2, then D3
		dec("replaces", ids("D1"), "reason", "changed-mind"),
		dec("title", "replaces what it relies on, in turn", "replaces", ids("D2"), "reason", "changed-mind", "relies_on", ids("D1")), // D3
		dec("title", "relies on what stands", "relies_on", ids("D3")),                                                                // D4
		dec("title", "relies on what fell", "relies_on", ids("D3", "D1", "D2", "F1")),                                                // D5
		dec("title", "out of force, though it relies on what fell", "relies_on", ids("D1")),                                          // D6
		dec("replaces", ids("D6"), "reason", "was-wrong"),                                                                            // D7
		dec("title", "replaces what it relies on", "replaces", ids("D7"), "reason", "changed-mind", "relies_on", ids("D7")),          // D8
		question("relies_on", ids("D2")),                                                                                             // Q1, dropped
		change("answer", "id", "Q1", "dropped", "moot"),
		designed("relies_on", ids("F1")), // E1, planned
	)

	got := w.state().Affected()

	want := []struct {
		id     ID
		lapsed []Lapsed
	}{
		{"D5", []Lapsed{{ID: "D1", ReplacedBy: "D2", Head: "D3"}, {ID: "D2", ReplacedBy: "D3", Head: "D3"}, {ID: "F1", ReplacedBy: "F2", Head: "F2"}}},
		{"E1", []Lapsed{{ID: "F1", ReplacedBy: "F2", Head: "F2"}}},
	}
	if len(got) != len(want) {
		t.Fatalf("Affected() = %v, want %d entries", AffectedIDs(got), len(want))
	}
	for i, a := range got {
		if a.History.Entry.ID != want[i].id || !slices.Equal(a.Lapsed, want[i].lapsed) {
			t.Errorf("Affected()[%d] = %s relying on %+v, want %s relying on %+v", i, a.History.Entry.ID, a.Lapsed, want[i].id, want[i].lapsed)
		}
	}
}

func TestOverview(t *testing.T) {
	o := standings(t).Overview(lee)

	want := []summary{
		{"engine", [][]ID{ids2("D7"), nil, nil, nil}},
		{"ipad", [][]ID{ids2("D3", "D4", "D5", "D8"), ids2("Q1", "Q2", "Q4", "Q5"), ids2("F2"), nil}},
		{"keys", [][]ID{nil, nil, nil, ids2("E2")}},
	}
	if got := summaries(o.Areas); !sameSummaries(got, want) {
		t.Errorf("Overview() areas = %v, want %v: by kind, in force or open, experiments running", got, want)
	}
	if !slices.Equal(IDsOf(o.Waiting.Questions), ids2("Q1", "Q4", "Q5")) {
		t.Errorf("Overview() waiting questions = %v, want what Waiting() gives", IDsOf(o.Waiting.Questions))
	}
}

func TestOverviewFollowsARetag(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec(), retag("ids", ids("D2")))

	o := w.state().Overview(lee)

	want := []summary{{"engine", [][]ID{ids2("D2"), nil, nil, nil}}, {"ipad", [][]ID{ids2("D1"), nil, nil, nil}}}
	if got := summaries(o.Areas); !sameSummaries(got, want) {
		t.Errorf("Overview() areas = %v, want %v", got, want)
	}
}

// The parts of an area follow the kinds table, so a kind it gains shows in
// them with no more code.
func TestOverviewAndAreaViewFollowTheKindsTable(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), question())
	s := w.state()

	o := s.Overview(lee)
	v, err := s.AreaView("ipad")
	if err != nil {
		t.Fatalf("AreaView(ipad) error = %v", err)
	}

	want := DefaultKinds().All()
	var summaryKinds, viewKinds []Kind
	for _, p := range o.Areas[0].Parts {
		summaryKinds = append(summaryKinds, p.Kind)
	}
	for _, p := range v.Parts {
		viewKinds = append(viewKinds, p.Kind)
	}
	if !reflect.DeepEqual(summaryKinds, want) || !reflect.DeepEqual(viewKinds, want) {
		t.Errorf("Overview() parts %v, AreaView() parts %v; want the table's, %v", summaryKinds, viewKinds, want)
	}
}

func TestAreaView(t *testing.T) {
	s := standings(t)

	ipad, err := s.AreaView("ipad")
	if err != nil {
		t.Fatalf("AreaView(ipad) error = %v", err)
	}
	keys, _ := s.AreaView("keys")

	if got, want := viewIDs(ipad), [][]ID{ids2("D3", "D4", "D5", "D8"), ids2("Q1", "Q2", "Q4", "Q5"), ids2("F2"), ids2("E1")}; !sameIDLists(got, want) {
		t.Errorf("AreaView(ipad) = %v, want %v: in force or open, experiments at any status", got, want)
	}
	if got, want := viewIDs(keys), [][]ID{nil, nil, nil, ids2("E2", "E3", "E4")}; !sameIDLists(got, want) {
		t.Errorf("AreaView(keys) = %v, want %v", got, want)
	}
}

func TestAreaViewRefusesAnAreaNoEntryIsIn(t *testing.T) {
	_, err := standings(t).AreaView("pedals")

	if want := `no entry is in area "pedals": the areas are engine, ipad and keys`; err == nil || err.Error() != want {
		t.Errorf("AreaView(pedals) error = %v, want %q", err, want)
	}
}

func TestSearch(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		all   bool
		want  []ID
	}{
		{"a word, in any case", []string{"GLOBE"}, false, ids2("Q1")},
		{"a word in what is no longer in force, with all", []string{"globe"}, true, ids2("D2", "Q1", "F1")},
		{"every word, not any", []string{"key", "which"}, false, ids2("Q1")},
		{"words given together", []string{"which  key"}, false, ids2("Q1")},
		{"part of a word", []string{"keyboar"}, false, ids2("Q2")},
		{"a why", []string{"nodded"}, false, ids2("D5")},
		{"what a decision rules out", []string{"a pedal"}, false, ids2("D8")},
		{"a question's notes", []string{"leaning"}, false, ids2("Q1")},
		{"a decision's notes", []string{"internal/keys"}, false, ids2("D8")},
		{"an answer's drop", []string{"asked"}, true, ids2("Q6")},
		{"an experiment's progress", []string{"presses"}, true, ids2("E3")},
		{"an experiment's own text", []string{"every press"}, false, ids2("E1", "E2")},
		{"not an id", []string{"D1"}, true, nil},
		{"not an area", []string{"engine"}, true, nil},
		{"not a person", []string{"claude"}, true, nil},
	}
	s := standings(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			words, err := ParseWords(tt.words)
			if err != nil {
				t.Fatalf("ParseWords(%q) error = %v", tt.words, err)
			}

			got := s.Search(Query{Words: words, All: tt.all})

			if !slices.Equal(IDsOf(got), tt.want) {
				t.Errorf("Search(%q, all %v) = %v, want %v", tt.words, tt.all, IDsOf(got), tt.want)
			}
		})
	}
}

func TestParseWordsRefusesNoWords(t *testing.T) {
	_, err := ParseWords([]string{" ", ""})

	if want := "search needs a word to look for"; err == nil || err.Error() != want {
		t.Errorf("ParseWords(no words) error = %v, want %q", err, want)
	}
}

func ids2(list ...ID) []ID { return list }

// summary is an area's summary as ids, a list for each kind.
type summary struct {
	area Area
	ids  [][]ID
}

func summaries(list []AreaSummary) []summary {
	out := make([]summary, len(list))
	for i, a := range list {
		out[i].area = a.Area
		for _, p := range a.Parts {
			out[i].ids = append(out[i].ids, p.IDs)
		}
	}
	return out
}

func sameSummaries(a, b []summary) bool {
	return slices.EqualFunc(a, b, func(x, y summary) bool { return x.area == y.area && sameIDLists(x.ids, y.ids) })
}

func viewIDs(v AreaView) [][]ID {
	var out [][]ID
	for _, p := range v.Parts {
		out = append(out, IDsOf(p.Entries))
	}
	return out
}

// sameIDLists reports whether two lists of lists hold the same ids, an empty
// list the same as none.
func sameIDLists(a, b [][]ID) bool {
	return slices.EqualFunc(a, b, func(x, y []ID) bool { return slices.Equal(x, y) })
}

func TestTotalsCountWhatStandsAcrossEveryArea(t *testing.T) {
	got := standings(t).Totals()

	want := [][]ID{ids2("D3", "D4", "D5", "D7", "D8"), ids2("Q1", "Q2", "Q4", "Q5"), ids2("F2"), ids2("E2")}
	var gotIDs [][]ID
	for _, p := range got {
		gotIDs = append(gotIDs, p.IDs)
	}
	if !sameIDLists(gotIDs, want) {
		t.Errorf("Totals() = %v, want %v: by kind, in force or open, experiments running", gotIDs, want)
	}
}

func TestAreaSessionsAreTheSessionFilesTheAreasEntriesName(t *testing.T) {
	w := newWorld(t)
	for _, day := range []Date{"2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05"} {
		w.files.text[Session{Day: day, Person: lee}.Path()] = session
	}
	w.files.text[Session{Day: "2026-12-04", Person: dalia}.Path()] = session
	w.files.text["history/old.md"] = session
	w.files.frozen = []string{"history/"}
	at := func(day string, who Person) obj {
		return obj{"day": day, "person": string(who), "heading": "the-ipad-key"}
	}
	w.must(
		dec(), // D1, said in Lee's of 1 Dec
		dec("area", "engine", "said", at("2026-12-02", lee)),
		question("said", "history/old.md#1-dec-2026/the-ipad-key", "cites", []any{at("2026-12-04", dalia), at("2026-12-04", lee)}), // Q1
		change("note", "said", at("2026-12-05", lee), "id", "Q1", "text", "Still open"),
		dec("said", at("2026-12-03", lee)), // D3, moved to engine
		retag("ids", ids("D3")),
	)

	got, err := w.state().AreaSessions("ipad")

	want := Sessions{leesFirst, {Day: "2026-12-04", Person: lee}, {Day: "2026-12-04", Person: dalia}, {Day: "2026-12-05", Person: lee}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("AreaSessions(ipad) = %v, %v; want %v: said or cited by what the area holds now", got, err, want)
	}
}

func TestAreaSessionsRefuseAnAreaNoEntryIsIn(t *testing.T) {
	_, err := standings(t).AreaSessions("pedals")

	if want := `no entry is in area "pedals": the areas are engine, ipad and keys`; err == nil || err.Error() != want {
		t.Errorf("AreaSessions(pedals) error = %v, want %q", err, want)
	}
}

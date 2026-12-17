package record

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAddGivesEachEntryAnIDOfItsKindAndTodaysDate(t *testing.T) {
	w := newWorld(t)
	var got []string
	for _, o := range []obj{dec(), dec(), question(), exp(), exp(), finding(), change("note", "id", "Q1", "text", "t")} {
		e, err := w.add(o)
		if err != nil {
			t.Fatalf("add(%s) error = %v", o.json(t), err)
		}
		got = append(got, string(e.ID)+" "+string(e.Date))
	}

	want := []string{
		"D1 2026-12-11", "D2 2026-12-11", "Q1 2026-12-11", "E1 2026-12-11", "E2 2026-12-11", "F1 2026-12-11",
		"Q1 2026-12-11", // a note keeps the id of the question it is on
	}
	if !slices.Equal(got, want) {
		t.Errorf("add() gave %q, want %q", got, want)
	}
}

// The test source starts past the log's highest, so a test record of any
// size never walks the held ids, nor meets add's limit on draws.
func TestAddInATestGivesTheNumberPastTheHighestOfItsKind(t *testing.T) {
	w := newWorld(t)
	for n := range 150 {
		w.raw(dec("id", string(newID("D", n+1)), "date", "2026-12-01"))
	}
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01"))

	e, err := w.add(dec())

	if err != nil || e.ID != "D151" {
		t.Errorf("add() after D1 to D150 and D7k2mx = %s, %v; want D151", e.ID, err)
	}
}

func TestAddPassesOverAnIDTheLogHolds(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01"))
	a := w.adder()
	a.NewID = drawing("D7k2mx", "D3abcd")

	e, err := a.Add(t.Context(), dec().json(t))

	if err != nil || e.ID != "D3abcd" {
		t.Errorf("Add() drawing D7k2mx, which the log holds, then D3abcd = %s, %v; want D3abcd", e.ID, err)
	}
}

// add never writes a line the log would then refuse.
func TestAddRefusesWhereEveryIDDrawnIsHeld(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D7k2mx", "date", "2026-12-01"))
	before := bytes.Clone(w.log.text)
	a := w.adder()
	a.NewID = func(p Prefix) ID { return ID(string(p) + "7k2mx") }

	_, err := a.Add(t.Context(), dec().json(t))

	if want := "new entry: no decision id is free after 100 draws: each was one the record holds"; err == nil || err.Error() != want {
		t.Errorf("Add() drawing only D7k2mx, which the log holds, error = %v, want %s", err, want)
	}
	if !bytes.Equal(w.log.text, before) {
		t.Errorf("Add() wrote %q, want the log unchanged", w.log.text[len(before):])
	}
	if e, err := a.Add(t.Context(), question().json(t)); err != nil || e.ID != "Q7k2mx" {
		t.Errorf("Add(question) = %s, %v; want Q7k2mx, as other kinds go on", e.ID, err)
	}
}

func TestAddGivesARandomIDTheRecordReadsBack(t *testing.T) {
	w := newWorld(t)
	a := w.adder()
	a.NewID = RandomID

	e, err := a.Add(t.Context(), question().json(t))

	if err != nil || e.ID.Prefix() != "Q" || !randomPattern.MatchString(string(e.ID)) {
		t.Fatalf("Add(question) with RandomID = %s, %v; want a random id starting Q", e.ID, err)
	}
	if !w.state().Open(e.ID) {
		t.Errorf("after Add(question) = %s, the record replayed holds no open question %s", e.ID, e.ID)
	}
}

// drawing is a source of new ids that gives these in order, then the last
// again.
func drawing(list ...ID) func(Prefix) ID {
	return func(Prefix) ID {
		id := list[0]
		if len(list) > 1 {
			list = list[1:]
		}
		return id
	}
}

func TestAddWritesTheLineInTheFormatsOrder(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec())

	_, err := w.add(dec(
		"origin", obj{"given": "carried", "id": "d-3"},
		"relies_on", ids("D1"),
		"product_wide", true,
		"why", "because",
		"reason", "changed-mind",
		"replaces", ids("D2"),
		"by", "Claude",
		"agreed", ids("Lee"),
	))

	want := `{"type":"decision","id":"D3","date":"2026-12-11","by":"Claude","with":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"},` +
		`"area":"ipad","title":"t","text":"x","why":"because","replaces":["D2"],"reason":"changed-mind",` +
		`"relies_on":["D1"],"agreed":["p4tq8n"],"product_wide":true,"origin":{"given":"carried","id":"d-3"}}` + "\n"
	lines := strings.SplitAfter(string(w.log.text), "\n")
	if err != nil || lines[2] != want {
		t.Errorf("add() = %v, writing %q,\nwant %q", err, lines[2], want)
	}
}

func TestAddEndsALastLineMissingItsNewline(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D1", "date", "2026-12-01"))
	w.log.text = bytes.TrimSuffix(w.log.text, []byte("\n"))

	w.must(dec())

	if got := strings.Count(string(w.log.text), "\n"); got != 2 || len(w.state().Lines()) != 2 {
		t.Errorf("after add(), the log holds %d newlines and %d entries, want 2 and 2: %q", got, len(w.state().Lines()), w.log.text)
	}
}

// TestAddRefusesALineTheLogHoldsAlready makes a retag, then one back, then
// the first again on one day: written, its line would be the first's, read
// as that one entry, and the area would stay where the second put it.
func TestAddRefusesALineTheLogHoldsAlready(t *testing.T) {
	w := newWorld(t)
	w.must(dec("area", "a"), retag("ids", ids("D1"), "area", "b", "why", "w"), retag("ids", ids("D1"), "area", "a", "why", "w"))
	before := bytes.Clone(w.log.text)

	_, err := w.add(retag("ids", ids("D1"), "area", "b", "why", "w"))

	repeated, ok := errors.AsType[*RepeatedLineError](err)
	want := "new entry: line 2 of the log is this line already, and a line written twice is read as one entry"
	if !ok || repeated.Num != 2 || err.Error() != want {
		t.Fatalf("add() of the first retag again = %v; want %q", err, want)
	}
	wantFix := "tell this entry apart by different wording in its why"
	if fix := repeated.Fix(); fix != wantFix {
		t.Errorf("Fix() = %q, want %q", fix, wantFix)
	}
	if !bytes.Equal(w.log.text, before) {
		t.Errorf("add() refused, yet the log changed to %q", w.log.text)
	}
	if _, err := w.add(retag("ids", ids("D1"), "area", "b", "why", "back again")); err != nil {
		t.Errorf("add() of the retag with a different why = %v, want it added", err)
	}
}

// The fix for a repeated line names the wording the entry holds to change,
// and, for an entry with none, a new heading to say it under.
func TestAddSaysHowToTellARepeatedLineApartByWhatItsTypeHolds(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"a note, by its text", change("note", "id", "Q1", "text", "t"), "tell this entry apart by different wording in its text"},
		{"a retag, by its why", retag("ids", ids("Q1"), "why", "w"), "tell this entry apart by different wording in its why"},
		{"an assign, by a new heading", change("assign", "ids", ids("Q1"), "for", "Claude"), "say it under a new heading in today's session file, and name that heading in said"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(question(), tt.entry)

			_, err := w.add(tt.entry)

			repeated, ok := errors.AsType[*RepeatedLineError](err)
			if !ok || repeated.Fix() != tt.want {
				t.Errorf("add() of %v again = %v; want its fix %q", tt.entry, err, tt.want)
			}
		})
	}
}

func TestAddRefusesToAddToARecordThatDoesNotReplay(t *testing.T) {
	w := newWorld(t)
	w.raw(dec("id", "D1", "date", "2026-12-01", "colour", "red"))
	before := bytes.Clone(w.log.text)

	_, err := w.add(dec())

	want := "the record doesn't replay, so nothing can be added until it's mended: .ledger/record.jsonl:1: unknown field colour on a decision"
	if err == nil || err.Error() != want {
		t.Errorf("add() error = %v, want %q", err, want)
	}
	if !bytes.Equal(w.log.text, before) {
		t.Errorf("add() refused, yet the log changed to %q", w.log.text)
	}
}

func TestAQuestionIsForThePersonAtTheKeyboardUnlessGivenOrAssigned(t *testing.T) {
	w := newWorld(t)
	w.keyboard = dalia
	w.must(question(), question("for", "Claude"), question(), change("assign", "ids", ids("Q3"), "for", "Lee"))
	s := w.state()

	got := []Person{s.For("Q1"), s.For("Q2"), s.For("Q3")}

	if want := []Person{dalia, Claude, lee}; !slices.Equal(got, want) {
		t.Errorf("For(Q1, Q2, Q3) = %q, want %q", got, want)
	}
}

func TestAddStoresIDsForNames(t *testing.T) {
	w := newWorld(t)
	w.must(dec("by", "Claude"))

	e, err := w.add(question("by", "dalia", "for", "Lee", "ask", "Counsel", "from", "counsel"))
	if err != nil {
		t.Fatalf("add() error = %v", err)
	}

	got := []string{string(e.By), string(e.For), string(e.Ask), string(e.From)}
	if want := []string{string(dalia), string(lee), string(counsel), string(counsel)}; !slices.Equal(got, want) {
		t.Errorf("add() stored by, for, ask and from as %q, want %q", got, want)
	}
	if line := string(w.log.text); !strings.Contains(line, `"by":"p7dxw2"`) || strings.Contains(line, `"Dalia"`) {
		t.Errorf("the log = %s, want ids alone", line)
	}
}

func TestAddTakesIDsAsGiven(t *testing.T) {
	w := newWorld(t)
	w.must(dec())

	e, err := w.add(change("agree", "by", string(dalia), "ids", ids("D1")))

	if err != nil || e.By != dalia {
		t.Errorf("add() by %s = %q, %v; want it kept", dalia, e.By, err)
	}
}

func TestAddFillsWithOnClaudesEntriesAlone(t *testing.T) {
	w := newWorld(t)
	w.keyboard = dalia

	claudes, err := w.add(dec("by", "Claude"))
	if err != nil {
		t.Fatal(err)
	}
	lees, err := w.add(dec())
	if err != nil {
		t.Fatal(err)
	}

	if claudes.With != dalia || lees.With != "" {
		t.Errorf("add() gave with %q to Claude's and %q to Lee's; want %s and none", claudes.With, lees.With, dalia)
	}
}

func TestAddRefusesWithGiven(t *testing.T) {
	w := newWorld(t)

	_, err := w.add(dec("by", "Claude", "with", string(lee)))

	if want := "new entry: with is given, but add gives it"; err == nil || err.Error() != want {
		t.Errorf("add() error = %v, want %q", err, want)
	}
}

func TestAddRefusesAWordThatNamesNoOne(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"a person no one is", dec("by", "Sam"), "new entry: by names Sam, who isn't one of the people, nor Claude"},
		{"a contact where a person goes", question("for", "counsel"), "new entry: for names counsel, a contact: give one of the people, or Claude, and name the contact in ask or from"},
		{"a contact no one is", question("ask", "accountant"), "new entry: ask names accountant, who isn't one of the contacts"},
		{"a person where a contact goes", dec("from", "Dalia"), "new entry: from names Dalia, one of the people, not a contact: a person is named in by, for or agreed, and a contact, outside Ledger, in ask or from"},
		{"Claude agreeing", dec("by", "Dalia", "agreed", ids("Claude")), "new entry: agreed names Claude, who never agrees a decision: a person agrees Claude's calls"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)

			_, err := w.add(tt.entry)

			if err == nil || err.Error() != tt.want {
				t.Errorf("add(%s) error = %v, want %q", tt.entry.json(t), err, tt.want)
			}
		})
	}
}

func TestAddNamesTheCommandThatAddsWhomANameMissed(t *testing.T) {
	w := newWorld(t)

	_, err := w.add(question("ask", "accountant"))

	unknown, ok := errors.AsType[*UnknownNameError](err)
	if want := "where they're someone outside Ledger whose answer or word the record carries, add them with ledger contact add accountant"; !ok || unknown.Fix() != want {
		t.Errorf("add() error = %v, want an *UnknownNameError fixed by %q", err, want)
	}
}

func TestAddRefusesANameTwoShare(t *testing.T) {
	w := newWorld(t)
	w.rules = NewRules(NewPeople([]Named[Person]{{ID: lee, Name: "Lee"}, {ID: "p8sm2k", Name: "Sam"}, {ID: "p9sm3k", Name: "sam"}}, nil))

	_, err := w.add(dec("by", "Sam"))

	if want := "new entry: by names Sam, and p8sm2k and p9sm3k share that name: give the id of the one meant"; err == nil || err.Error() != want {
		t.Errorf("add() error = %v, want %q", err, want)
	}
}

func TestAddRefusesWhileTheMachinesPersonIsntOneOfThePeople(t *testing.T) {
	tests := []struct {
		name     string
		keyboard Person
		want     string
	}{
		{"none set", "", "this machine's person isn't one of the project's people: git's config sets no ledger.person, so nothing says whose session this is"},
		{"one the project doesn't know", "p5zzzz", "this machine's person, p5zzzz in git's config, isn't one of the project's people, so nothing says whose session this is"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.keyboard = tt.keyboard

			_, err := w.add(dec())

			unjoined, ok := errors.AsType[*UnjoinedError](err)
			if !ok || err.Error() != tt.want || unjoined.Fix() != "join the project, as the person at the keyboard: ledger join --name NAME" || len(w.log.text) > 0 {
				t.Errorf("add() error = %v, log %q; want %q, naming ledger join, and nothing written", err, w.log.text, tt.want)
			}
		})
	}
}

func TestClaudesCallsWaitForAPersonsAgreement(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("by", "Claude", "title", "own call"),
		dec("by", "Claude", "title", "proposed", "agreed", ids("Lee")),
		dec("title", "Lee's"),
		dec("by", "Dalia", "title", "Dalia's"),
		dec("by", "Claude", "title", "agreed later"),
		change("agree", "ids", ids("D5")),
	)
	s := w.state()

	var calls []ID
	for _, id := range []ID{"D1", "D2", "D3", "D4", "D5"} {
		if s.ClaudesCall(id) {
			calls = append(calls, id)
		}
	}

	if want := []ID{"D1"}; !slices.Equal(calls, want) {
		t.Errorf("Claude's calls = %v, want %v", calls, want)
	}
}

func TestAnAgreedCallMayReplaceAndUpdate(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec())

	_, err := w.add(dec("by", "Claude", "agreed", ids("Lee"), "updates", ids("D1"), "replaces", ids("D2"), "reason", "another-decision"))

	if err != nil {
		t.Errorf("add(an agreed call updating D1 and replacing D2) error = %v", err)
	}
}

func TestAQuestionIsClosedByAnyPerson(t *testing.T) {
	tests := []struct {
		name   string
		given  []obj
		answer obj
	}{
		{"by its person, with Claude's call", []obj{dec("by", "Claude")}, change("answer", "id", "Q1", "decision", "D1")},
		{"by another person's decision", []obj{dec("by", "Dalia")}, change("answer", "by", "Dalia", "id", "Q1", "decision", "D1")},
		{"by another person dropping it", nil, change("answer", "by", "Dalia", "id", "Q1", "dropped", "moot")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(question())
			w.must(tt.given...)

			_, err := w.add(tt.answer)

			if err != nil || w.state().Open("Q1") {
				t.Errorf("add(%s) error = %v, leaving Q1 open %v; want it closed", tt.answer.json(t), err, w.state().Open("Q1"))
			}
		})
	}
}

func TestClaudeAnswersOnlyAQuestionForClaude(t *testing.T) {
	tests := []struct {
		name string
		for_ string
		want string
	}{
		{"a question for Claude", "Claude", ""},
		{"a question for the person at the keyboard", "Lee", "new entry: an answer by Claude to Q1, which is for Lee: Claude answers only a question for Claude, so Lee answers it, or assigns it to Claude"},
		{"a question for another person", "Dalia", "new entry: an answer by Claude to Q1, which is for Dalia: Claude answers only a question for Claude, so Dalia answers it, or assigns it to Claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(question("for", tt.for_))

			_, err := w.add(change("answer", "by", "Claude", "id", "Q1", "dropped", "moot"))

			if got := errText(err); got != tt.want || w.state().Open("Q1") != (tt.want != "") {
				t.Errorf("an answer by Claude to a question for %s: error %q, Q1 open %v; want %q", tt.for_, got, w.state().Open("Q1"), tt.want)
			}
		})
	}
}

func TestClaudeAgreesNothing(t *testing.T) {
	w := newWorld(t)
	w.must(dec("by", "Dalia"))

	_, err := w.add(change("agree", "by", "Claude", "ids", ids("D1")))

	if want := "new entry: an agree by Claude: Claude agrees nothing, as a person agrees Claude's calls"; errText(err) != want {
		t.Errorf("an agree by Claude error = %v, want %q", err, want)
	}
}

func TestExperimentsMoveForwardOnly(t *testing.T) {
	tests := []struct {
		name  string
		moves []obj
		want  Status
	}{
		{"planned, running, then done", []obj{progress("running"), progress("done", "results", "heard")}, StatusDone},
		{"planned straight to done", []obj{progress("done", "results", "heard")}, StatusDone},
		{"dropped while planned", []obj{progress("dropped", "why", "moot")}, StatusDropped},
		{"dropped while running", []obj{progress("running"), progress("dropped", "why", "moot")}, StatusDropped},
		{"kept where it is by a note", []obj{progress("running"), progress("", "why", "the audio moved")}, StatusRunning},
		{"noted once done", []obj{progress("done", "results", "heard"), progress("", "why", "the audio moved")}, StatusDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(designed())
			w.must(tt.moves...)

			if got := w.history(w.state(), "E1").Trial.Status; got != tt.want {
				t.Errorf("after %d moves, E1's status = %s, want %s", len(tt.moves), got, tt.want)
			}
		})
	}
}

func TestReplacingTakesAnEntryOutOfForceAndUpdatingDoesNot(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec(), dec("replaces", ids("D1"), "reason", "changed-mind"), dec("replaces", ids("D2"), "reason", "was-wrong"),
		dec(), dec("updates", ids("D4")),
		finding(), finding("replaces", ids("F1"), "reason", "new-fact"),
	)
	s := w.state()

	got := map[ID]bool{"D1": s.InForce("D1"), "D2": s.InForce("D2"), "D3": s.InForce("D3"), "D4": s.InForce("D4"), "F1": s.InForce("F1"), "F2": s.InForce("F2")}
	want := map[ID]bool{"D1": false, "D2": false, "D3": true, "D4": true, "F1": false, "F2": true}
	for id := range want {
		if got[id] != want[id] {
			t.Errorf("InForce(%s) = %v, want %v", id, got[id], want[id])
		}
	}
	if updaters := w.history(s, "D4").Force.UpdatedBy; s.Head("D1") != "D3" || !slices.Equal(updaters, []Updater{{ID: "D5", Head: "D5"}}) {
		t.Errorf("Head(D1) = %s and D4 updated by %v, want D3 and D5", s.Head("D1"), updaters)
	}
}

func TestRelyingTakesNothingOutOfForce(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), dec("by", "Claude", "relies_on", ids("D1")), finding("relies_on", ids("D1")), question("relies_on", ids("D1")))
	s := w.state()

	want := []Reliant{{ID: "D2", ClaudesCall: true}, {ID: "F1"}, {ID: "Q1"}}
	if reliants := w.history(s, "D1").ReliedOnBy; !s.InForce("D1") || !slices.Equal(reliants, want) {
		t.Errorf("InForce(D1) = %v, D1 relied on by %v; want in force, relied on by %v", s.InForce("D1"), reliants, want)
	}
}

func TestRetagMovesIDsOfEveryKindAtOnce(t *testing.T) {
	w := newWorld(t)
	w.must(dec(), question(), finding(), exp(), retag("ids", ids("D1", "Q1", "F1", "E1")))
	s := w.state()

	for _, id := range []ID{"D1", "Q1", "F1", "E1"} {
		if got := w.history(s, id).Area; got != "engine" {
			t.Errorf("%s's area = %q, want engine", id, got)
		}
	}
}

func progress(status string, kv ...any) obj {
	o := change("progress", "by", "Claude", "id", "E1")
	if status != "" {
		o = o.with("status", status)
	}
	return o.with(kv...)
}

func TestEntriesBySomeoneTakenOutOfThePeopleStayValid(t *testing.T) {
	w := newWorld(t)
	w.must(
		dec("by", "Dalia"),
		question("by", "Dalia", "for", "Dalia"),
		question("by", "Claude"),
		change("assign", "by", "Dalia", "ids", ids("Q2"), "for", "Dalia"),
		change("answer", "by", "Dalia", "id", "Q1", "decision", "D1"),
	)
	w.rules = NewRules(NewPeople([]Named[Person]{{ID: lee, Name: "Lee"}}, nil))

	s := w.state()
	if got := []Person{s.For("Q1"), s.For("Q2")}; !slices.Equal(got, []Person{dalia, dalia}) {
		t.Errorf("For(Q1, Q2) = %q, want each still Dalia's", got)
	}
	if _, err := w.add(dec("by", "Claude")); err != nil {
		t.Errorf("add() by Claude error = %v, want it accepted", err)
	}
	for name, entry := range map[string]obj{
		"by them":               dec("by", "Dalia"),
		"a question for them":   question("for", "Dalia"),
		"assigning one to them": change("assign", "ids", ids("Q2"), "for", "Dalia"),
	} {
		if _, err := w.add(entry); err == nil || !strings.Contains(err.Error(), "names Dalia, who isn't one of the people") {
			t.Errorf("add() %s error = %v, want Dalia refused", name, err)
		}
	}
}

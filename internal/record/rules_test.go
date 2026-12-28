package record

import (
	"bytes"
	"testing"
)

func TestAddRefuses(t *testing.T) {
	tests := []struct {
		name  string
		given []obj // added first, each accepted
		entry obj
		want  string
	}{
		// who
		{
			name:  "someone who isn't one of the people, nor Claude",
			entry: dec("by", "Natasha"),
			want:  "new entry: by names Natasha, who isn't one of the people, nor Claude",
		},

		// the fields of each type
		{
			name:  "a field its type doesn't hold",
			entry: dec("update", ids("D1")),
			want:  "new entry: unknown field update on a decision",
		},
		{
			name:  "fields its type doesn't hold",
			entry: dec("buildson", ids("D1"), "colour", "red"),
			want:  "new entry: unknown fields buildson and colour on a decision",
		},
		{
			name:  "said on a retag",
			given: []obj{dec()},
			entry: retag("ids", ids("D1"), "said", saidJSON),
			want:  "new entry: unknown field said on a retag",
		},
		{
			name:  "origin on an experiment",
			entry: exp("origin", obj{"id": "e-1"}),
			want:  "new entry: unknown field origin on an experiment",
		},
		{
			name:  "a string given as a list",
			entry: dec("why", ids("w")),
			want:  "new entry: why must be a string",
		},
		{
			name:  "a list given as a string",
			entry: dec("relies_on", "D1"),
			want:  "new entry: relies_on must be a list of strings",
		},
		{
			name:  "a list holding a number",
			entry: dec("rules_out", []any{1}),
			want:  "new entry: rules_out must be a list of strings",
		},
		{
			name:  "cites holding a number",
			entry: dec("cites", []any{1}),
			want:  "new entry: cites must be " + placeShape,
		},
		{
			name:  "cites given as one place, not a list",
			entry: dec("cites", saidJSON),
			want:  "new entry: cites must be a list, each " + placeShape,
		},
		{
			name:  "said given as a number",
			entry: dec("said", 3),
			want:  "new entry: said must be " + placeShape,
		},
		{
			name:  "said given a member a section hasn't",
			entry: dec("said", obj{"day": "2026-12-01", "file": "x.md", "heading": "the-ipad-key"}),
			want:  "new entry: said must be " + placeShape,
		},
		{
			name:  "said's day that is no day",
			entry: dec("said", obj{"day": "1 Dec", "heading": "the-ipad-key"}),
			want:  `new entry: said's day must be a day, such as 2026-12-11, not "1 Dec"`,
		},
		{
			name:  "said naming by name someone who isn't one of the people",
			entry: dec("said", obj{"day": "2026-12-01", "person": "Sam", "heading": "the-ipad-key"}),
			want: "new entry: said names Sam, who isn't one of the people: a section names its person by the id their session file is named for, " +
				"such as p4tq8n, or by their name",
		},
		{
			name:  "said naming by id someone the people don't list",
			entry: dec("said", obj{"day": "2026-12-01", "person": "p9gxne", "heading": "the-ipad-key"}),
			want: "new entry: said names p9gxne, who isn't one of the people: a section names its person by the id their session file is named for, " +
				"such as p4tq8n, or by their name",
		},
		{
			name:  "said naming a contact's id",
			entry: dec("said", obj{"day": "2026-12-01", "person": "c7hw2d", "heading": "the-ipad-key"}),
			want: "new entry: said names c7hw2d, who isn't one of the people: a section names its person by the id their session file is named for, " +
				"such as p4tq8n, or by their name",
		},
		{
			name:  "cites naming a contact by name",
			entry: dec("cites", []any{obj{"day": "2026-12-01", "person": "counsel", "heading": "the-ipad-key"}}),
			want: "new entry: cites names counsel, who isn't one of the people: a section names its person by the id their session file is named for, " +
				"such as p4tq8n, or by their name",
		},
		{
			name:  "said naming Claude's session file",
			entry: dec("said", obj{"day": "2026-12-01", "person": "Claude", "heading": "the-ipad-key"}),
			want:  "new entry: said names a section of Claude's session file, but Claude keeps none: a session file is a person's",
		},
		{
			name:  "said naming today's session file, which isn't there",
			entry: dec("said", "the-ipad-key"),
			want:  "new entry: said .ledger/sessions/2026/12/11-p4tq8n.md#the-ipad-key, but .ledger/sessions/2026/12/11-p4tq8n.md does not exist",
		},
		{
			name:  "true or false given as a word",
			entry: dec("product_wide", "yes"),
			want:  "new entry: product_wide must be true or false",
		},
		{
			name:  "a required field",
			entry: dec("title", nil),
			want:  "new entry: missing title",
		},
		{
			name:  "required fields, named in the table's order",
			entry: exp("question", nil, "method", nil, "status", nil),
			want:  "new entry: missing question, method and status",
		},
		{
			name:  "a required field given empty",
			entry: question("text", ""),
			want:  "new entry: missing text",
		},
		{
			name:  "a date, which add gives",
			entry: dec("date", "2026-12-01"),
			want:  "new entry: date is given, but add gives it",
		},
		{
			name:  "the id of an entry that makes one, which add gives",
			entry: dec("id", "D7"),
			want:  "new entry: id is given, but add gives it",
		},
		{
			name:  "an id written otherwise than its kind's prefix and a plain number",
			entry: dec("relies_on", ids("D01")),
			want:  `new entry: relies_on: "D01" is not an id, such as D7k2mx or D12`,
		},
		{
			name:  "a type it doesn't know",
			entry: obj{"type": "verdict", "by": "Lee"},
			want: "new entry: type must be one of decision, question, note, answer, assign, agree, finding, " +
				`experiment, progress, retag, keep, withdraw, moved or read, not "verdict"`,
		},
		{
			name:  "a finding known some other way",
			entry: finding("known", "since 1.2"),
			want:  `new entry: known must be one of read, documented, measured or spike, not "since 1.2"`,
		},
		{
			name:  "an experiment's status it doesn't know",
			entry: exp("status", "half-done"),
			want:  `new entry: status must be one of planned, running, done or dropped, not "half-done"`,
		},

		// replacing and updating
		{
			name:  "a reason it doesn't know",
			given: []obj{dec()},
			entry: dec("replaces", ids("D1"), "reason", "bored"),
			want:  `new entry: reason must be one of new-fact, another-decision, changed-mind or was-wrong, not "bored"`,
		},
		{
			name:  "replacing a decision that doesn't exist",
			entry: dec("replaces", ids("D9"), "reason", "changed-mind"),
			want:  "new entry: replaces D9, which does not exist",
		},
		{
			name:  "a decision replacing a finding",
			given: []obj{finding()},
			entry: dec("replaces", ids("F1"), "reason", "new-fact"),
			want:  "new entry: replaces F1, which is not a decision",
		},
		{
			name:  "a finding replacing a decision",
			given: []obj{dec()},
			entry: finding("replaces", ids("D1"), "reason", "new-fact"),
			want:  "new entry: replaces D1, which is not a finding",
		},
		{
			name: "replacing a decision no longer in force, naming what stands now",
			given: []obj{
				dec(),
				dec("replaces", ids("D1"), "reason", "changed-mind"),
				dec("replaces", ids("D2"), "reason", "was-wrong"),
			},
			entry: dec("replaces", ids("D1"), "reason", "changed-mind"),
			want:  "new entry: replaces D1, which is no longer in force, replaced by D2; replace D3 instead",
		},
		{
			name:  "replacing without a reason",
			given: []obj{dec()},
			entry: dec("replaces", ids("D1")),
			want:  "new entry: replaces D1 without a reason: give reason, one of new-fact, another-decision, changed-mind or was-wrong",
		},
		{
			name:  "a reason without replacing",
			entry: finding("reason", "new-fact"),
			want:  "new entry: reason is given without replaces: a reason says why an entry replaces another",
		},
		{
			name:  "updating a decision that doesn't exist",
			entry: dec("updates", ids("D9")),
			want:  "new entry: updates D9, which does not exist",
		},
		{
			name:  "updating a finding",
			given: []obj{finding()},
			entry: dec("updates", ids("F1")),
			want:  "new entry: updates F1, which is not a decision",
		},
		{
			name:  "updating a decision no longer in force",
			given: []obj{dec(), dec("replaces", ids("D1"), "reason", "changed-mind")},
			entry: dec("updates", ids("D1")),
			want:  "new entry: updates D1, which is no longer in force, replaced by D2; update D2 instead",
		},

		// Claude's calls and agreeing
		{
			name:  "Claude's own call replacing a decision",
			given: []obj{dec()},
			entry: dec("by", "Claude", "replaces", ids("D1"), "reason", "changed-mind"),
			want:  "new entry: a call of Claude's own can't replace or update a decision until Lee agrees it; give the ids it rests on as relies_on",
		},
		{
			name:  "Claude's own call updating a decision",
			given: []obj{dec()},
			entry: dec("by", "Claude", "updates", ids("D1")),
			want:  "new entry: a call of Claude's own can't replace or update a decision until Lee agrees it; give the ids it rests on as relies_on",
		},
		{
			name:  "Claude's own call replacing a decision, naming what it rests on",
			given: []obj{dec()},
			entry: dec("by", "Claude", "replaces", ids("D1"), "reason", "changed-mind", "relies_on", ids("D1")),
			want:  "new entry: a call of Claude's own can't replace or update a decision until Lee agrees it",
		},
		{
			name:  "a person agreeing their own decision on it",
			entry: dec("agreed", ids("Lee")),
			want:  "new entry: agreed names Lee, whose decision it is",
		},
		{
			name:  "Claude agreeing its own call",
			given: []obj{dec("by", "Claude")},
			entry: change("agree", "by", "Claude", "ids", ids("D1")),
			want:  "new entry: agreeing D1, Claude's own call: Claude agrees nothing, as a person agrees Claude's calls",
		},
		{
			name:  "a person agreeing their own decision",
			given: []obj{dec()},
			entry: change("agree", "ids", ids("D1")),
			want:  "new entry: agreeing D1, which is Lee's own decision",
		},
		{
			name:  "agreeing a decision that doesn't exist",
			given: []obj{dec("by", "Claude")},
			entry: change("agree", "ids", ids("D1", "D9")),
			want:  "new entry: agreeing D9, which isn't recorded yet: an agree comes after the decisions it agrees",
		},
		{
			name:  "agreeing a finding",
			given: []obj{finding()},
			entry: change("agree", "ids", ids("F1")),
			want:  "new entry: agreeing F1, which is not a decision",
		},
		{
			name:  "agreeing a research report",
			entry: change("agree", "ids", ids("R6")),
			want:  "new entry: agreeing R6, which is not a decision",
		},

		// questions
		{
			name:  "a question for someone unknown",
			entry: question("for", "Natasha"),
			want:  "new entry: for names Natasha, who isn't one of the people, nor Claude",
		},
		{
			name:  "a note on a question that doesn't exist",
			entry: change("note", "id", "Q9", "text", "t"),
			want:  "new entry: a note on Q9, which does not exist",
		},
		{
			name:  "a note on a finding",
			given: []obj{finding()},
			entry: change("note", "id", "F1", "text", "t"),
			want:  "new entry: a note on F1, which is not a decision or a question",
		},
		{
			name:  "an answer to a question that doesn't exist",
			entry: change("answer", "id", "Q9", "dropped", "moot"),
			want:  "new entry: an answer to Q9, which does not exist",
		},
		{
			name:  "a second answer",
			given: []obj{question(), change("answer", "id", "Q1", "dropped", "moot")},
			entry: change("answer", "id", "Q1", "dropped", "moot"),
			want:  "new entry: Q1 is already answered",
		},
		{
			name:  "an answer naming no decision and no drop",
			given: []obj{question()},
			entry: change("answer", "id", "Q1"),
			want:  "new entry: an answer names a decision, or a list of decisions, or says why the question was dropped: exactly one",
		},
		{
			name:  "an answer naming a decision and decisions",
			given: []obj{dec(), dec(), question()},
			entry: change("answer", "id", "Q1", "decision", "D1", "decisions", ids("D2")),
			want:  "new entry: an answer names a decision, or a list of decisions, or says why the question was dropped: exactly one",
		},
		{
			name:  "an answer naming a decision and a drop",
			given: []obj{dec(), question()},
			entry: change("answer", "id", "Q1", "decision", "D1", "dropped", "moot"),
			want:  "new entry: an answer names a decision, or a list of decisions, or says why the question was dropped: exactly one",
		},
		{
			name:  "an answer naming an empty list of decisions",
			given: []obj{question()},
			entry: change("answer", "id", "Q1", "decisions", ids()),
			want:  "new entry: an answer names a decision, or a list of decisions, or says why the question was dropped: exactly one",
		},
		{
			name:  "an answer's decisions given as a string",
			given: []obj{dec(), question()},
			entry: change("answer", "id", "Q1", "decisions", "D1"),
			want:  "new entry: decisions must be a list of strings",
		},
		{
			name:  "an answer naming a decision that doesn't exist",
			given: []obj{dec(), question()},
			entry: change("answer", "id", "Q1", "decisions", ids("D1", "D9")),
			want:  "new entry: answered by D9, which does not exist",
		},
		{
			name:  "an answer naming a finding",
			given: []obj{finding(), question()},
			entry: change("answer", "id", "Q1", "decision", "F1"),
			want:  "new entry: answered by F1, which is not a decision",
		},
		{
			name:  "assigning a question to someone unknown",
			given: []obj{question()},
			entry: change("assign", "ids", ids("Q1"), "for", "nobody"),
			want:  "new entry: for names nobody, who isn't one of the people, nor Claude",
		},
		{
			name:  "assigning a decision",
			given: []obj{dec()},
			entry: change("assign", "ids", ids("D1"), "for", "Claude"),
			want:  "new entry: assigning D1, which is not a question",
		},

		// experiments
		{
			name:  "an experiment made done without its results",
			entry: designed("status", "done"),
			want:  "new entry: a done experiment gives its results",
		},
		{
			name:  "an experiment made dropped without saying why",
			entry: exp("status", "dropped"),
			want:  "new entry: a dropped experiment says why",
		},
		{
			name:  "an experiment made running without its prediction and rule",
			entry: exp("status", "running"),
			want:  "new entry: an experiment runs only once it has its prediction and its rule, so E1 can't be running",
		},
		{
			name:  "progress on an experiment that doesn't exist",
			entry: change("progress", "id", "E9", "status", "running"),
			want:  "new entry: progress on E9, which does not exist",
		},
		{
			name:  "progress on a decision",
			given: []obj{dec()},
			entry: change("progress", "id", "D1", "status", "running"),
			want:  "new entry: progress on D1, which is not an experiment",
		},
		{
			name: "moving an experiment back",
			given: []obj{
				designed(),
				change("progress", "id", "E1", "status", "running"),
				change("progress", "id", "E1", "status", "done", "results", "heard"),
			},
			entry: change("progress", "id", "E1", "status", "running"),
			want:  "new entry: E1 is done, so it can't become running",
		},
		{
			name:  "moving an experiment to where it already is",
			given: []obj{designed(), change("progress", "id", "E1", "status", "running")},
			entry: change("progress", "id", "E1", "status", "running"),
			want:  "new entry: E1 is running, so it can't become running",
		},
		{
			name:  "running an experiment that has no prediction and rule",
			given: []obj{exp("prediction", "it works")},
			entry: change("progress", "id", "E1", "status", "running"),
			want:  "new entry: an experiment runs only once it has its prediction and its rule, so E1 can't be running",
		},
		{
			name:  "finishing an experiment that has no prediction and rule",
			given: []obj{exp()},
			entry: change("progress", "id", "E1", "status", "done", "results", "heard"),
			want:  "new entry: an experiment runs only once it has its prediction and its rule, so E1 can't be done",
		},
		{
			name:  "finishing an experiment without its results",
			given: []obj{designed()},
			entry: change("progress", "id", "E1", "status", "done"),
			want:  "new entry: a done experiment gives its results",
		},
		{
			name:  "dropping an experiment without saying why",
			given: []obj{exp()},
			entry: change("progress", "id", "E1", "status", "dropped"),
			want:  "new entry: a dropped experiment says why",
		},
		{
			name:  "a progress note that doesn't say why",
			given: []obj{exp()},
			entry: change("progress", "id", "E1"),
			want:  "new entry: a progress on E1 without a status is a note, and says why",
		},
		{
			name:  "a progress note giving results",
			given: []obj{designed("status", "done", "results", "heard")},
			entry: change("progress", "id", "E1", "why", "w", "results", "r"),
			want:  "new entry: a note on E1 gives no results: they come only with done",
		},

		// retag
		{
			name:  "retagging an id that doesn't exist",
			given: []obj{dec()},
			entry: retag("ids", ids("D1", "D9")),
			want:  "new entry: retag of D9, which does not exist",
		},
		{
			name:  "retagging a research report",
			entry: retag("ids", ids("R6")),
			want:  "new entry: retag of R6, which does not exist",
		},

		// references
		{
			name:  "relying on a decision that doesn't exist",
			entry: dec("by", "Claude", "relies_on", ids("D9")),
			want:  "new entry: relies on D9, which does not exist",
		},
		{
			name:  "relying on an experiment that doesn't exist",
			entry: dec("relies_on", ids("E1")),
			want:  "new entry: relies on E1, which does not exist",
		},
		{
			name:  "relying on a research report",
			entry: dec("relies_on", ids("R6")),
			want:  "new entry: relies on R6, which is not a decision, a question, a finding or an experiment",
		},
		{
			name:  "related to a report that isn't in research/",
			entry: question("related", ids("R9")),
			want:  "new entry: related R9, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 09-survey.md",
		},
		{
			name:  "related to an id of no kind",
			entry: question("related", ids("X1")),
			want:  "new entry: related X1, which does not exist",
		},
		{
			name:  "part of a question that doesn't exist",
			entry: question("part_of", "Q9"),
			want:  "new entry: part of Q9, which does not exist",
		},
		{
			name:  "part of a decision",
			given: []obj{dec()},
			entry: question("part_of", "D1"),
			want:  "new entry: part of D1, which is not a question",
		},
		{
			name:  "a source with no report in research/",
			entry: dec("sources", ids("R6", "R7")),
			want:  "new entry: sources R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md",
		},
		{
			name:  "a source that is no research report",
			given: []obj{dec()},
			entry: dec("sources", ids("D1")),
			want:  "new entry: sources D1, which is not a research report",
		},
		{
			name:  "a question part of itself",
			entry: question("part_of", "Q1"),
			want:  "new entry: part of Q1, its own id: no entry names itself",
		},
		{
			name:  "a decision relying on itself",
			given: []obj{dec()},
			entry: dec("relies_on", ids("D1", "D2")),
			want:  "new entry: relies on D2, its own id: no entry names itself",
		},
		{
			name:  "a finding related to itself",
			entry: finding("related", ids("F1")),
			want:  "new entry: related F1, its own id: no entry names itself",
		},
		{
			name:  "an experiment related to itself",
			entry: exp("related", ids("E1")),
			want:  "new entry: related E1, its own id: no entry names itself",
		},
		{
			name:  "a decision replacing itself",
			given: []obj{dec()},
			entry: dec("replaces", ids("D2"), "reason", "was-wrong"),
			want:  "new entry: replaces D2, its own id: no entry names itself",
		},
		{
			name:  "a decision updating itself",
			entry: dec("updates", ids("D1")),
			want:  "new entry: updates D1, its own id: no entry names itself",
		},
		{
			name:  "a progress related to a decision that doesn't exist",
			given: []obj{exp()},
			entry: change("progress", "id", "E1", "why", "w", "related", ids("D9")),
			want:  "new entry: related D9, which does not exist",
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

func TestAddRefusesRelyingOnWhereItHasNoPlace(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"an agree", change("agree", "ids", ids("D1")), "new entry: unknown field relies_on on an agree"},
		{"a note", change("note", "id", "Q1", "text", "t"), "new entry: unknown field relies_on on a note"},
		{"an answer", change("answer", "id", "Q1", "decision", "D1"), "new entry: unknown field relies_on on an answer"},
		{"an assign", change("assign", "ids", ids("Q1"), "for", "Lee"), "new entry: unknown field relies_on on an assign"},
		{"a progress", change("progress", "id", "E1", "status", "running"), "new entry: unknown field relies_on on a progress"},
		{"a retag", retag("ids", ids("D1")), "new entry: unknown field relies_on on a retag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(dec(), question(), designed())

			_, err := w.add(tt.entry.with("relies_on", ids("D1")))

			if err == nil || err.Error() != tt.want {
				t.Errorf("add(%s with relies_on) error = %v, want %s", tt.entry.json(t), err, tt.want)
			}
		})
	}
}

func TestAddReportsEveryProblemWithWhatAnEntryNames(t *testing.T) {
	w := newWorld(t)

	_, err := w.add(dec("relies_on", ids("D8", "D9"), "said", obj{"day": "2026-12-01", "heading": "nowhere"}))

	want := "new entry: relies on D8, which does not exist\n" +
		"new entry: relies on D9, which does not exist\n" +
		`new entry: said .ledger/sessions/2026/12/01-p4tq8n.md#nowhere, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`
	if err == nil || err.Error() != want {
		t.Errorf("add() error = %v,\nwant %s", err, want)
	}
}

func TestAddRefusesAnIDNamedTwiceInAList(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"ids", change("agree", "ids", ids("D2", "D2")), "new entry: ids names D2 twice"},
		{"replaces", dec("replaces", ids("D1", "D1"), "reason", "changed-mind"), "new entry: replaces names D1 twice"},
		{"updates", dec("updates", ids("D1", "D1")), "new entry: updates names D1 twice"},
		{"relies_on", dec("relies_on", ids("D1", "F1", "D1")), "new entry: relies_on names D1 twice"},
		{"decisions", change("answer", "id", "Q1", "decisions", ids("D1", "D1")), "new entry: decisions names D1 twice"},
		{"sources", dec("sources", ids("R6", "R6")), "new entry: sources names R6 twice"},
		{"related", dec("related", ids("Q1", "Q1")), "new entry: related names Q1 twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.must(dec(), dec("by", "Claude"), question(), finding())

			_, err := w.add(tt.entry)

			if err == nil || err.Error() != tt.want {
				t.Errorf("add(%s) error = %v, want %q", tt.entry.json(t), err, tt.want)
			}
		})
	}
}

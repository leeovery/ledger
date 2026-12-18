package cli_test

import (
	"strings"
	"testing"
)

func TestReadsText(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "overview", args: []string{"overview"}},
		{golden: "area-ipad", args: []string{"area", "ipad"}},
		{golden: "area-keys", args: []string{"area", "keys"}},
		{golden: "list", args: []string{"list"}},
		{golden: "list-decisions", args: []string{"list", "decisions"}},
		{golden: "list-open", args: []string{"list", "--open"}},
		{golden: "list-open-decisions-in-ipad", args: []string{"list", "D", "--open", "--area", "ipad"}},
		{golden: "list-for-dalia", args: []string{"list", "--for", "Dalia"}},
		{golden: "list-done", args: []string{"list", "--status", "done"}},
		{golden: "list-unagreed", args: []string{"list", "--unagreed"}},
		{golden: "list-nothing", args: []string{"list", "experiment", "--area", "ipad"}},
		{golden: "affected", args: []string{"affected"}},
		{golden: "search-globe", args: []string{"search", "GLOBE"}},
		{golden: "search-globe-all", args: []string{"search", "globe", "--all"}},
		{golden: "search-nothing", args: []string{"search", "globe", "pedal"}},
	}
	l := newLedger(t)
	history(l)
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %s = %d, stderr %q", strings.Join(tt.args, " "), code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestReadsJSON(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "overview.json", args: []string{"overview", "--json"}},
		{golden: "area-ipad.json", args: []string{"area", "ipad", "--json"}},
		{golden: "list-questions.json", args: []string{"list", "question", "--json"}},
		{golden: "affected.json", args: []string{"affected", "--json"}},
		{golden: "search-pedal.json", args: []string{"search", "pedal", "--all", "--json"}},
	}
	l := newLedger(t)
	history(l)
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %s = %d, stderr %q", strings.Join(tt.args, " "), code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestReadsOfAnEmptyRecord(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"overview"}, "no entries yet\n\nwaiting on Lee:\nopen questions for Lee: none\nClaude's calls from their sessions, not agreed: none\naffected: none\n"},
		{[]string{"overview", "--json"}, `{"areas":[],"waiting":{"person":"p4tq8n","open_questions":[],"claudes_calls":[],"affected":[]}}` + "\n"},
		{[]string{"list"}, "no entries match\n"},
		{[]string{"list", "--json"}, `{"entries":[]}` + "\n"},
		{[]string{"affected"}, "nothing is affected\n"},
		{[]string{"affected", "--json"}, `{"affected":[]}` + "\n"},
		{[]string{"search", "key"}, "no entries match\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %s = %d, stdout %q, stderr %q; want 0, %q and nothing", strings.Join(tt.args, " "), code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestReadsRefuse(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"an area no entry is in", []string{"area", "iPad"}, 1,
			"ledger: no entry is in area \"iPad\": the areas are hardware, ipad and keys\n"},
		{"a list of an area no entry is in", []string{"list", "--area", "ipads"}, 1,
			"ledger: no entry is in area \"ipads\": the areas are hardware, ipad and keys\n"},
		{"a kind there isn't", []string{"list", "task"}, 2,
			"ledger: \"task\" is no kind of entry, nor research: decision, question, finding, experiment or research\n"},
		{"someone the record doesn't know", []string{"list", "--for", "Bob"}, 2,
			"ledger: --for names Bob, who isn't one of the people, nor Claude\n" +
				"fix: a person joins with ledger join --name NAME, on their own machine; someone outside Ledger is a contact, added with ledger contact add NAME, and named in ask or from\n"},
		{"a status there isn't", []string{"list", "--status", "finished"}, 2,
			"ledger: status must be one of planned, running, done or dropped, not \"finished\"\n"},
		{"a search of no words", []string{"search", " "}, 2,
			"ledger: search needs a word to look for\n"},
		{"a search without its words", []string{"search"}, 2,
			"ledger: requires at least 1 arg(s), only received 0\n"},
		{"an area without its name", []string{"area"}, 2,
			"ledger: accepts 1 arg(s), received 0\n"},
		{"two kinds", []string{"list", "decision", "question"}, 2,
			"ledger: accepts at most 1 arg(s), received 2\n"},
		{"an overview of something", []string{"overview", "ipad"}, 2,
			"ledger: unknown command \"ipad\" for \"ledger overview\"\n"},
	}
	l := newLedger(t)
	history(l)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %s = %d, stdout %q, stderr %q; want %d, nothing and %q",
					strings.Join(tt.args, " "), code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestReadsRefuseAsJSON(t *testing.T) {
	l := newLedger(t)
	history(l)

	code, stdout, stderr := l.run(t.Context(), "", "list", "--status", "finished", "--json")

	want := `{"error":{"kind":"usage","message":"status must be one of planned, running, done or dropped, not \"finished\""}}` + "\n"
	if code != 2 || stdout != want || stderr != "" {
		t.Errorf("ledger list --status finished --json = %d, stdout %q, stderr %q; want 2, %q and nothing", code, stdout, stderr, want)
	}
}

func TestAreaWithNothingStandingSaysSo(t *testing.T) {
	l := newLedger(t)
	l.add(dec("area", q("old")), dec("replaces", `["D1"]`, "reason", q("changed-mind")))

	code, stdout, stderr := l.run(t.Context(), "", "area", "old")

	want := "nothing stands in area old: no decisions in force, no questions open, no findings in force, no experiments at any status\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger area old = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

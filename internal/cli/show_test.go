package cli_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/cli"
)

// history is a record in which each kind of entry has a history to show.
func history(l *ledger) {
	holdingCommits(l)
	l.add(
		dec("title", q("One key to dictate"), "text", q("- Hold the globe key.\n- Release to stop."),
			"why", q("Lee: one key"), "rules_out", `["a menu","two keys"]`, "sources", `["R6"]`),
		dec("by", q("Claude"), "title", q("Globe key by default"), "relies_on", `["D1"]`),
		dec("by", q("Claude"), "title", q("Hold, not toggle"), "relies_on", `["D1"]`),
		entry("agree", "by", q("Lee"), "said", said, "ids", `["D3"]`),
		dec("title", q("The globe key, held"), "replaces", `["D1"]`, "updates", `["D2"]`, "reason", q("changed-mind")),
		dec("title", q("Either key"), "replaces", `["D4"]`, "reason", q("new-fact"), "origin", `{"id":"d-5","from":"f8x"}`),
		entry("question", "by", q("Claude"), "said", said, "area", q("ipad"), "text", q("Which key?"), "relies_on", `["D1"]`),
		entry("note", "by", q("Claude"), "said", said, "id", q("Q1"), "text", q("Leaning to the globe key,\nheld down.")),
		entry("assign", "by", q("Lee"), "said", said, "ids", `["Q1"]`, "for", q("Dalia")),
		entry("answer", "by", q("Dalia"), "said", said, "id", q("Q1"), "decisions", `["D4","D5"]`),
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("And on a keyboard without one?"), "part_of", q("Q1")),
		entry("experiment", "by", q("Claude"), "said", said, "area", q("ipad"), "title", q("Media keys"),
			"question", q("Do media keys reach Fumi hidden?"), "method", q("Log each press."), "status", q("planned"),
			"prediction", q("Every press arrives."), "rule", q("Ship if 20 of 20 arrive.")),
		entry("progress", "by", q("Claude"), "said", said, "id", q("E1"), "status", q("running")),
		entry("progress", "by", q("Claude"), "said", said, "id", q("E1"), "why", q("The audio moved."),
			"evidence", `["research/06-willow.md","https://example.com/run/7"]`, "commits", `["`+builtAt[:7]+`"]`, "sources", `["R6"]`, "related", `["D1","Q1"]`),
		entry("progress", "by", q("Claude"), "said", said, "id", q("E1"), "status", q("done"), "results", q("20 of 20 arrived.")),
		entry("finding", "by", q("Claude"), "said", said, "area", q("ipad"), "text", q("Media keys reach Fumi hidden."),
			"known", q("measured"), "how", q("Logged each press."), "command", q("log stream"), "result", q("20 of 20")),
		entry("retag", "by", q("Lee"), "ids", `["E1","F1"]`, "area", q("keys"), "why", q("The keys are their own area now.")),
		entry("retag", "by", q("Lee"), "ids", `["F1"]`, "area", q("hardware"), "why", q("It is about the keyboard.")),
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("A pedal too?")),
		entry("answer", "by", q("Lee"), "said", said, "id", q("Q3"), "dropped", q("No one asked for one."), "origin", `{"from":"f8x"}`),
		dec("by", q("Dalia"), "title", q("Dalia's own")),
	)
}

func TestShowText(t *testing.T) {
	tests := []struct {
		golden string
		id     string
	}{
		{golden: "show-replaced-decision", id: "D1"},
		{golden: "show-claudes-call", id: "D2"},
		{golden: "show-agreed-call", id: "D3"},
		{golden: "show-decision-in-force", id: "D5"},
		{golden: "show-answered-question", id: "Q1"},
		{golden: "show-open-question", id: "Q2"},
		{golden: "show-dropped-question", id: "Q3"},
		{golden: "show-decision-not-agreed", id: "D6"},
		{golden: "show-finished-experiment", id: "E1"},
		{golden: "show-finding", id: "F1"},
	}
	l := newLedger(t)
	history(l)
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", "show", tt.id)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger show %s = %d, stderr %q", tt.id, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestShowJSON(t *testing.T) {
	l := newLedger(t)
	history(l)
	for _, id := range []string{"D1", "D2", "Q1", "E1", "F1"} {
		t.Run(id, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", "show", id, "--json")

			if code != 0 || stderr != "" {
				t.Fatalf("ledger show %s --json = %d, stderr %q", id, code, stderr)
			}
			checkGolden(t, "show-"+id+".json", stdout)
		})
	}
}

func TestShowSaysWhatItCannotShow(t *testing.T) {
	tests := []struct {
		name string
		id   string
		code int
		want string
	}{
		{"an entry that doesn't exist", "D9", 1, "ledger: D9: no such entry\n"},
		{"a research report no file has", "R9", 1, "ledger: R9: no such research report: no file in .ledger/research/ is numbered 9\n"},
		{"an id of no kind", "X5", 2, "ledger: X5 is no entry's id: an entry's id starts D, Q, F or E\n"},
		{"what isn't an id", "Decision1", 2, "ledger: \"Decision1\" is not an id, such as D7k2mx or D12\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", "show", tt.id)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger show %s = %d, stdout %q, stderr %q; want %d, nothing and %q", tt.id, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestShowListsADecisionsNotes(t *testing.T) {
	l := newLedger(t)
	l.add(
		dec("title", q("Hold the globe key")),
		entry("note", "by", q("Claude"), "said", said, "id", q("D1"), "text", q("Built in cmd/fumi/keys.go, cited by no spec.")),
		dec("title", q("Either key"), "replaces", `["D1"]`, "reason", q("new-fact")),
		entry("note", "by", q("Lee"), "said", said, "id", q("D1"), "text", q("Kept for the history.")),
	)
	for _, args := range [][]string{{"show", "D1"}, {"show", "D1", "--json"}} {
		golden := "show-decision-notes"
		if len(args) == 3 {
			golden += ".json"
		}
		t.Run(golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", args, code, stderr)
			}
			checkGolden(t, golden, stdout)
		})
	}
}

// The commits the tests' entries name: one given short, one in full, as
// the fake repository holds them.
const (
	builtAt  = "5f824a1c0ffee0d4e5a6b7c8d9e0f1a2b3c4d5e6"
	landedAt = "8f9887fbadc0de0d4e5a6b7c8d9e0f1a2b3c4d5e"
)

// holdingCommits is l's repository holding builtAt, given by its short
// hash or in full, and landedAt.
func holdingCommits(l *ledger) {
	for given, full := range map[string]string{builtAt[:7]: builtAt, builtAt: builtAt, landedAt: landedAt} {
		l.git.Stdout("rev-parse --verify --quiet --end-of-options "+given+"^{commit}", full+"\n")
	}
}

func TestShowGivesTheCommitsAnEntryAndItsNotesName(t *testing.T) {
	l := newLedger(t)
	holdingCommits(l)
	l.add(
		dec("title", q("Hold the globe key"), "evidence", `["research/06-willow.md"]`, "commits", `["`+builtAt[:7]+`"]`),
		entry("note", "by", q("Claude"), "said", said, "id", q("D1"), "text", q("Built, cited by no spec."), "commits", `["`+builtAt+`","`+landedAt+`"]`),
	)
	for _, args := range [][]string{{"show", "D1"}, {"show", "D1", "--json"}} {
		golden := "show-commits"
		if len(args) == 3 {
			golden += ".json"
		}
		t.Run(golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", args, code, stderr)
			}
			checkGolden(t, golden, stdout)
		})
	}
}

// movedRecord is a record whose D1 cites a doc since moved, a file since
// made research report R6, and a commit since rewritten, as moves say.
func movedRecord(l *ledger) {
	holdingCommits(l)
	for _, f := range []string{"access-design.md", "docs/access.md", "survey.md"} {
		write(l.t, filepath.Join(l.root, f), "# Notes\n")
	}
	l.add(
		dec("title", q("Hold the globe key"), "evidence", `["../access-design.md","../survey.md","https://example.com/run/7"]`, "commits", `["`+builtAt+`"]`),
		entry("note", "by", q("Claude"), "said", said, "id", q("D1"), "text", q("Built, cited by no spec."), "commits", `["`+builtAt+`"]`),
		entry("moved", "by", q("Claude"), "said", said, "path", q("../access-design.md"), "to", q("../docs/access.md")),
		entry("moved", "by", q("Claude"), "said", said, "path", q("../survey.md"), "to", q("R6")),
		entry("moved", "by", q("Lee"), "said", said, "commit", q(builtAt), "to", q(landedAt)),
	)
}

// Show prints each evidence path and commit where the record's moves say
// it is now, with where it was recorded beside it; --json keeps them as
// recorded, and maps each a move changed to where it is now (D4rrfd,
// D9aa3p).
func TestShowGivesEachEvidencePathAndCommitWhereItIsNow(t *testing.T) {
	l := newLedger(t)
	movedRecord(l)
	for _, args := range [][]string{{"show", "D1"}, {"show", "D1", "--json"}} {
		golden := "show-moved"
		if len(args) == 3 {
			golden += ".json"
		}
		t.Run(golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", args, code, stderr)
			}
			checkGolden(t, golden, stdout)
		})
	}
}

// Every read giving entries as show --json does maps what moves changed;
// and a report a move made of evidence is drawn on by its entry.
func TestReadsGiveWhatMovesChanged(t *testing.T) {
	l := newLedger(t)
	movedRecord(l)
	want := map[string]string{"../access-design.md": "../docs/access.md", "../survey.md": "R6", builtAt: landedAt}
	reads := map[string]func(stdout string) map[string]string{
		"area ipad --json": func(s string) map[string]string { return decodeJSON[cli.AreaResult](t, s).Parts[0].Entries[0].Moved },
		"list --json":      func(s string) map[string]string { return decodeJSON[cli.ListResult](t, s).Entries[0].Moved },
		"search globe --json": func(s string) map[string]string {
			return decodeJSON[cli.SearchResult](t, s).Entries[0].Moved
		},
		"show R6 --json": func(s string) map[string]string { return decodeJSON[cli.ShowReportResult](t, s).DrawnOnBy[0].Moved },
	}
	for read, moved := range reads {
		t.Run(read, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", strings.Fields(read)...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %s = %d, stderr %q", read, code, stderr)
			}
			if got := moved(stdout); !maps.Equal(got, want) {
				t.Errorf("ledger %s gives moved %v, want %v", read, got, want)
			}
		})
	}
}

func TestShowListsAnEntrysKeeps(t *testing.T) {
	l := newLedger(t)
	l.add(
		dec("title", q("Hold the globe key")),
		dec("title", q("Show a hint while held"), "relies_on", `["D1"]`),
		dec("title", q("Either key"), "replaces", `["D1"]`, "reason", q("new-fact")),
		entry("finding", "by", q("Claude"), "said", said, "area", q("ipad"), "text", q("Keys arrive."), "known", q("measured")),
		entry("keep", "by", q("Lee"), "said", said, "id", q("D2"), "relies_on", `["D3"]`),
		entry("keep", "by", q("Lee"), "said", said, "id", q("D2"), "relies_on", `["D3","F1"]`),
	)
	for _, args := range [][]string{{"show", "D2"}, {"show", "D2", "--json"}} {
		golden := "show-kept"
		if len(args) == 3 {
			golden += ".json"
		}
		t.Run(golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", args, code, stderr)
			}
			checkGolden(t, golden, stdout)
		})
	}
}

// moved is a record from a move: D1 and Q1 were both B22 before it, and D2
// was D1, an id the record has now.
func moved(l *ledger) {
	l.add(
		dec("title", q("One key"), "origin", `{"was":"B22","from":"fumi"}`),
		dec("title", q("Toggle it"), "origin", `{"was":"D1"}`),
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "origin", `{"was":"B22"}`),
	)
}

func TestShowFindsAnEntryByItsOldID(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "show-old-id", args: []string{"show", "B22"}},
		{golden: "show-old-id.json", args: []string{"show", "B22", "--json"}},
	}
	l := newLedger(t)
	moved(l)
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestShowPrefersACurrentIDToAnOldOne(t *testing.T) {
	l := newLedger(t)
	moved(l)

	code, stdout, stderr := l.run(t.Context(), "", "show", "D1")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger show D1 = %d, stderr %q", code, stderr)
	}
	if want := "D1 decision, "; !strings.HasPrefix(stdout, want) || strings.Contains(stdout, "old id") {
		t.Errorf("ledger show D1, where D2 was D1:\n%s\nwant D1 alone, starting %q", stdout, want)
	}
}

func TestSearchFindsAnEntryByItsOldID(t *testing.T) {
	l := newLedger(t)
	moved(l)

	code, stdout, stderr := l.run(t.Context(), "", "search", "b22", "which")

	if want := "Q1 2026-12-11, ipad, open, for Lee: Which key?\n"; code != 0 || stderr != "" || stdout != want {
		t.Errorf("ledger search b22 which = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestShowNamesWhoAgreedAPersonsDecision(t *testing.T) {
	l := newLedger(t)
	l.add(dec("by", q("Lee"), "title", q("Bill yearly")),
		entry("agree", "by", q("Dalia"), "said", said, "ids", `["D1"]`),
		dec("by", q("Lee"), "title", q("Bill in pounds"), "agreed", `["Dalia"]`))

	_, agreeLater, _ := l.run(t.Context(), "", "show", "D1")
	_, agreedWhenMade, _ := l.run(t.Context(), "", "show", "D2")
	_, asJSON, _ := l.run(t.Context(), "", "show", "D2", "--json")

	if want := "agreed, 2026-12-11, by Dalia\n"; !strings.Contains(agreeLater, want) || strings.Contains(agreeLater, "Claude's call") {
		t.Errorf("ledger show D1:\n%s\nwant it to hold %q, and no Claude's call", agreeLater, want)
	}
	if want := "agreed by Dalia when made\n"; !strings.Contains(agreedWhenMade, want) || strings.Contains(agreedWhenMade, "\nagreed: ") {
		t.Errorf("ledger show D2:\n%s\nwant it to hold %q alone, with no agreed: field", agreedWhenMade, want)
	}
	if want := `"agreement":{"agreed":true,"agreed_when_made":["` + dalia + `"],"agrees":[],"claudes_call":false}`; !strings.Contains(asJSON, want) {
		t.Errorf("ledger show D2 --json = %s\nwant it to hold %s", asJSON, want)
	}
}

func TestShowOfAQuestionNamesWhomItIsForAndWhomTheyAskOnce(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "ask", q("counsel")))

	_, stdout, _ := l.run(t.Context(), "", "show", "Q1")

	if !strings.Contains(stdout, "\nfor Lee, ask counsel\n") || strings.Contains(stdout, "\nfor: ") || strings.Contains(stdout, "\nask: ") {
		t.Errorf("ledger show Q1:\n%s\nwant \"for Lee, ask counsel\" alone, with no for: or ask: field", stdout)
	}
}

func TestEachReadNamesTheContactWhoseWordAnEntryRecords(t *testing.T) {
	l := newLedger(t)
	l.add(dec("by", q("Lee"), "title", q("Bill yearly"), "from", q("counsel")))

	tests := []struct {
		args []string
		want string // the line naming D1
	}{
		{[]string{"area", "ipad"}, "\nD1 2026-12-11, from counsel: Bill yearly\n"},
		{[]string{"list"}, "D1 2026-12-11, ipad, from counsel, in force: Bill yearly\n"},
		{[]string{"show", "D1"}, "D1 decision, 2026-12-11, by Lee, from counsel, in ipad\n"},
	}
	for _, tt := range tests {
		_, stdout, _ := l.run(t.Context(), "", tt.args...)

		if !strings.Contains(stdout, tt.want) {
			t.Errorf("ledger %s:\n%s\nwant it to hold %q, naming counsel, whose word D1 records", strings.Join(tt.args, " "), stdout, tt.want)
		}
	}
}

func TestShowOfAReassignedQuestionKeepsWhomItWasForAndWhomTheyAsked(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which plan?"), "ask", q("counsel")),
		entry("assign", "by", q("Lee"), "said", said, "ids", `["Q1"]`, "for", q("Dalia")),
		entry("assign", "by", q("Dalia"), "said", said, "ids", `["Q1"]`, "for", q("Lee"), "ask", q("counsel")))

	_, stdout, _ := l.run(t.Context(), "", "show", "Q1")

	for _, want := range []string{
		"\nfor: Lee\nask: counsel\n",
		"\nassigned, 2026-12-11, by Lee: for Dalia\nassigned, 2026-12-11, by Dalia: for Lee, ask counsel\nopen\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("ledger show Q1:\n%s\nwant it to hold %q", stdout, want)
		}
	}
}

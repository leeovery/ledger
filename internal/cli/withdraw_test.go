package cli_test

import (
	"strings"
	"testing"
)

// withdrawals is a record in which D2 replaced D1 and was then withdrawn,
// bringing D1 back; D3 rests on D2; and question Q1 and experiment E1, which
// was running, are withdrawn.
func withdrawals(l *ledger) {
	withdraw := func(id, why string) string {
		return entry("withdraw", "by", q("Lee"), "said", q(said), "id", q(id), "why", q(why))
	}
	l.add(
		dec("title", q("Hold the globe key")),
		dec("title", q("Either key"), "replaces", `["D1"]`, "reason", q("changed-mind")),
		dec("title", q("Show a hint while held"), "relies_on", `["D2"]`),
		entry("question", "by", q("Claude"), "said", q(said), "area", q("ipad"), "text", q("A pedal too?")),
		entry("experiment", "by", q("Claude"), "said", q(said), "area", q("ipad"), "title", q("Media keys"),
			"question", q("Do media keys reach Fumi hidden?"), "method", q("Log each press."), "status", q("planned"),
			"prediction", q("Every press arrives."), "rule", q("Ship if 20 of 20 arrive.")),
		entry("progress", "by", q("Claude"), "said", q(said), "id", q("E1"), "status", q("running")),
		withdraw("D2", "Recorded before Lee had settled it."),
		withdraw("Q1", "Lee was thinking aloud, not asking."),
		withdraw("E1", "Never agreed to run."),
	)
}

func TestShowSaysAnEntryIsWithdrawn(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"show-withdrawn-decision", []string{"show", "D2"}},
		{"show-withdrawn-decision.json", []string{"show", "D2", "--json"}},
		{"show-withdrawn-question", []string{"show", "Q1"}},
		{"show-withdrawn-experiment", []string{"show", "E1"}},
		{"show-decision-back-in-force", []string{"show", "D1"}},
	}
	l := newLedger(t)
	withdrawals(l)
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

func TestAffectedNamesWhatRestsOnAWithdrawnEntry(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"affected"}, "D3 2026-12-11, ipad, in force: Show a hint while held\n  relies on D2, withdrawn\n"},
		{[]string{"affected", "--json"}, `"lapsed":[{"id":"D2","withdrawn":true}]`},
	}
	l := newLedger(t)
	withdrawals(l)
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" || !strings.Contains(stdout, tt.want) {
				t.Errorf("ledger %v = %d, stdout %q, stderr %q; want 0, holding %q", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestRefsSaysAnIDIsWithdrawn(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"refs"}, "D1 in force\nD2 withdrawn\nQ1 withdrawn\nE1 withdrawn\n"},
		{[]string{"refs", "--json"}, `{"refs":[{"id":"D1","found":true,"state":"in_force"},{"id":"D2","found":true,"state":"withdrawn"},` +
			`{"id":"Q1","found":true,"state":"withdrawn"},{"id":"E1","found":true,"state":"withdrawn"}]}` + "\n"},
	}
	l := newLedger(t)
	withdrawals(l)
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "D1, D2, Q1 and E1.\n", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %v = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestTheReadsLeaveAWithdrawnEntryOutButSearchAllFindsIt(t *testing.T) {
	tests := []struct {
		args    []string
		holds   []string
		lacks   []string
		explain string
	}{
		{[]string{"list"}, []string{"D1 ", "D3 "}, []string{"D2", "Q1", "E1"}, "no list shows what is withdrawn"},
		{[]string{"area", "ipad"}, []string{"D1 ", "D3 "}, []string{"D2", "Q1", "E1"}, "an area shows no experiment withdrawn, at any status"},
		{[]string{"overview"}, []string{"ipad: 2 decisions in force, 0 questions open, 0 findings in force, 0 experiments running"}, nil,
			"the overview counts nothing withdrawn"},
		{[]string{"search", "media"}, nil, []string{"E1"}, "search reads only what stands"},
		{[]string{"search", "media", "--all"}, []string{"E1 2026-12-11, ipad, withdrawn: Media keys"}, nil, "search --all finds it, withdrawn"},
	}
	l := newLedger(t)
	withdrawals(l)
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %v = %d, stderr %q", tt.args, code, stderr)
			}
			for _, s := range tt.holds {
				if !strings.Contains(stdout, s) {
					t.Errorf("ledger %v:\n%s\nwant it to hold %q: %s", tt.args, stdout, s, tt.explain)
				}
			}
			for _, s := range tt.lacks {
				if strings.Contains(stdout, s) {
					t.Errorf("ledger %v:\n%s\nwant no %q: %s", tt.args, stdout, s, tt.explain)
				}
			}
		})
	}
}

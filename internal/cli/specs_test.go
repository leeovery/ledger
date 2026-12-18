package cli_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// specs is the history record with specs beside it: specs/ipad.md, citing
// D5, Q2 and Q1, and signed off by D7; specs/billing.md, citing Q2 and D5
// in a code span holding more, and not signed off; and
// specs/built/first.md, citing D5.
func specs(l *ledger) {
	history(l)
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "ipad.md"), "# iPad\n\nBuilds D5, answers Q2, as Q1 asked.\n")
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "billing.md"), "# Billing\n\nWaits on Q2. Not `D5 and more`.\n")
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "built", "first.md"), "# First\n\nBuilt D5.\n")
	l.add(dec("title", q("Sign off specs/ipad.md"), "specs", `["ipad"]`))
}

// A decision resting on a spec, naming it in specs, signs nothing off: only
// one saying it signs the spec off does, as record.SignsOff reads it.
func TestAgentListsEachLiveSpecWithItsSignOffAndTheOpenQuestionsItCites(t *testing.T) {
	l := newLedger(t)
	specs(l)
	l.add(dec("title", q("Billing monthly"), "specs", `["billing"]`))

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger agent = %d, stderr %q", code, stderr)
	}
	want := "affected: D2, D3\nlive specs: 2, all below\n" +
		"- .ledger/specs/billing.md: not signed off; cites open Q2\n" +
		"- .ledger/specs/ipad.md: signed off by D7; cites open Q2\n\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("ledger agent with specs:\n%s\nwant it to hold %q", stdout, want)
	}
}

func TestAgentListsEveryLiveSpec(t *testing.T) {
	l := newLedger(t)
	var want strings.Builder
	want.WriteString("live specs: 12, all below\n")
	for i := range 12 {
		name := fmt.Sprintf("spec-%02d.md", i+1)
		write(t, filepath.Join(l.root, ".ledger", "specs", name), "# Spec\n")
		want.WriteString("- .ledger/specs/" + name + ": not signed off\n")
	}

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if !strings.Contains(stdout, want.String()) {
		t.Errorf("ledger agent with 12 live specs:\n%s\nwant it to hold %q", stdout, want.String())
	}
}

func TestReadsNameTheSpecsCitingAnEntry(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "show-cited-by-specs", args: []string{"show", "D5"}},
		{golden: "show-cited-by-specs.json", args: []string{"show", "D5", "--json"}},
		{golden: "area-ipad-specs", args: []string{"area", "ipad"}},
		{golden: "area-ipad-specs.json", args: []string{"area", "ipad", "--json"}},
	}
	l := newLedger(t)
	specs(l)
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

func TestShowGivesWhereEachPathAnEntryNamesLiesNow(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "specs", "ipad.md"), "# iPad\n")
	write(t, filepath.Join(l.root, ".ledger", "specs", "built", "first.md"), "# First\n")
	sessionFile := "sessions/2026/12/01-" + lee + ".md"
	l.add(
		dec("specs", `["ipad","first"]`, "cites", `["specs/first.md#first"]`, "evidence", `["`+sessionFile+`","https://example.com/run/7"]`),
		entry("experiment", "by", q("Claude"), "said", said, "area", q("ipad"), "title", q("Media keys"),
			"question", q("Do media keys reach Fumi hidden?"), "method", q("Log each press."), "status", q("planned")),
		entry("progress", "by", q("Claude"), "said", said, "id", q("E1"), "why", q("Built."), "specs", `["first"]`, "evidence", `["`+sessionFile+`"]`),
	)
	shown := map[string]string{}
	for _, args := range [][]string{{"show", "D1"}, {"show", "D1", "--json"}, {"show", "E1"}, {"show", "E1", "--json"}} {
		code, stdout, stderr := l.run(t.Context(), "", args...)
		if code != 0 || stderr != "" {
			t.Fatalf("ledger %s = %d, stderr %q", strings.Join(args, " "), code, stderr)
		}
		shown[strings.Join(args[1:], " ")] = stdout
	}
	sessionPath, firstPath := `.ledger/`+sessionFile, ".ledger/specs/built/first.md"

	for shows, wants := range map[string][]string{
		"D1": {
			"\nsaid: .ledger/sessions/2026/12/01-" + lee + ".md#the-ipad-key\n",
			"\nspecs: .ledger/specs/ipad.md; " + firstPath + "\n",
			"\ncites: " + firstPath + "#first\n",
			"\nevidence: " + sessionPath + "; https://example.com/run/7\n",
		},
		"D1 --json": {
			`"said":` + saidLine + `,`,
			`"specs":["ipad","first"],`,
			`"cites":["specs/first.md#first"]`,
			`"evidence":["` + sessionFile + `","https://example.com/run/7"]`,
			`"paths":{"said":".ledger/sessions/2026/12/01-` + lee + `.md#the-ipad-key","cites":["` + firstPath + `#first"],` +
				`"specs":[".ledger/specs/ipad.md","` + firstPath + `"],"evidence":["` + sessionPath + `","https://example.com/run/7"]}`,
		},
		"E1": {
			"\n  evidence: " + sessionPath + "\n  specs: " + firstPath + "\n",
		},
		"E1 --json": {
			`"progress":[{"said":".ledger/sessions/2026/12/01-` + lee + `.md#the-ipad-key","cites":[],"specs":["` + firstPath + `"],"evidence":["` + sessionPath + `"]}]`,
		},
	} {
		for _, want := range wants {
			if !strings.Contains(shown[shows], want) {
				t.Errorf("ledger show %s:\n%s\nwant it to hold %s", shows, shown[shows], want)
			}
		}
	}
}

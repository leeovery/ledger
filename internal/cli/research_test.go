package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// research is the history record with research reports beside it: R1, a
// survey no entry draws on and no spec cites; R6, which D1 names in its
// sources and one of E1's progress entries in its, cited by a live spec and
// a built one; R3, with no heading; and R12, whose first heading follows
// fenced code.
func research(l *ledger) {
	history(l)
	write(l.t, filepath.Join(l.root, ".ledger", "research", "01-survey.md"), "# The survey of the five copies\n\nText.\n")
	write(l.t, filepath.Join(l.root, ".ledger", "research", "06-willow.md"), "Notes first.\n\n# Willow, measured\n")
	write(l.t, filepath.Join(l.root, ".ledger", "research", "03-bare.md"), "No heading.\n")
	write(l.t, filepath.Join(l.root, ".ledger", "research", "12-fonts.md"), "```\n# not a heading\n```\n\n## Fonts\n")
	write(l.t, filepath.Join(l.root, ".ledger", "research", "notes.md"), "# No report\n")
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "ipad.md"), "# iPad\n\nDraws on R6.\n")
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "built", "first.md"), "# First\n\nBuilt from R6.\n")
}

func TestResearchReads(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "list-research", args: []string{"list", "research"}},
		{golden: "list-research.json", args: []string{"list", "Research", "--json"}},
		{golden: "show-R6", args: []string{"show", "R6"}},
		{golden: "show-R6.json", args: []string{"show", "R6", "--json"}},
		{golden: "show-R1", args: []string{"show", "R1"}},
		{golden: "show-R1.json", args: []string{"show", "R1", "--json"}},
	}
	l := newLedger(t)
	research(l)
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

func TestListResearchWithNoReportsSaysSo(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"list", "research"}, "no research reports\n"},
		{[]string{"list", "research", "--json"}, `{"reports":[]}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l := newLedger(t)
			if err := os.RemoveAll(filepath.Join(l.root, ".ledger", "research")); err != nil {
				t.Fatal(err)
			}

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %s = %d, stdout %q, stderr %q; want 0, %q and nothing", strings.Join(tt.args, " "), code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestResearchReadsRefuse(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"a filter of entries", []string{"list", "research", "--area", "ipad"}, 2,
			"ledger: --area filters entries, not research reports\n"},
		{"filters of entries", []string{"list", "research", "--unagreed", "--for", "Lee", "--status", "done"}, 2,
			"ledger: --for, --status and --unagreed filter entries, not research reports\n"},
		{"a report no file has", []string{"show", "R9"}, 1,
			"ledger: R9: no such research report: no file in .ledger/research/ has a name starting 09-\n"},
		{"a report's id with a leading zero", []string{"show", "R06"}, 2,
			"ledger: \"R06\" is not an id, such as D7k2mx or D12\n"},
	}
	l := newLedger(t)
	research(l)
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

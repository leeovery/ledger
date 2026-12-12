package cli_test

import (
	"path/filepath"
	"testing"
)

// named names each kind of standing history holds, a research report, ids
// that don't exist, and one id twice.
const named = "We keep D1, D2 and D3 (D4, D5).\nQ1 and Q2, then Q3.\nE1 gave F1; see R6, not R7.\nD9 is new; D1 again.\n"

func TestRefsSaysWhereEachIDStands(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"refs", []string{"refs"}},
		{"refs.json", []string{"refs", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l := newLedger(t)
			history(l)

			code, stdout, stderr := l.run(t.Context(), named, tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 0 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestRefsReadsAFileAsItReadsStdin(t *testing.T) {
	l := newLedger(t)
	history(l)
	write(t, filepath.Join(l.root, "plan.md"), named)
	_, piped, _ := l.run(t.Context(), named, "refs")

	code, stdout, stderr := l.run(t.Context(), "ignored D9", "refs", "plan.md")

	if code != 0 || stdout != piped || stderr != "" {
		t.Errorf("ledger refs plan.md = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, piped)
	}
}

func TestRefsExitsZeroWhateverItFinds(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		args  []string
		want  string
	}{
		{"ids that don't exist", "D9 and Q9", []string{"refs"}, "D9 not found\nQ9 not found\n"},
		{"no ids", "Nothing named.", []string{"refs"}, ""},
		{"no ids, as JSON", "", []string{"refs", "--json"}, `{"refs":[]}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestRefsNamesEachIDAsNotJudgedWhereTheRecordDoesNotReplay(t *testing.T) {
	const unjudged = "not judged: the record doesn't replay"
	tests := []struct {
		name   string
		log    string
		stderr string
	}{
		{"two entries with one id", line("D1") + line("D1"),
			"ledger: .ledger/record.jsonl:2: D1 is already the id of line 1; after a rebase, ledger renumber gives the branch's own entries the next free ids\n"},
		{"a line that isn't JSON", line("D1") + "{\n", "ledger: .ledger/record.jsonl:2: not JSON: it ends before the object does\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), tt.log)
			write(t, filepath.Join(l.root, ".ledger", "research", "06-willow.md"), "# Willow\n")

			code, stdout, stderr := l.run(t.Context(), "D1, R6 and Q9", "refs")

			want := "D1 " + unjudged + "\nR6 research report\nQ9 " + unjudged + "\n"
			if code != 0 || stdout != want || stderr != tt.stderr {
				t.Errorf("ledger refs = %d, stdout %q, stderr %q; want 0, %q and %q", code, stdout, stderr, want, tt.stderr)
			}
		})
	}
}

func TestRefsFailsOnlyWhereItCannotRead(t *testing.T) {
	tests := []struct {
		name  string
		setup func(l *ledger)
		args  []string
		code  int
		want  string
	}{
		{"a file that isn't there", func(*ledger) {}, []string{"refs", "nope.md"}, 1, "ledger: open nope.md: no such file or directory\n"},
		{"two files", func(*ledger) {}, []string{"refs", "a.md", "b.md"}, 2, "ledger: accepts at most 1 arg(s), received 2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			tt.setup(l)

			code, stdout, stderr := l.run(t.Context(), "D1", tt.args...)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want %d, nothing and %q", tt.args, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

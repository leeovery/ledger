package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// tree is a record of questions in parts: Q1 with parts Q2 and Q3, Q2 with
// part Q4, cited by specs/ipad.md, and Q5, part of Q1, in area keys.
func tree(l *ledger) {
	question := func(text string, fields ...string) string {
		return entry("question", append([]string{"by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q(text)}, fields...)...)
	}
	l.add(
		question("Which key?"),
		question("On the iPad?", "part_of", q("Q1")),
		question("On the Mac?", "part_of", q("Q1")),
		question("With a keyboard case?", "part_of", q("Q2")),
		question("On a pedal?", "part_of", q("Q1"), "area", q("keys")),
	)
	write(l.t, filepath.Join(l.root, ".ledger", "specs", "ipad.md"), "# iPad\n\nWaits on Q4.\n")
}

func TestReadsDrawTheTreeOfQuestions(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "show-parts", args: []string{"show", "Q1"}},
		{golden: "show-parts.json", args: []string{"show", "Q1", "--json"}},
		{golden: "area-tree", args: []string{"area", "ipad"}},
		{golden: "area-tree.json", args: []string{"area", "ipad", "--json"}},
		{golden: "area-tree-keys", args: []string{"area", "keys"}},
	}
	l := newLedger(t)
	tree(l)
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

func TestOtherReadsLeavePartsOut(t *testing.T) {
	l := newLedger(t)
	tree(l)

	for _, args := range [][]string{{"list", "--json"}, {"search", "key", "--json"}} {
		code, stdout, stderr := l.run(t.Context(), "", args...)

		if code != 0 || stderr != "" {
			t.Fatalf("ledger %s = %d, stderr %q", strings.Join(args, " "), code, stderr)
		}
		if strings.Contains(stdout, `"parts"`) {
			t.Errorf("ledger %s = %s, want no parts", strings.Join(args, " "), stdout)
		}
	}
}

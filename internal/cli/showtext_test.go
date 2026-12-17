package cli

import (
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestLinesWithNoWhereGiveAProgressEntrysPathsAsNamed(t *testing.T) {
	var out strings.Builder
	progress := record.Entry{Type: record.TypeProgress, Evidence: []string{"research/01-keys.md"}, Specs: []record.SpecName{"keys"}}

	writeProgressLists(&lines{w: &out}, progress)

	if want := "  evidence: .ledger/research/01-keys.md\n  specs: .ledger/specs/keys.md\n"; out.String() != want {
		t.Errorf("writeProgressLists() with the zero where wrote %q, want %q", out.String(), want)
	}
}

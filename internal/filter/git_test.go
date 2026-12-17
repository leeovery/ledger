package filter_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/filter"
)

func TestAttributesPinTheFiltersLinesInTheRecordsAttributes(t *testing.T) {
	want := "* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\npeople.toml -filter -diff\n"

	if got := string(filter.Attributes()); got != want {
		t.Errorf("Attributes() = %q, want %q", got, want)
	}
}

func TestGitConfigRunsTheLedgerAtItsPathAndNeverCachesTextconv(t *testing.T) {
	got := filter.GitConfig("/opt/my tools/ledger")

	want := []filter.Setting{
		{Key: "filter.ledger.process", Value: "'/opt/my tools/ledger' filter"},
		{Key: "filter.ledger.required", Value: "true"},
		{Key: "diff.ledger.textconv", Value: "cat"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("GitConfig() = %q, want %q", got, want)
	}
}

func TestSealsTheFilesTheAttributesSendThroughTheFilter(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/record.jsonl", true},
		{".ledger/sessions/2026-12-01.md", true},
		{".ledger/.gitattributes", false},
		{".ledger/research/.gitattributes", false},
		{".ledger/access/lee", false},
		{".ledger/people.toml", false},
		{".ledger/accessible.md", true},
		{"docs/notes.md", false},
		{".ledger.toml", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := filter.Seals(tt.path); got != tt.want {
				t.Errorf("Seals(%q) = %t, want %t", tt.path, got, tt.want)
			}
		})
	}
}

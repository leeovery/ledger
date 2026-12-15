package filter_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/filter"
)

func TestAttributesPinTheRecordsAttributes(t *testing.T) {
	want := "* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\n"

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

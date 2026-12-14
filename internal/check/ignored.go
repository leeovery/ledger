package check

import (
	"context"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/ignores"
)

// ignoredReport reports, in ignores' words, what of the record git ignores,
// which no commit would hold.
func ignoredReport(ctx context.Context, repo git.Repo) ([]Finding, error) {
	found, err := ignores.Find(ctx, repo)
	if err != nil {
		return nil, err
	}
	findings := make([]Finding, len(found))
	for i, f := range found {
		findings[i] = Finding{Text: f.Report()}
	}
	return findings, nil
}

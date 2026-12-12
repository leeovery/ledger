package check

import (
	"context"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// hooksReport reports, in githooks' words, git's hooks not being Ledger's
// own: why, and what to do.
func hooksReport(ctx context.Context, repo git.Repo) ([]Finding, error) {
	status, err := githooks.Read(ctx, repo)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, text := range status.Reports() {
		findings = append(findings, Finding{Text: text})
	}
	return findings, nil
}

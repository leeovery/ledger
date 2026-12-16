package check

import (
	"context"

	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// hooksReport reports, in githooks' words, what keeps Ledger's git hooks
// from checking the record, then, in claudesetup's, what is missing of Ledger's Claude Code setup
// in the working tree: why, and what to do.
func hooksReport(ctx context.Context, repo git.Repo) ([]Finding, error) {
	status, err := githooks.Read(ctx, repo)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, text := range append(status.Reports(), claudesetup.Read(repo.Dir).Reports()...) {
		findings = append(findings, Finding{Text: text})
	}
	return findings, nil
}

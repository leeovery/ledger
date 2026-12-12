package check

import (
	"context"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// hooksReport reports, in githooks' words, git's hooks not being Ledger's
// own: why, and what to do, for a check of s, as one of git's hooks words
// it where one runs it.
func hooksReport(ctx context.Context, repo git.Repo, s Subject) ([]Finding, error) {
	status, err := githooks.Read(ctx, repo)
	if err != nil {
		return nil, err
	}
	reports := status.Reports()
	if s.hook {
		reports = status.HookReports()
	}
	var findings []Finding
	for _, text := range reports {
		findings = append(findings, Finding{Text: text})
	}
	return findings, nil
}

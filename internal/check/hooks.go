package check

import (
	"context"

	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// hooksReport reports, in githooks' words, git's hooks not being Ledger's
// own, then, in claudesetup's, what is missing of Ledger's Claude Code setup
// in the working tree: why, and what to do. reports gives githooks' lines,
// as the run of the check says them.
func hooksReport(ctx context.Context, repo git.Repo, reports func(githooks.Status) []string) ([]Finding, error) {
	status, err := githooks.Read(ctx, repo)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, text := range append(reports(status), claudesetup.Read(repo.Dir).Reports()...) {
		findings = append(findings, Finding{Text: text})
	}
	return findings, nil
}

// hooksReports are githooks' reports as c's run says them: a run by one of
// git's hooks leaves out that Ledger can't confirm git's hooks check the
// record.
func (c Checker) hooksReports() func(githooks.Status) []string {
	if c.ByHook {
		return githooks.Status.HookReports
	}
	return githooks.Status.Reports
}

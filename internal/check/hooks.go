package check

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// hooksReport reports git's hooks not turned on: core.hooksPath isn't the
// folder at the checkout's root where Ledger's hooks are.
func hooksReport(ctx context.Context, repo git.Repo, root string) ([]Finding, error) {
	set, ok, err := repo.HooksPath(ctx)
	if err != nil {
		return nil, err
	}
	fix := "git config core.hooksPath " + githooks.Dir + " turns them on"
	if !ok {
		return []Finding{{Text: fmt.Sprintf("git hooks aren't turned on: core.hooksPath is unset, so the hooks in %s/ never run; %s", githooks.Dir, fix)}}, nil
	}
	at := set
	if !filepath.IsAbs(at) {
		at = filepath.Join(root, at)
	}
	if filepath.Clean(at) == filepath.Join(root, githooks.Dir) {
		return nil, nil
	}
	return []Finding{{Text: fmt.Sprintf("git hooks aren't turned on: core.hooksPath is %s, not %s; %s", set, githooks.Dir, fix)}}, nil
}

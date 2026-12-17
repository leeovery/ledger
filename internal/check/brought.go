package check

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
)

// broughtFindings are the problems with the commits a subject made with
// Since brings: the first that stored a line plain, and the first merge
// among them whose access the crossing rule refuses.
type broughtFindings struct {
	plain, crossed []Finding
}

// brought is what the commits s brings hold against it, where s is made
// with Since, judged as pre-push judges the commits it sends, where v's
// settings keep the record encrypted (D104, D3vqfn): the first commit that
// stored a line of the record plain, which history keeps however many
// commits cover it, and the first merge, but the tip, whose crossing v's
// own check judges, whose sides both changed the access files with no
// rotate run in it. Its error is a base this repository doesn't hold.
func (c Checker) brought(ctx context.Context, repo git.Repo, v subjectView, s Subject) (broughtFindings, error) {
	if strings.Trim(s.since, "0") == "" || !v.p.Settings.Encrypt {
		return broughtFindings{}, nil
	}
	base, ok, err := repo.Commit(ctx, s.since)
	if err != nil {
		return broughtFindings{}, err
	}
	if !ok {
		return broughtFindings{}, fmt.Errorf("--since %s names no commit this repository holds; fetch the whole history, as actions/checkout does with fetch-depth: 0", s.since)
	}
	var found broughtFindings
	plain, err := storedPlainSince(ctx, repo, v.tip, base)
	if err != nil {
		return broughtFindings{}, err
	}
	found.plain = plain
	found.crossed, err = c.unrotatedSince(ctx, repo, v.tip, base)
	return found, err
}

// storedPlainSince is the first commit tip holds that base doesn't to
// store a file of the record with a line left plain, as StoredPlainSent
// judges a push, with how to rewrite the branch holding it.
func storedPlainSince(ctx context.Context, repo git.Repo, tip, base string) ([]Finding, error) {
	changes, err := repo.ChangesSince(ctx, tip, base, []string{project.Dir})
	if err != nil {
		return nil, err
	}
	for _, ch := range changes {
		found, err := storedPlainBy(ctx, repo, ch)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			continue
		}
		f := found[0]
		f.Text = fmt.Sprintf("stored plain by commit %s, %s%s", ch.Commit, keptEncrypted, rewriteBrought)
		return []Finding{f}, nil
	}
	return nil, nil
}

// rewriteBrought is how to rewrite the branch that brought a commit storing
// a line plain.
const rewriteBrought = "rewrite the branch that holds it from that commit, storing " + project.Dir + "/ again through the filter, and push it again"

// unrotatedSince is the first merge tip holds that base doesn't, tip
// aside, whose access judgeMerge refuses, as UnrotatedSent judges a push,
// with how to make it again.
func (c Checker) unrotatedSince(ctx context.Context, repo git.Repo, tip, base string) ([]Finding, error) {
	merges, err := repo.MergesSince(ctx, tip, base)
	if err != nil {
		return nil, err
	}
	for _, merge := range merges {
		if merge == tip {
			continue
		}
		fault, found, err := judgeMergeCommit(ctx, repo, merge)
		if err != nil {
			return nil, err
		}
		if found {
			fix := fmt.Sprintf("on a machine with Ledger's hooks, undo the merge %s on the branch that holds it, %s, and push the branch again", merge, fault.again)
			return []Finding{{Text: fault.why + "; " + fix}}, nil
		}
	}
	return nil, nil
}

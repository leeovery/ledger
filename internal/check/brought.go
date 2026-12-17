package check

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
)

// broughtFindings are the problems with the commits a subject made with
// Since brings: the first that stored a line plain, and the first merge
// among them whose access the crossing rule refuses; and the base, where
// this repository doesn't hold it, so only the tip was judged.
type broughtFindings struct {
	plain, crossed []Finding
	unheld         string
}

// brought is what the commits s brings hold against it, where s is made
// with Since, judged as pre-push judges the commits it sends, where v's
// settings keep the record encrypted (D104, D3vqfn): the first commit that
// stored a line of the record plain, which history keeps however many
// commits cover it, and the first merge, but the tip, whose crossing v's
// own check judges, whose sides both changed the access files with no
// rotate run in it. A base this repository doesn't hold, as a push forced
// over commits leaves, brings nothing to judge but the tip, and is named.
func (c Checker) brought(ctx context.Context, repo git.Repo, v subjectView, s Subject) (broughtFindings, error) {
	if strings.Trim(s.since, "0") == "" || !v.p.Settings.Encrypt {
		return broughtFindings{}, nil
	}
	base, ok, err := repo.Commit(ctx, s.since)
	if err != nil || !ok {
		return broughtFindings{unheld: s.since}, err
	}
	changes, err := repo.ChangesSince(ctx, v.tip, base, []string{project.Dir})
	if err != nil {
		return broughtFindings{}, err
	}
	var found broughtFindings
	if commit, f, plain, err := firstStoredPlain(ctx, repo, changes); err != nil {
		return broughtFindings{}, err
	} else if plain {
		f.Text = fmt.Sprintf("stored plain by commit %s, %s%s", commit, keptEncrypted, rewriteBrought)
		found.plain = []Finding{f}
	}
	merges, err := repo.MergesSince(ctx, v.tip, base)
	if err != nil {
		return broughtFindings{}, err
	}
	merges = slices.DeleteFunc(merges, func(m string) bool { return m == v.tip })
	if merge, fault, crossed, err := firstUnrotated(ctx, repo, merges); err != nil {
		return broughtFindings{}, err
	} else if crossed {
		found.crossed = []Finding{{Text: fault.why + "; " + c.mendBrought(merge, fault)}}
	}
	return found, nil
}

// rewriteBrought is how to rewrite the branch that brought a commit storing
// a line plain.
const rewriteBrought = "rewrite the branch that holds it from that commit, storing " + project.Dir + "/ again through the filter, and push it again"

// mendBrought is how to mend merge, brought below the tip with fault: on a
// host, as mendHosted says, as no one there can undo it; else undone on
// the branch that holds it, and made again.
func (c Checker) mendBrought(merge string, fault mergeFault) string {
	if c.Hosted {
		return mendHosted
	}
	return fmt.Sprintf("on a machine with Ledger's hooks, undo the merge %s on the branch that holds it; then %s; then push the branch again", merge, fault.again)
}

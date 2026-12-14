// Package ignores finds what of the record git ignores, which no commit
// would hold, and words it, with what to do, the same for check, init and
// migrate.
package ignores

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Ignored is the record's folder, or a file of the record git doesn't
// track, that git ignores, and the rule it ignores it by.
type Ignored struct {
	Path string // from the repository's root; the folder's ends in /
	Rule git.IgnoreRule
}

// Find is what git ignores of the record in the checkout at repo.Dir: the
// record's folder itself, so that a file added there would be ignored; and
// .ledger.toml, and, where the folder isn't ignored, each file under it,
// that git ignores and doesn't track. A file need not be there yet to be
// found, so init can ask before it writes.
func Find(ctx context.Context, repo git.Repo) ([]Ignored, error) {
	var found []Ignored
	rule, ok, err := repo.FolderIgnoredBy(ctx, record.Dir)
	if err != nil {
		return nil, err
	}
	files := []string{settings.File}
	if ok {
		found = append(found, Ignored{Path: record.Dir + "/", Rule: rule})
	} else {
		under, err := repo.IgnoredFiles(ctx, []string{record.Dir})
		if err != nil {
			return nil, err
		}
		files = append(files, under...)
	}
	rules, err := repo.IgnoredBy(ctx, files)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if rule, ok := rules[f]; ok {
			found = append(found, Ignored{Path: f, Rule: rule})
		}
	}
	return found, nil
}

// Report words i as check and migrate say it: what git ignores, by which
// rule and where it is set, and what to do.
func (i Ignored) Report() string {
	return i.Why() + "; " + Fix([]Ignored{i})
}

// Why words what git ignores, by which rule and where it is set, and what
// that costs.
func (i Ignored) Why() string {
	costs := "so no commit holds it"
	if strings.HasSuffix(i.Path, "/") {
		costs = "so no commit holds a file added there"
	}
	return fmt.Sprintf("git ignores %s by the rule %s at %s:%d, %s", i.Path, i.Rule.Pattern, i.Rule.Source, i.Rule.Line, costs)
}

// Why words each of found as Ignored.Why does, together.
func Why(found []Ignored) string {
	whys := make([]string, len(found))
	for i, f := range found {
		whys[i] = f.Why()
	}
	return strings.Join(whys, "; ")
}

// Fix is what to do about found: remove each rule, or narrow it. Forcing a
// file in past a rule is never the fix, as the next file added there is
// ignored all the same.
func Fix(found []Ignored) string {
	rules := make([]string, 0, len(found))
	for _, f := range found {
		rules = append(rules, fmt.Sprintf("%s:%d", f.Rule.Source, f.Rule.Line))
	}
	slices.Sort(rules)
	rules = slices.Compact(rules)
	if len(rules) == 1 {
		return "remove that rule, or narrow it so it ignores nothing in " + record.Dir + "/ or " + settings.File
	}
	return "remove those rules, or narrow each so it ignores nothing in " + record.Dir + "/ or " + settings.File
}

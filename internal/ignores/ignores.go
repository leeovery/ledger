// Package ignores finds what of the record git ignores, which no commit
// would hold, and words it, with what to do, the same for check, init and
// migrate.
package ignores

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Ignored is what one rule of git's ignores of the record: the record's
// folder alone, or the files, and folders init makes, that git doesn't
// track.
type Ignored struct {
	// Paths are from the repository's root, in the order found; a folder's
	// ends in /.
	Paths []string
	Rule  git.IgnoreRule
}

// Find is what git ignores of the record in the checkout at repo.Dir, a
// finding for each rule. It asks about the record's folder itself, so that
// a file added there would be ignored; then .ledger.toml, the paths
// planned, which init is about to write and which need not be there yet,
// and, where the folder isn't ignored, each file under it that Ledger reads
// and git ignores and doesn't track: the log and the Markdown files. Any
// other file there is the project's own, such as a .DS_Store ignored on
// purpose. Where the folder is ignored, it stands for every path in it.
func Find(ctx context.Context, repo git.Repo, planned ...string) ([]Ignored, error) {
	rule, folderIgnored, err := repo.FolderIgnoredBy(ctx, record.Dir)
	if err != nil {
		return nil, err
	}
	files := []string{settings.File}
	if !folderIgnored {
		more, err := inFolder(ctx, repo, planned)
		if err != nil {
			return nil, err
		}
		files = withNew(files, more)
	}
	rules, err := repo.IgnoredBy(ctx, files)
	if err != nil {
		return nil, err
	}
	if !folderIgnored {
		return byRule(files, rules), nil
	}
	folder := record.Dir + "/"
	if rules == nil {
		rules = make(map[string]git.IgnoreRule)
	}
	rules[folder] = rule
	return byRule(slices.Concat([]string{folder}, files), rules), nil
}

// inFolder are the paths in the record's folder Find asks git about, where
// the folder isn't ignored: those planned, then the files Ledger reads
// there that git ignores and doesn't track.
func inFolder(ctx context.Context, repo git.Repo, planned []string) ([]string, error) {
	under, err := repo.IgnoredFiles(ctx, []string{record.Dir})
	if err != nil {
		return nil, err
	}
	return slices.Concat(planned, slices.DeleteFunc(under, notRead)), nil
}

// withNew is paths with each of more it doesn't hold added, in order.
func withNew(paths, more []string) []string {
	for _, p := range more {
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	return paths
}

// notRead reports whether Ledger never reads the file at p, under the
// record's folder: anything but the log and the Markdown files, and any
// file whose name starts with a dot, such as an editor's lock or a Mac's
// ._ file, as Ledger writes none.
func notRead(p string) bool {
	return strings.HasPrefix(path.Base(p), ".") || p != record.LogPath && path.Ext(p) != ".md"
}

// byRule groups the paths rules ignores by the rule, in the order of each
// rule's first path.
func byRule(paths []string, rules map[string]git.IgnoreRule) []Ignored {
	var found []Ignored
	for _, p := range paths {
		rule, ok := rules[p]
		if !ok {
			continue
		}
		if i := slices.IndexFunc(found, func(f Ignored) bool { return f.Rule == rule }); i >= 0 {
			found[i].Paths = append(found[i].Paths, p)
		} else {
			found = append(found, Ignored{Paths: []string{p}, Rule: rule})
		}
	}
	return found
}

// Report words i as check and migrate say it: what git ignores, by which
// rule and where it is set, and what to do.
func (i Ignored) Report() string {
	return i.Why() + "; " + Fix([]Ignored{i})
}

// Why words what git ignores by the rule, where the rule is set, and what
// that costs: several paths by their count, and the first of them.
func (i Ignored) Why() string {
	rule := fmt.Sprintf("by the rule %s at %s:%d", i.Rule.Pattern, i.Rule.Source, i.Rule.Line)
	switch first := i.Paths[0]; {
	case len(i.Paths) > 1:
		return fmt.Sprintf("git ignores %d files of the record %s, %s among them, so no commit holds them", len(i.Paths), rule, first)
	case strings.HasSuffix(first, "/"):
		return fmt.Sprintf("git ignores %s %s, so no commit holds a file added there", first, rule)
	default:
		return fmt.Sprintf("git ignores %s %s, so no commit holds it", first, rule)
	}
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
	rules := make(map[git.IgnoreRule]bool)
	for _, f := range found {
		rules[f.Rule] = true
	}
	if len(rules) == 1 {
		return "remove that rule, or narrow it so it ignores nothing in " + record.Dir + "/ or " + settings.File
	}
	return "remove those rules, or narrow each so it ignores nothing in " + record.Dir + "/ or " + settings.File
}

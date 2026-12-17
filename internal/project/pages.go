package project

import (
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// planPage is format 1's page of what is in flight, which format 2 renamed
// now.md.
const planPage = Dir + "/plan.md"

// nowFormat is the format from which what is in flight is now.md.
const nowFormat = 2

// InFlight is the page of what is in flight in a record at format, from the
// repository's root: .ledger/plan.md at format 1, .ledger/now.md from 2.
func InFlight(format int) string {
	if format < nowFormat {
		return planPage
	}
	return record.NowPage
}

// CurrentPicture are the pages every project at format has, by their paths
// from the repository's root: .ledger/product.md, what is in flight and
// glossary.md.
func CurrentPicture(format int) []string {
	return []string{record.ProductPage, InFlight(format), record.GlossaryPage}
}

// defaultPatterns are the patterns of the pages every project has, beside
// the current picture: the roadmap, the areas' own pages, and the live
// specs. One that matches no file is fine, as a project has none of them
// until its first.
func defaultPatterns() []string {
	return []string{record.RoadmapPage, Dir + "/product/*.md", SpecsDir + "/*.md"}
}

// Pages are the files whose citations a check holds to the record: the
// current picture, the default patterns' files, and the files the settings'
// pages name. Each of those is a path from the repository's root, or a
// pattern, whose * stands for any run of characters within one folder's or
// file's name.
type Pages struct {
	picture []string // the current picture, at the project's format
	entries []string // the settings' pages, cleaned, each once
}

// Pages are the project's pages.
func (p Project) Pages() Pages {
	return PagesOf(p.Settings)
}

// PagesOf are the pages of a project whose settings are s.
func PagesOf(s settings.Settings) Pages {
	var entries []string
	for _, e := range s.Pages {
		if e = pageEntry(e); !slices.Contains(entries, e) {
			entries = append(entries, e)
		}
	}
	return Pages{picture: CurrentPicture(s.Format), entries: entries}
}

// pageEntry is a pages entry as it is matched, cleaned.
func pageEntry(e string) string {
	return path.Clean(e)
}

// In are the pages tree holds, by path: the current picture's, then each
// default pattern's and each entry's matches, in order, each file once, a
// file two of them reach, such as a link and its target, under the first.
func (ps Pages) In(tree Tree) []string {
	var found []string
	reached := make(map[string]bool)
	for _, f := range ps.matched(tree.Files()) {
		if to := tree.Target(f); !reached[to] {
			reached[to] = true
			found = append(found, f)
		}
	}
	return found
}

// Links are the links among the pages that lead to no file tree holds, in
// order, each once.
func (ps Pages) Links(tree Tree) []git.Link {
	byPath := make(map[string]git.Link)
	var paths []string
	for _, l := range tree.Links() {
		byPath[l.Path] = l
		paths = append(paths, l.Path)
	}
	var links []git.Link
	for _, p := range ps.matched(paths) {
		links = append(links, byPath[p])
	}
	return links
}

// matched are the pages among paths: the current picture's, then each
// default pattern's and each entry's matches, in order, each once.
func (ps Pages) matched(paths []string) []string {
	var found []string
	for _, f := range ps.picture {
		if slices.Contains(paths, f) {
			found = append(found, f)
		}
	}
	for _, e := range ps.patterns() {
		for _, f := range matching(paths, e) {
			if !slices.Contains(found, f) {
				found = append(found, f)
			}
		}
	}
	return found
}

// patterns are the default patterns, then the settings' entries.
func (ps Pages) patterns() []string {
	return append(defaultPatterns(), ps.entries...)
}

// Unmatched are the settings' entries that match no file tree holds, nor a
// link: each would turn the check of its pages off without a word. An
// entry that is a default pattern is never among them, as a default
// matching nothing is fine.
func (ps Pages) Unmatched(tree Tree) []string {
	paths := tree.Files()
	for _, l := range tree.Links() {
		paths = append(paths, l.Path)
	}
	var none []string
	for _, e := range ps.entries {
		if !slices.Contains(defaultPatterns(), e) && len(matching(paths, e)) == 0 {
			none = append(none, e)
		}
	}
	return none
}

// Holds reports whether f, a path from the repository's root, is a page.
func (ps Pages) Holds(f string) bool {
	if slices.Contains(ps.picture, f) {
		return true
	}
	return !notPage(f) && slices.ContainsFunc(ps.patterns(), func(e string) bool { return matches(e, f) })
}

// Under are the paths from the repository's root under which every page
// lies, "." for the whole repository, for listing what a tree holds of
// them.
func (ps Pages) Under() []string {
	under := slices.Clone(ps.picture)
	for _, e := range ps.patterns() {
		parts := strings.Split(e, "/")
		fixed := slices.IndexFunc(parts, func(part string) bool { return strings.Contains(part, "*") })
		if fixed < 0 {
			fixed = len(parts)
		}
		under = append(under, path.Join(append([]string{"."}, parts[:fixed]...)...))
	}
	return under
}

// Matching are the files tree holds that the entry, as Pages holds it,
// matches, in order.
func Matching(entry string, tree Tree) []string {
	return matching(tree.Files(), entry)
}

// notPage reports whether f, a path from the repository's root, is a file
// no page may be: the settings, the log, or a built spec, which records what
// was built then, so cites what has since been replaced.
func notPage(f string) bool {
	return f == settings.File || f == LogPath || IsBuiltSpec(f)
}

// matching are the files among files that the entry matches, in order;
// never the settings or the log.
func matching(files []string, entry string) []string {
	var found []string
	for _, f := range files {
		if matches(entry, f) && !notPage(f) {
			found = append(found, f)
		}
	}
	return found
}

// matches reports whether the path f matches the entry, part by part.
func matches(entry, f string) bool {
	parts, names := strings.Split(entry, "/"), strings.Split(f, "/")
	if len(parts) != len(names) {
		return false
	}
	for i := range parts {
		if !matchesName(parts[i], names[i]) {
			return false
		}
	}
	return true
}

// matchesName reports whether name matches part, one part of an entry,
// whose each * stands for any run of characters.
func matchesName(part, name string) bool {
	pieces := strings.Split(part, "*")
	first, last := pieces[0], pieces[len(pieces)-1]
	if len(pieces) == 1 {
		return part == name
	}
	if !strings.HasPrefix(name, first) {
		return false
	}
	rest := name[len(first):]
	for _, piece := range pieces[1 : len(pieces)-1] {
		i := strings.Index(rest, piece)
		if i < 0 {
			return false
		}
		rest = rest[i+len(piece):]
	}
	return len(rest) >= len(last) && strings.HasSuffix(rest, last)
}

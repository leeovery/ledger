package renumber

import (
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Texts are files' texts, by their paths from the repository's root.
type Texts map[string][]byte

// Report are the lines renumbering leaves for a person to fix, as each names
// an id it moved, by file then line: every such line of a page, and the
// branch's own such lines of each session file, found by a line diff against
// base, the default branch's text. A page or a session file holds mentions
// renumbering can't tell apart, so it never rewrites one.
func Report(moved []record.Renumbered, sc record.Scanner, pages, sessions, base Texts) []Change {
	r := reporting{moved: moved, sc: sc}
	var found []Change
	for _, f := range slices.Sorted(maps.Keys(pages)) {
		lines := slices.Collect(strings.Lines(string(pages[f])))
		found = append(found, r.lines(f, lines, nil)...)
	}
	for _, f := range slices.Sorted(maps.Keys(sessions)) {
		if _, isPage := pages[f]; isPage {
			continue
		}
		lines := slices.Collect(strings.Lines(string(sessions[f])))
		found = append(found, r.lines(f, lines, ownLines(slices.Collect(strings.Lines(string(base[f]))), lines))...)
	}
	return found
}

// reporting finds the lines naming the ids moved.
type reporting struct {
	moved []record.Renumbered
	sc    record.Scanner
}

// lines are those of the file f naming an id moved, among those own marks;
// all of them where own is nil.
func (r reporting) lines(f string, lines []string, own []bool) []Change {
	var found []Change
	for i, line := range lines {
		if own != nil && !own[i] {
			continue
		}
		mentions := r.sc.Mentions(line)
		var moved []record.Renumbered
		for _, m := range r.moved {
			if slices.ContainsFunc(mentions, func(at record.Mention) bool { return at.ID == m.From }) {
				moved = append(moved, m)
			}
		}
		if len(moved) > 0 {
			found = append(found, Change{File: f, Line: i + 1, Moved: moved})
		}
	}
	return found
}

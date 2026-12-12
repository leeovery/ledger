package renumber

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Texts are files' texts, by their paths from the repository's root.
type Texts map[string][]byte

// Report are the lines renumbering asks about, as each names an id it
// moved, by file then line: the branch's own lines of each page and session
// file in head, found by a line diff against base, the default branch's
// text. A line the default branch wrote means its own entry by the id, so it
// is never asked about. A page or a session file holds mentions renumbering
// can't tell apart, so it never rewrites one.
func Report(moved []record.Renumbered, sc record.Scanner, head, base Texts) []Change {
	r := reporting{moved: moved, sc: sc}
	var found []Change
	for _, f := range slices.Sorted(maps.Keys(head)) {
		lines := slices.Collect(strings.Lines(string(head[f])))
		found = append(found, r.lines(f, lines, ownLines(slices.Collect(strings.Lines(string(base[f]))), lines))...)
	}
	return found
}

// reporting finds the lines naming the ids moved.
type reporting struct {
	moved []record.Renumbered
	sc    record.Scanner
}

// lines are those of the file f naming an id moved, among those own marks.
func (r reporting) lines(f string, lines []string, own []bool) []Change {
	var found []Change
	for i, line := range lines {
		if !own[i] {
			continue
		}
		mentions := r.sc.Mentions(line)
		c := Change{File: f, Line: i + 1}
		for _, m := range r.moved {
			switch n := countOf(mentions, m.From); {
			case n > 1:
				c.Many = append(c.Many, m.From)
				fallthrough
			case n == 1:
				c.Moved = append(c.Moved, m)
			}
		}
		if len(c.Moved) > 0 {
			found = append(found, c)
		}
	}
	return found
}

// countOf is how many of the mentions name id.
func countOf(mentions []record.Mention, id record.ID) int {
	n := 0
	for _, at := range mentions {
		if at.ID == id {
			n++
		}
	}
	return n
}

// Question asks, of a page's or a session file's line that mentions ids
// renumbering moved, whether each mention means the branch's entry, and
// says what to do where one does: a page's line is fixed by hand; a session
// file's stays as it was said, and the move goes in a note at the end of
// today's session file.
func (c Change) Question() string {
	asks := make([]string, len(c.Moved))
	for i, m := range c.Moved {
		asks[i] = fmt.Sprintf("does %s here mean the branch's entry, now %s?", m.From, m.To)
		if slices.Contains(c.Many, m.From) {
			asks[i] = fmt.Sprintf("it mentions %s more than once: does any of them mean the branch's entry, now %s?", m.From, m.To)
		}
	}
	then := "if so, fix the line by hand"
	if project.IsSession(c.File) {
		then = "if so, the line stays as it is, and the move goes in a note at the end of today's session file"
	}
	return strings.Join(asks, " ") + " " + then
}

// Moves words moves: "D2 is now D3, D3 is now D4".
func Moves(list []record.Renumbered) string {
	words := make([]string, len(list))
	for i, m := range list {
		words[i] = fmt.Sprintf("%s is now %s", m.From, m.To)
	}
	return strings.Join(words, ", ")
}

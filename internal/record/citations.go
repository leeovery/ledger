package record

import (
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
)

// Citation is an id a text cites, and whether the marker of Claude's call
// follows it.
type Citation struct {
	ID     ID
	Line   int // from 1
	Marked bool
}

// Cited is what a text cites: each id, and each range of ids it names, in
// order.
type Cited struct {
	Citations []Citation
	Ranges    []Range
}

// IDs are the ids cited, each once, in the order first cited.
func (c Cited) IDs() []ID {
	var ids []ID
	seen := make(map[ID]bool)
	for _, ct := range c.Citations {
		if !seen[ct.ID] {
			seen[ct.ID] = true
			ids = append(ids, ct.ID)
		}
	}
	return ids
}

// marks are the marker of Claude's call as a text writes it after an id,
// with either apostrophe.
var marks = []string{" " + ClaudesCall, " " + strings.ReplaceAll(ClaudesCall, "'", "’")}

// Cites is what text cites, the one judge of which ids a page or a plan
// cites. An id in fenced code, or in a code span holding more than the id,
// is no citation, so a word that only looks like an id goes in a code span
// with what goes with it; nor is a range in either. An id a code span holds
// alone is one, and its marker follows the span.
func (sc Scanner) Cites(text string) Cited {
	var c Cited
	for n, line := range markdown.Unfenced(text) {
		spans := markdown.CodeSpans(line)
		mentions := sc.inLine(line, n)
		for _, r := range ranges(line, n, mentions) {
			if _, coded := spanAround(spans, r.Start, r.Start+len(r.Text)); !coded {
				c.Ranges = append(c.Ranges, r)
			}
		}
		for _, m := range mentions {
			if markAt, cited := citation(line, spans, m); cited {
				c.Citations = append(c.Citations, Citation{ID: m.ID, Line: n, Marked: markedAt(line, markAt)})
			}
		}
	}
	return c
}

// citation reports whether the mention m is a citation, and where the
// marker of Claude's call after it would start: an id outside code spans,
// its marker right after it, or one a code span holds alone, its marker
// after the span.
func citation(line string, spans []markdown.CodeSpan, m Mention) (int, bool) {
	s, coded := spanAround(spans, m.Start, m.End)
	if !coded {
		return m.End, true
	}
	return s.End, s.Holds(line) == string(m.ID)
}

// spanAround is the code span that holds the text from start to end, if
// one does.
func spanAround(spans []markdown.CodeSpan, start, end int) (markdown.CodeSpan, bool) {
	for _, s := range spans {
		if start >= s.ContentStart && end <= s.ContentEnd {
			return s, true
		}
	}
	return markdown.CodeSpan{}, false
}

// markedAt reports whether the marker of Claude's call starts at the byte
// at of line.
func markedAt(line string, at int) bool {
	for _, mark := range marks {
		if strings.HasPrefix(line[at:], mark) {
			return true
		}
	}
	return false
}

package record

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/leeovery/ledger/internal/markdown"
)

// Mention is an id a text names, and where it sits.
type Mention struct {
	ID    ID
	Line  int // from 1
	Start int // the byte the id starts at, in its line
	End   int // the byte after it
}

// Range is two ids of one kind joined as a range, as "D1 to D3", "D1–D3" or
// "D1...D3", or an id joined with no space to a bare number by a dash or an
// ellipsis, as "D1-3" or "D1…3". A range hides the ids inside it.
type Range struct {
	Text  string
	Line  int // from 1
	Start int // the byte it starts at, in its line
}

var (
	// joiner joins two ids as a range: "to" or "through" between spaces, or
	// a dash or an ellipsis, spaced or not.
	joiner = regexp.MustCompile(`^(?:\s+(?:to|through)\s+|\s*(?:-|–|—|…|\.\.\.?)\s*)`)
	// toNumber joins an id to a bare number by a dash or an ellipsis,
	// unspaced; the number stands as a word of its own.
	toNumber = regexp.MustCompile(`^(?:-|–|—|…|\.\.\.?)[0-9]+`)
)

// Scanner finds the ids a text names: a kind's prefix, or a research
// report's, then a number, standing as a word of its own, with no letter,
// digit or underscore of any script either side. It is the one reader of ids
// in text.
type Scanner struct {
	id *regexp.Regexp
}

// Scanner reads the ids of these kinds, and the research reports'.
func (ks Kinds) Scanner() Scanner {
	prefixes := []string{regexp.QuoteMeta(string(ResearchPrefix))}
	for _, k := range ks.table {
		prefixes = append(prefixes, regexp.QuoteMeta(string(k.Prefix)))
	}
	// Longest first, so a prefix that starts another doesn't stop the match short.
	slices.SortFunc(prefixes, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return Scanner{id: regexp.MustCompile(`(?:` + strings.Join(prefixes, "|") + `)[1-9][0-9]{0,8}`)}
}

// spans are where text names an id, each its start and end. A match the
// search passes over starts after a letter or a digit of the one before it,
// so it could stand as no id either.
func (sc Scanner) spans(text string) [][]int {
	var found [][]int
	for _, at := range sc.id.FindAllStringIndex(text, -1) {
		if startsWord(text, at[0]) && endsWord(text, at[1]) {
			found = append(found, at)
		}
	}
	return found
}

// startsWord reports whether a word may start at the byte start of text: no
// letter, digit, mark or underscore of any script right before it.
func startsWord(text string, start int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	return !inWord(before)
}

// endsWord reports whether a word may end at the byte end of text: no
// letter, digit, mark or underscore of any script right after it.
func endsWord(text string, end int) bool {
	after, _ := utf8.DecodeRuneInString(text[end:])
	return !inWord(after)
}

func inWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// Mentions are the ids text names, in order.
func (sc Scanner) Mentions(text string) []Mention {
	var found []Mention
	for n, line := range markdown.Lines(text) {
		found = append(found, sc.inLine(line, n)...)
	}
	return found
}

func (sc Scanner) inLine(line string, n int) []Mention {
	var found []Mention
	for _, at := range sc.spans(line) {
		found = append(found, Mention{ID: ID(line[at[0]:at[1]]), Line: n, Start: at[0], End: at[1]})
	}
	return found
}

// Ranges are the id ranges text names, in order.
func (sc Scanner) Ranges(text string) []Range {
	var found []Range
	for n, line := range markdown.Lines(text) {
		mentions := sc.inLine(line, n)
		for i, m := range mentions {
			if end, ok := rangeEnd(line, m, mentions[i+1:]); ok {
				found = append(found, Range{Text: line[m.Start:end], Line: n, Start: m.Start})
			}
		}
	}
	return found
}

// rangeEnd is where a range starting at the mention m ends, if one does:
// at the next id, where a joiner leads to one of m's kind, or at the bare
// number a dash joins to m.
func rangeEnd(line string, m Mention, after []Mention) (int, bool) {
	rest := line[m.End:]
	if j := joiner.FindStringIndex(rest); j != nil && len(after) > 0 {
		next := after[0]
		if next.Start == m.End+j[1] && next.ID.Prefix() == m.ID.Prefix() {
			return next.End, true
		}
	}
	if j := toNumber.FindStringIndex(rest); j != nil && endsWord(line, m.End+j[1]) {
		return m.End + j[1], true
	}
	return 0, false
}

// rewrite is text with each id it names replaced by what to gives for it,
// every one at once, so a chain such as D4 to D6 and D6 to D8 moves each id
// once.
func (sc Scanner) rewrite(text string, to func(ID) ID) string {
	var b strings.Builder
	last := 0
	for _, at := range sc.spans(text) {
		b.WriteString(text[last:at[0]])
		b.WriteString(string(to(ID(text[at[0]:at[1]]))))
		last = at[1]
	}
	b.WriteString(text[last:])
	return b.String()
}

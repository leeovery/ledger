// Package markdown reads what Ledger needs of Markdown text: its headings
// outside fenced code, each with the slug a said or cites names it by; its
// lines outside fenced code; and a line's code spans.
package markdown

import (
	"iter"
	"strings"
	"unicode"
)

// Heading is one heading of a file, outside fenced code.
type Heading struct {
	Line  int    // from 1
	Level int    // 1 to 6, the number of #s
	Text  string // the words after the #s, trimmed
	// Path is the slug of this heading and of each heading it sits under,
	// outermost first, nested by level as Markdown nests them.
	Path []string
}

// Headings are text's headings, in order. A heading is up to three spaces,
// one to six #s, then a space, a tab or the line's end. Lines inside fenced
// code are not read.
func Headings(text string) []Heading {
	var (
		found []Heading
		chain []Heading
	)
	for n, line := range Unfenced(text) {
		level, words, ok := heading(line)
		if !ok {
			continue
		}
		for len(chain) > 0 && chain[len(chain)-1].Level >= level {
			chain = chain[:len(chain)-1]
		}
		h := Heading{Line: n, Level: level, Text: words}
		chain = append(chain, h)
		h.Path = make([]string, len(chain))
		for i, c := range chain {
			h.Path[i] = Slug(c.Text)
		}
		found = append(found, h)
	}
	return found
}

// SlugPattern is a regular expression matching any slug Slug gives but the
// empty one: letters, their marks and digits in any script, underscores and
// hyphens.
const SlugPattern = `[\p{L}\p{M}\p{Nd}_-]+`

// Slug is how a said or cites names a heading: lower-cased, stripped of all
// but letters, digits, underscores, hyphens and spaces, each space turned to
// a hyphen. Letters and digits are those of any script, and a letter keeps
// its combining marks, without normalising, so headings that differ only in
// a mark keep slugs of their own.
func Slug(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(heading)) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Lines yields text's lines with their numbers from 1, each without its line
// ending.
func Lines(text string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		n := 0
		for line := range strings.Lines(text) {
			n++
			if !yield(n, strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")) {
				return
			}
		}
	}
}

// Unfenced yields text's lines as Lines does, leaving out fenced code. A
// fence opens on a run of three or more backticks or tildes, and closes on a
// line holding only a run of the same character at least as long.
func Unfenced(text string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		open := ""
		for n, line := range Lines(text) {
			run, rest, isFence := fence(line)
			switch {
			case open == "" && isFence:
				open = run
			case open == "":
				if !yield(n, line) {
					return
				}
			case isFence && run[0] == open[0] && len(run) >= len(open) && strings.TrimSpace(rest) == "":
				open = ""
			}
		}
	}
}

// fence reads line as a code fence: its run of backticks or tildes, and what
// follows the run.
func fence(line string) (run, rest string, ok bool) {
	rest = trimIndent(line)
	if rest == "" || (rest[0] != '`' && rest[0] != '~') {
		return "", "", false
	}
	end := len(rest) - len(strings.TrimLeft(rest, rest[:1]))
	if end < 3 {
		return "", "", false
	}
	return rest[:end], rest[end:], true
}

// heading reads line as an ATX heading: its level and its words, without a
// closing run of #s.
func heading(line string) (level int, words string, ok bool) {
	rest := trimIndent(line)
	level = len(rest) - len(strings.TrimLeft(rest, "#"))
	if level < 1 || level > 6 {
		return 0, "", false
	}
	rest = rest[level:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return 0, "", false
	}
	return level, strings.TrimSpace(withoutClosing(rest)), true
}

// withoutClosing is a heading's words, rest, without their closing run of
// #s: a run that is all the words, or follows a space or a tab.
func withoutClosing(rest string) string {
	rest = strings.TrimRight(rest, " \t")
	open := strings.TrimRight(rest, "#")
	if open == rest || (open != "" && !strings.HasSuffix(open, " ") && !strings.HasSuffix(open, "\t")) {
		return rest
	}
	return open
}

// trimIndent drops up to three leading spaces; a fourth makes the line
// indented code, so it is returned with its indent and reads as no heading.
func trimIndent(line string) string {
	for i := range 4 {
		if i == len(line) || line[i] != ' ' {
			return line[i:]
		}
	}
	return line
}

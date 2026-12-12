package markdown

import "strings"

// CodeSpan is a code span on a line, by byte: where it starts and ends, its
// backticks included, and where what it holds starts and ends.
type CodeSpan struct {
	Start, End               int
	ContentStart, ContentEnd int
}

// Holds is what the span holds, without the spaces either side.
func (s CodeSpan) Holds(line string) string {
	return strings.TrimSpace(line[s.ContentStart:s.ContentEnd])
}

// CodeSpans are line's code spans, in order. A span opens on a run of
// backticks not escaped by a backslash, and closes on the next run of as
// many; a run that nothing closes is backticks as they are.
func CodeSpans(line string) []CodeSpan {
	var spans []CodeSpan
	for i := 0; i < len(line); {
		switch line[i] {
		case '\\':
			i += 2
			continue
		case '`':
		default:
			i++
			continue
		}
		run := backticks(line, i)
		closing := closingRun(line, i+run, run)
		if closing < 0 {
			i += run
			continue
		}
		spans = append(spans, CodeSpan{Start: i, End: closing + run, ContentStart: i + run, ContentEnd: closing})
		i = closing + run
	}
	return spans
}

// closingRun is where the first run of exactly n backticks in line, at or
// after from, starts; -1 where there is none.
func closingRun(line string, from, n int) int {
	for j := from; j < len(line); {
		if line[j] != '`' {
			j++
			continue
		}
		run := backticks(line, j)
		if run == n {
			return j
		}
		j += run
	}
	return -1
}

// backticks is how many backticks run from the byte at in line.
func backticks(line string, at int) int {
	return len(line[at:]) - len(strings.TrimLeft(line[at:], "`"))
}

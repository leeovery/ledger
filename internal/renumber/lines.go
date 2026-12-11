package renumber

import (
	"slices"
	"strings"
)

// ownLines marks the lines of head that aren't base's: those a longest
// common subsequence of the two leaves out. A line is compared without its
// line ending. The lines both open and close with are trimmed first, so a
// file only added to at its end costs nothing.
func ownLines(base, head []string) []bool {
	own := make([]bool, len(head))
	same := func(i, j int) bool { return trimEnding(base[i]) == trimEnding(head[j]) }
	lead := 0
	for lead < len(base) && lead < len(head) && same(lead, lead) {
		lead++
	}
	tail := 0
	for tail < len(base)-lead && tail < len(head)-lead && same(len(base)-1-tail, len(head)-1-tail) {
		tail++
	}
	b, h := base[lead:len(base)-tail], head[lead:len(head)-tail]
	// longest[i][j] is the longest common subsequence of b[i:] and h[j:].
	longest := make([][]int32, len(b)+1)
	for i := range longest {
		longest[i] = make([]int32, len(h)+1)
	}
	for i := range slices.Backward(b) {
		for j := range slices.Backward(h) {
			if same(lead+i, lead+j) {
				longest[i][j] = longest[i+1][j+1] + 1
			} else {
				longest[i][j] = max(longest[i+1][j], longest[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for j < len(h) {
		switch {
		case i < len(b) && same(lead+i, lead+j):
			i, j = i+1, j+1
		case i < len(b) && longest[i+1][j] >= longest[i][j+1]:
			i++
		default:
			own[lead+j] = true
			j++
		}
	}
	return own
}

func trimEnding(line string) string {
	return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
}

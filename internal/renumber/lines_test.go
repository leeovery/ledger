package renumber

import (
	"slices"
	"strings"
	"testing"
)

func TestOwnLinesAreThoseTheDefaultBranchDoesNotHoldInPlace(t *testing.T) {
	tests := []struct {
		name string
		base string
		head string
		want string // a mark for each of head's lines: + its own, . base's
	}{
		{"a new file", "", "a\nb\n", "++"},
		{"the same file", "a\nb\n", "a\nb\n", ".."},
		{"added to at the end", "a\nb\n", "a\nb\nc\nd\n", "..++"},
		{"added to in the middle", "a\nb\n", "a\nx\nb\n", ".+."},
		{"a line the same as one of base's, added after", "We chose D2.\n## Next\n", "We chose D2.\n## Next\nWe chose D2.\n", "..+"},
		{"a line the same as one of base's, added before", "## Next\nWe chose D2.\n", "We chose D2.\n## Next\nWe chose D2.\n", "+.."},
		{"base's lines removed", "a\nb\nc\n", "a\nc\n", ".."},
		{"a line changed", "a\nb\nc\n", "a\nB\nc\n", ".+."},
		{"each side with lines of its own", "a\nmain\nz\n", "a\nbranch\nz\n", ".+."},
		{"line endings aside", "a\r\nb", "a\nb\n", ".."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own := ownLines(slices.Collect(strings.Lines(tt.base)), slices.Collect(strings.Lines(tt.head)))

			var got strings.Builder
			for _, o := range own {
				if o {
					got.WriteByte('+')
				} else {
					got.WriteByte('.')
				}
			}
			if got.String() != tt.want {
				t.Errorf("ownLines(%q, %q) = %s, want %s", tt.base, tt.head, got.String(), tt.want)
			}
		})
	}
}

func FuzzOwnLines(f *testing.F) {
	f.Add("a\nb\n", "a\nx\nb\nb\n")
	f.Add("# 1 Dec\n\nMain chose D2.\n", "# 1 Dec\n\nMain chose D2.\n\nMain chose D2.\n")
	f.Add("a\r\nb", "b\na\n")
	f.Fuzz(func(t *testing.T, base, head string) {
		baseLines, headLines := slices.Collect(strings.Lines(base)), slices.Collect(strings.Lines(head))

		own := ownLines(baseLines, headLines)

		var kept []string
		for i, line := range headLines {
			if !own[i] {
				kept = append(kept, trimEnding(line))
			}
		}
		rest := kept
		for _, line := range baseLines {
			if len(rest) > 0 && rest[0] == trimEnding(line) {
				rest = rest[1:]
			}
		}
		if len(rest) > 0 {
			t.Errorf("ownLines(%q, %q) keeps %q as base's, which base doesn't hold in that order", base, head, kept)
		}
		if base == head && slices.Contains(own, true) {
			t.Errorf("ownLines(%q, %q) of the same text marks %v", base, head, own)
		}
	})
}

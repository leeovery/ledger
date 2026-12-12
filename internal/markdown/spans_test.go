package markdown

import (
	"slices"
	"strconv"
	"testing"
)

func TestCodeSpans(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string // what each span holds
	}{
		{"none", "Plain D1 text.", nil},
		{"one", "See `D1` here.", []string{"D1"}},
		{"two", "`D1` and `ledger show D2`", []string{"D1", "ledger show D2"}},
		{"spaces either side left out", "`` D1 ``", []string{"D1"}},
		{"a run of two holding a backtick", "``a ` b``", []string{"a ` b"}},
		{"a run nothing closes, as it is", "a ` b", nil},
		{"a run closed only by one as long", "``a` b", nil},
		{"an escaped backtick opens none", "\\`D1` and D2", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, s := range CodeSpans(tt.line) {
				got = append(got, s.Holds(tt.line))
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("CodeSpans(%q) hold %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

func TestCodeSpansAreWhereTheirBackticksAre(t *testing.T) {
	line := "a `D1` b"

	got := CodeSpans(line)

	want := []CodeSpan{{Start: 2, End: 6, ContentStart: 3, ContentEnd: 5}}
	if !slices.Equal(got, want) {
		t.Errorf("CodeSpans(%q) = %+v, want %+v", line, got, want)
	}
}

func TestUnfencedLeavesOutFencedCode(t *testing.T) {
	text := "D1\n```\nD2\n```\nD3\n~~~~\nD4\n~~~\nD5\n~~~~\n"

	var got []string
	for n, line := range Unfenced(text) {
		got = append(got, strconv.Itoa(n)+" "+line)
	}

	want := []string{"1 D1", "5 D3"}
	if !slices.Equal(got, want) {
		t.Errorf("Unfenced(%q) = %q, want %q", text, got, want)
	}
}

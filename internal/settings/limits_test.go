package settings

import (
	"strings"
	"testing"
)

func TestPageLimit(t *testing.T) {
	s := Settings{PageLimits: map[string]int{".ledger/glossary.md": 120, ".ledger/specs/billing.md": 900, "docs/build.md": 2000}}
	tests := []struct {
		page        string
		wantLines   int
		wantLimited bool
	}{
		{".ledger/product.md", 300, true},
		{".ledger/product/ipad.md", 300, true},
		{"CLAUDE.md", 0, false},
		{"docs/build.md", 2000, true},
		{".ledger/now.md", 40, true},
		{".ledger/roadmap.md", 300, true},
		{".ledger/plan.md", 300, true},
		{".ledger/specs/pages-and-specs.md", 0, false},
		{".ledger/glossary.md", 120, true},
		{"./.ledger/glossary.md", 120, true},
		{".ledger/specs/billing.md", 900, true},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			lines, limited := s.PageLimit(tt.page)

			if lines != tt.wantLines || limited != tt.wantLimited {
				t.Errorf("PageLimit(%q) = %d, %t; want %d, %t", tt.page, lines, limited, tt.wantLines, tt.wantLimited)
			}
		})
	}
}

func TestPageLimitOfTheGlossaryWithNoLimitSetIsTheDefault(t *testing.T) {
	if lines, limited := (Settings{}).PageLimit(".ledger/glossary.md"); lines != 300 || !limited {
		t.Errorf("PageLimit(.ledger/glossary.md) with no page_limits = %d, %t; want 300, true", lines, limited)
	}
}

func TestMovePageLimitMovesItIntoPageLimitsKeepingEveryOtherByte(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "the spec's example, comments and all",
			text: specExample,
			want: strings.Replace(specExample, "page_limit = 800", `page_limits = { ".ledger/product.md" = 800 }`, 1),
		},
		{
			name: "an indented line ending in CRLF",
			text: "format = 1\r\nowner = \"Lee\"\r\n  page_limit=3000\r\n",
			want: "format = 1\r\nowner = \"Lee\"\r\n  page_limits = { \".ledger/product.md\" = 3000 }\r\n",
		},
		{
			name: "settings with no page_limit",
			text: "format = 1\nowner = \"Lee\"\n",
			want: "format = 1\nowner = \"Lee\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MovePageLimit([]byte(tt.text), ".ledger/product.md")

			if err != nil || string(got) != tt.want {
				t.Errorf("MovePageLimit(%q) = %q, %v; want %q", tt.text, got, err, tt.want)
			}
		})
	}
}

func TestMovePageLimitRefuses(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "settings setting page_limits too",
			text: "format = 1\nowner = \"Lee\"\npage_limit = 800\npage_limits = { \"CLAUDE.md\" = 80 }\n",
			want: ".ledger.toml sets both page_limit and page_limits, so page_limit can't be moved: move its limit into page_limits by hand",
		},
		{
			name: "a page_limit not on a line of its own",
			text: "format = 1\nowner = \"Lee\"\n\"page_limit\" = 800\n",
			want: ".ledger.toml: there's no one line that sets page_limit alone, as page_limit = 800, to move into page_limits",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := MovePageLimit([]byte(tt.text), ".ledger/product.md")

			if err == nil || err.Error() != tt.want {
				t.Errorf("MovePageLimit(%q) = %q, %v; want refused, %q", tt.text, got, err, tt.want)
			}
		})
	}
}

func TestMovePageLimitLeavesSettingsThatFormat2Reads(t *testing.T) {
	moved, err := MovePageLimit([]byte(specExample), ".ledger/product.md")
	if err != nil {
		t.Fatal(err)
	}
	text, err := SetFormat(moved, 2)
	if err != nil {
		t.Fatal(err)
	}

	got, err := Parse(text)

	if lines, limited := got.PageLimit(".ledger/product.md"); err != nil || lines != 800 || !limited {
		t.Errorf("Parse(the spec's example moved on to format 2) gives product.md a limit of %d, %t, %v; want 800", lines, limited, err)
	}
}

package settings

import (
	"testing"
)

// specExample is .ledger.toml as the spec shows it, comments and all.
const specExample = `format = 1                       # the record's format; migrate moves it on
owner  = "Lee"                   # whose agreement Claude's calls wait on
people = ["Dalia"]               # others who decide or answer; Claude is always one
pages  = ["CLAUDE.md"]           # checked beyond .ledger/product.md, plan.md, glossary.md
frozen = [".ledger/history/"]    # files that never change once committed
page_limit = 800                 # lines; a page past it is reported, never refused
`

func TestSetFormatChangesTheFormatAloneKeepingEveryOtherByte(t *testing.T) {
	got, err := SetFormat([]byte(specExample), 12)

	want := "format = 12                       # the record's format; migrate moves it on\n" + specExample[len("format = 1                       # the record's format; migrate moves it on\n"):]
	if err != nil || string(got) != want {
		t.Errorf("SetFormat(the spec's example, 12) = %q, %v; want\n%q", got, err, want)
	}
}

func TestSetFormatKeepsALineEndingInCRLF(t *testing.T) {
	got, err := SetFormat([]byte("owner = \"Lee\"\r\nformat=1\r\n"), 2)

	if want := "owner = \"Lee\"\r\nformat=2\r\n"; err != nil || string(got) != want {
		t.Errorf("SetFormat() = %q, %v; want %q", got, err, want)
	}
}

func TestSetFormatRefusesTextWithNoOneFormatLine(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"no format", "owner = \"Lee\"\n"},
		{"format given twice", "format = 1\nformat = 1\n"},
		{"format in a form the line doesn't match", "\"format\" = 1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := SetFormat([]byte(tt.text), 2); err == nil {
				t.Errorf("SetFormat(%q, 2) = %q, want refused", tt.text, got)
			}
		})
	}
}

func TestOwnerOfReadsTheOwnerAlonePastASettingItDoesNotKnow(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"beside a setting this Ledger doesn't know", "format = 3\nowner = \"Sam\"\nlenses = [\"x\"]\n", "Sam"},
		{"with none named", "format = 3\n", ""},
		{"with spaces around it", "format = 3\nowner = \" Sam \"\n", "Sam"},
		{"as spaces alone", "format = 3\nowner = \"  \"\n", ""},
		{"in text that isn't TOML", "format = 3\nowner = \"Sam\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OwnerOf([]byte(tt.text)); got != tt.want {
				t.Errorf("OwnerOf(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestFormatOfReadsTheFormatAlonePastASettingItDoesNotKnow(t *testing.T) {
	text := []byte("format = 3\nowner = \"Lee\"\nlenses = [\"x\"]\n")

	if got, ok := FormatOf(text); !ok || got != 3 {
		t.Errorf("FormatOf(%q) = %d, %t; want 3, true", text, got, ok)
	}
	if _, ok := FormatOf([]byte("owner = \"Lee\"\n")); ok {
		t.Error("FormatOf() of settings with no format = true, want false")
	}
}

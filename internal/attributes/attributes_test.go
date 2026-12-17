package attributes_test

import (
	"testing"

	"github.com/leeovery/ledger/internal/attributes"
)

func TestUnionMergesTheLogTheSessionFilesAndThePeopleFile(t *testing.T) {
	want := "record.jsonl merge=union\nsessions/** merge=union\npeople.toml merge=union\n"

	if got := string(attributes.Union()); got != want {
		t.Errorf("Union() = %q, want %q", got, want)
	}
}

func TestWithAddsEachLineTheTextLacksAtItsEnd(t *testing.T) {
	const filter = "* filter=ledger\naccess/** -filter\n"
	tests := []struct {
		name, text, want string
	}{
		{"nothing there", "", filter},
		{"the union lines", "record.jsonl merge=union\n", "record.jsonl merge=union\n" + filter},
		{"a last line with no line break", "record.jsonl merge=union", "record.jsonl merge=union\n" + filter},
		{"one of the lines there already", "access/** -filter\n", "access/** -filter\n* filter=ledger\n"},
		{"each there already", filter, filter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(attributes.With([]byte(tt.text), []byte(filter))); got != tt.want {
				t.Errorf("With(%q, %q) = %q, want %q", tt.text, filter, got, tt.want)
			}
		})
	}
}

func TestWithoutTakesOutTheLinesAloneLeavingEveryOther(t *testing.T) {
	const filter = "* filter=ledger\naccess/** -filter\n"
	tests := []struct {
		name, text, want string
	}{
		{"the union lines beside them", "record.jsonl merge=union\n* filter=ledger\naccess/** -filter\n", "record.jsonl merge=union\n"},
		{"lines of someone's own among them", "* filter=ledger\n*.md diff=markdown\r\naccess/** -filter", "*.md diff=markdown\r\n"},
		{"none of them there", "record.jsonl merge=union\n", "record.jsonl merge=union\n"},
		{"nothing there", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(attributes.Without([]byte(tt.text), []byte(filter))); got != tt.want {
				t.Errorf("Without(%q, %q) = %q, want %q", tt.text, filter, got, tt.want)
			}
		})
	}
}

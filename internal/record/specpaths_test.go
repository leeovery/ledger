package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestBuiltSpecIsWhereALiveSpecsPathLiesOnceBuilt(t *testing.T) {
	tests := []struct {
		path   string
		want   string
		wantOK bool
	}{
		{"specs/keys.md", "specs/built/keys.md", true},
		{"./specs/keys.md", "specs/built/keys.md", true},
		{"specs/built/keys.md", "", false},
		{"specs/keys.txt", "", false},
		{"product/keys.md", "", false},
		{"specs/drafts/keys.md", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, ok := BuiltSpec(tt.path)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("BuiltSpec(%q) = %q, %v, want %q, %v", tt.path, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestIsLiveSpec(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/specs/keys.md", true},
		{"./.ledger/specs/keys.md", true},
		{".ledger/specs/built/keys.md", false},
		{".ledger/specs/drafts/keys.md", false},
		{".ledger/specs/keys.txt", false},
		{"specs/keys.md", false},
		{".ledger/product/keys.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsLiveSpec(tt.path); got != tt.want {
				t.Errorf("IsLiveSpec(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// builtWorld is a record's files holding one built spec, specs/built/keys.md,
// with the built specs frozen, as every project freezes them.
func builtWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.files.text["specs/built/keys.md"] = "# Keys\n\n## Order\n"
	w.files.frozen = []string{"specs/built/"}
	return w
}

func TestAPathNamingASpecFollowsItIntoTheBuiltSpecs(t *testing.T) {
	w := builtWorld(t)
	l := Line{Num: 2, Entry: Entry{Said: said, Evidence: []string{"specs/keys.md"}, Cites: []string{"specs/keys.md#order"}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)...))

	if len(got) != 0 {
		t.Errorf("Places and Missing() naming a spec since built = %q, want none", got)
	}
}

func TestAPathNamingASpecInNeitherPlaceIsStillReported(t *testing.T) {
	w := builtWorld(t)
	l := Line{Num: 2, Entry: Entry{Said: said, Evidence: []string{"specs/billing.md"}, Cites: []string{"specs/billing.md#order"}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)...))

	want := []string{
		".ledger/record.jsonl:2: cites specs/billing.md#order, but specs/billing.md does not exist",
		".ledger/record.jsonl:2: evidence specs/billing.md is not in the working tree",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Places and Missing() naming a spec that is nowhere = %q,\nwant %q", got, want)
	}
}

func TestASaidNamingASpecsHeadingIsRefusedLiveOrBuilt(t *testing.T) {
	tests := []string{"specs/keys.md#order", "specs/billing.md#order"}
	w := builtWorld(t)
	w.files.text["specs/billing.md"] = "# Billing\n\n## Order\n"
	for _, said := range tests {
		t.Run(said, func(t *testing.T) {
			l := Line{Num: 2, Entry: Entry{Said: said}}

			got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)...))

			file := strings.TrimSuffix(said, "#order")
			want := []string{fmt.Sprintf(".ledger/record.jsonl:2: said %s, but %s is not a session file, nor frozen in .ledger.toml", said, file)}
			if !slices.Equal(got, want) {
				t.Errorf("Places and Missing(said %s) = %q,\nwant %q", said, got, want)
			}
		})
	}
}

func TestSignedOffFindsABuiltSpecByItsLivePathAlone(t *testing.T) {
	tests := []struct {
		file   string
		want   ID
		wantOK bool
	}{
		{"specs/built/keys.md", "D1", true},
		{"specs/built/other.md", "", false},
		{"specs/built/2026/keys.md", "", false},
	}
	w := builtWorld(t)
	w.must(dec("title", "Keys signed off", "evidence", ids("specs/keys.md")))
	s := w.state()
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, ok := s.SignedOff(tt.file)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("SignedOff(%q) with evidence specs/keys.md = %q, %v, want %q, %v", tt.file, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

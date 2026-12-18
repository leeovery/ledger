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

func TestSpecNameOfIsTheNameOfASpecsPathLiveOrBuilt(t *testing.T) {
	tests := []struct {
		path   string
		want   SpecName
		wantOK bool
	}{
		{"specs/keys.md", "keys", true},
		{"./specs/keys.md", "keys", true},
		{"../.ledger/specs/keys.md", "keys", true},
		{"specs/../specs/built/keys.md", "keys", true},
		{"specs/built/keys.md", "keys", true},
		{"../specs/keys.md", "", false},
		{"https://example.com/specs/keys.md", "", false},
		{"specs/built/2026/keys.md", "", false},
		{"specs/drafts/keys.md", "", false},
		{"specs/keys.txt", "", false},
		{"product/keys.md", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, ok := SpecNameOf(tt.path)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("SpecNameOf(%q) = %q, %v, want %q, %v", tt.path, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestSpecsNamesASpecLiveOrBuilt(t *testing.T) {
	w := builtWorld(t)
	w.files.text["specs/billing.md"] = "# Billing\n"
	l := Line{Num: 2, Entry: Entry{Said: said, Specs: []SpecName{"keys", "billing"}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

	if len(got) != 0 {
		t.Errorf("Places and Missing() naming a built spec and a live one = %q, want none", got)
	}
}

func TestSpecsNamingNoSpecIsReported(t *testing.T) {
	tests := []struct {
		name    string
		ignored string
		want    string
	}{
		{"neither live nor built", "", "specs billing, but no spec has that name: neither specs/billing.md nor specs/built/billing.md is there"},
		{"one git ignores", ".ledger/specs/billing.md", "specs billing, but specs/billing.md is ignored by git, so no commit holds it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := builtWorld(t)
			if tt.ignored != "" {
				w.files.ignored = []string{tt.ignored}
			}
			l := Line{Num: 2, Entry: Entry{Said: said, Specs: []SpecName{"billing"}}}

			got := errorTexts(Missing(t.Context(), l, w.files, w.files.reports, Moves{}))

			if want := []string{".ledger/record.jsonl:2: " + tt.want}; !slices.Equal(got, want) {
				t.Errorf("Missing(specs billing) = %q,\nwant %q", got, want)
			}
		})
	}
}

// A name holding a control character, as a newline a hand edit leaves, is
// no file's name, and would split a line git is asked of the specs.
func TestSpecsGivenAPathOrAControlCharacterIsRefused(t *testing.T) {
	tests := []SpecName{"specs/keys.md", "keys.md", "built/keys", "", "keys\nmore", "keys\x00", "ke\tys"}
	for _, n := range tests {
		t.Run(string(n), func(t *testing.T) {
			w := builtWorld(t)
			l := Line{Num: 2, Entry: Entry{Said: said, Specs: []SpecName{n}}}

			got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

			want := []string{fmt.Sprintf(".ledger/record.jsonl:2: specs names a spec by its name, as people for specs/people.md, not %q", n)}
			if !slices.Equal(got, want) {
				t.Errorf("Places and Missing(specs %q) = %q,\nwant %q", n, got, want)
			}
		})
	}
}

func TestEvidenceNamingASpecIsRefused(t *testing.T) {
	tests := []struct {
		evidence string
		name     SpecName
	}{
		{"specs/keys.md", "keys"},
		{"./specs/keys.md", "keys"},
		{"../.ledger/specs/keys.md", "keys"},
		{"specs/built/keys.md", "keys"},
	}
	for _, tt := range tests {
		t.Run(tt.evidence, func(t *testing.T) {
			w := builtWorld(t)
			l := Line{Num: 2, Entry: Entry{Said: said, Evidence: []string{tt.evidence}}}

			got := errorTexts(Places(l, w.files.Frozen))

			want := []string{fmt.Sprintf(".ledger/record.jsonl:2: evidence %s names a spec, which Ledger places: name it in specs, as %s", tt.evidence, tt.name)}
			if !slices.Equal(got, want) {
				t.Errorf("Places(evidence %s) = %q,\nwant %q", tt.evidence, got, want)
			}
		})
	}
}

func TestEvidenceInTheSpecsFolderThatIsNoSpecKeepsItsPath(t *testing.T) {
	w := builtWorld(t)
	w.files.text["specs/drafts/keys.md"] = "# Keys\n"
	l := Line{Num: 2, Entry: Entry{Said: said, Evidence: []string{"specs/drafts/keys.md"}}}

	if got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...)); len(got) != 0 {
		t.Errorf("Places and Missing(evidence specs/drafts/keys.md) = %q, want none", got)
	}
}

func TestACitesNamingASpecsHeadingFollowsItIntoTheBuiltSpecs(t *testing.T) {
	w := builtWorld(t)
	l := Line{Num: 2, Entry: Entry{Said: said, Cites: []Place{frozen("specs/keys.md#order")}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

	if len(got) != 0 {
		t.Errorf("Places and Missing() citing a spec since built = %q, want none", got)
	}
}

func TestACitesNamingASpecInNeitherPlaceIsStillReported(t *testing.T) {
	w := builtWorld(t)
	l := Line{Num: 2, Entry: Entry{Said: said, Cites: []Place{frozen("specs/billing.md#order")}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

	want := []string{".ledger/record.jsonl:2: cites specs/billing.md#order, but specs/billing.md does not exist"}
	if !slices.Equal(got, want) {
		t.Errorf("Places and Missing() citing a spec that is nowhere = %q,\nwant %q", got, want)
	}
}

func TestASaidNamingASpecsHeadingIsRefusedLiveOrBuilt(t *testing.T) {
	tests := []string{"specs/keys.md#order", "specs/billing.md#order"}
	w := builtWorld(t)
	w.files.text["specs/billing.md"] = "# Billing\n\n## Order\n"
	for _, at := range tests {
		t.Run(at, func(t *testing.T) {
			l := Line{Num: 2, Entry: Entry{Said: frozen(at)}}

			got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

			file := strings.TrimSuffix(at, "#order")
			want := []string{fmt.Sprintf(".ledger/record.jsonl:2: said %s, but %s is not frozen in .ledger.toml", at, file)}
			if !slices.Equal(got, want) {
				t.Errorf("Places and Missing(said %s) = %q,\nwant %q", at, got, want)
			}
		})
	}
}

func TestSignedOffFindsABuiltSpecByItsName(t *testing.T) {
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
	w.must(dec("title", "Keys signed off", "specs", ids("keys")))
	s := w.state()
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, ok := s.SignedOff(tt.file)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("SignedOff(%q) with specs keys = %q, %v, want %q, %v", tt.file, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestWhereASpecOrAPlaceLiesNowFollowsASpecIntoTheBuiltSpecs(t *testing.T) {
	there := func(files ...string) func(string) bool {
		return func(f string) bool { return slices.Contains(files, f) }
	}
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"a spec while live", SpecName("keys").PathNow(there("specs/keys.md")), "specs/keys.md"},
		{"a spec once built", SpecName("keys").PathNow(there("specs/built/keys.md")), "specs/built/keys.md"},
		{"a spec nowhere", SpecName("keys").PathNow(there()), "specs/keys.md"},
		{"a section", said.PathNow("said", there()), "sessions/2026/12/01-p4tq8n.md#the-ipad-key"},
		{"a cites into a live spec", Place{Frozen: "specs/keys.md#why"}.PathNow("cites", there("specs/keys.md")), "specs/keys.md#why"},
		{"a cites into a spec since built", Place{Frozen: "specs/keys.md#why"}.PathNow("cites", there("specs/built/keys.md")), "specs/built/keys.md#why"},
		{"a said into a spec since built, which never follows it", Place{Frozen: "specs/keys.md#why"}.PathNow("said", there("specs/built/keys.md")), "specs/keys.md#why"},
		{"a frozen file's heading", Place{Frozen: "history/a.md#b/c~2"}.PathNow("cites", there()), "history/a.md#b/c~2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("PathNow() = %q, want %q", tt.got, tt.want)
			}
		})
	}
}

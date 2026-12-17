package project

import (
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// specsFS is a repository holding two live specs, and two built, one in a
// folder of its own, beside files in their folders that are no spec.
func specsFS() fstest.MapFS {
	return fstest.MapFS{
		".ledger/specs/keys.md":              {Data: []byte("# Keys\n\nBuilds D2 and D1, then D2 again.\n\n```\nD9 in fenced code\n```\n\nNot `D8 in a span`, but `Q3` alone.\n")},
		".ledger/specs/billing.md":           {Data: []byte("# Billing\n\nNothing cited.\n")},
		".ledger/specs/notes.txt":            {Data: []byte("D7\n")},
		".ledger/specs/drafts/next.md":       {Data: []byte("D6\n")},
		".ledger/specs/built/first.md":       {Data: []byte("# First\n\nBuilt D1.\n")},
		".ledger/specs/built/2026/second.md": {Data: []byte("# Second\n\nBuilt D2.\n")},
		".ledger/specs/built/2026/notes.txt": {Data: []byte("D3\n")},
	}
}

// asOnDisk reads each spec as it is.
func asOnDisk(_ string, text []byte) ([]byte, error) { return text, nil }

func readSpecs(t *testing.T) Specs {
	t.Helper()
	specs, err := ReadSpecs(specsFS(), record.DefaultKinds().Scanner(), asOnDisk)
	if err != nil {
		t.Fatalf("ReadSpecs() error = %v", err)
	}
	return specs
}

func TestReadSpecsReadsWhatEachCitesAsAPageDoes(t *testing.T) {
	got := readSpecs(t)

	want := Specs{
		{Path: "specs/billing.md"},
		{Path: "specs/keys.md", Cites: []record.ID{"D2", "D1", "Q3"}},
		{Path: "specs/built/2026/second.md", Built: true, Cites: []record.ID{"D2"}},
		{Path: "specs/built/first.md", Built: true, Cites: []record.ID{"D1"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadSpecs() = %+v, want %+v", got, want)
	}
}

func TestReadSpecsOfARepositoryWithNoSpecsIsNone(t *testing.T) {
	got, err := ReadSpecs(fstest.MapFS{".ledger/product.md": {Data: []byte("# Product\n")}}, record.DefaultKinds().Scanner(), asOnDisk)

	if err != nil || len(got) != 0 {
		t.Errorf("ReadSpecs() with no specs folder = %+v, %v, want none", got, err)
	}
}

func TestSpecsLiveLeaveOutTheBuilt(t *testing.T) {
	got := readSpecs(t).Live()

	want := Specs{{Path: "specs/billing.md"}, {Path: "specs/keys.md", Cites: []record.ID{"D2", "D1", "Q3"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Live() = %+v, want %+v", got, want)
	}
}

func TestSpecsCitingAreEverySpecLiveOrBuiltCitingTheID(t *testing.T) {
	tests := []struct {
		id   record.ID
		want []string
	}{
		{"D1", []string{".ledger/specs/keys.md", ".ledger/specs/built/first.md"}},
		{"Q3", []string{".ledger/specs/keys.md"}},
		{"D2", []string{".ledger/specs/keys.md", ".ledger/specs/built/2026/second.md"}},
		{"D9", []string{}},
	}
	specs := readSpecs(t)
	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			got := specs.Citing(tt.id)

			if got == nil || !slices.Equal(got, tt.want) {
				t.Errorf("Citing(%s) = %#v, want %#v", tt.id, got, tt.want)
			}
		})
	}
}

func TestFreezesTheBuiltSpecsBesideTheSettings(t *testing.T) {
	s := settings.Settings{Frozen: []string{"docs/"}}
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/specs/built/first.md", true},
		{".ledger/specs/built/old/first.md", true},
		{"docs/flow.md", true},
		{".ledger/specs/keys.md", false},
		{".ledger/specs/built", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := Freezes(s, tt.path); got != tt.want {
				t.Errorf("Freezes(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestASpecLineStillInStoredFormCitesNothing(t *testing.T) {
	p := encryptedProject(t, map[string]string{
		".ledger/specs/keys.md": "# Keys\n\nL1:0badc0de:AAAA-Q4-AAAAAAAAAAAAAAAAAA\nBuilds D1.\n",
	})

	specs, err := p.WithKeys(&fakeOpener{}).Specs(t.Context())

	if err != nil || len(specs) != 1 || !slices.Equal(specs[0].Cites, []record.ID{"D1"}) {
		t.Errorf("Specs() of a spec holding a line no key opens = %+v, %v; want it citing D1 alone", specs, err)
	}
}

func TestASpecIsReadForCitationsAsTheKeysOpenIt(t *testing.T) {
	ours := ringOf(t)
	p := encryptedProject(t, map[string]string{
		".ledger/specs/keys.md": sealedBy(t, ours, "# Keys\n\nBuilds D1 and Q2.\n"),
	})

	specs, err := p.WithKeys(&fakeOpener{ring: ours}).Specs(t.Context())

	if err != nil || len(specs) != 1 || !slices.Equal(specs[0].Cites, []record.ID{"D1", "Q2"}) {
		t.Errorf("Specs() of a spec left sealed under a key the machine holds = %+v, %v; want it citing D1 and Q2", specs, err)
	}
}

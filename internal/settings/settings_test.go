package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Settings
	}{
		{
			name: "reads the two required settings, defaulting the page limit",
			text: "format = 1\nowner = \"Lee\"\n",
			want: Settings{Format: 1, Owner: "Lee", PageLimit: DefaultPageLimit},
		},
		{
			name: "reads every setting",
			text: `format = 1
owner  = "Lee"
people = ["Dalia"]
pages  = ["CLAUDE.md"]
frozen = [".ledger/history/"]
page_limit = 500
`,
			want: Settings{
				Format:    1,
				Owner:     "Lee",
				People:    []string{"Dalia"},
				Pages:     []string{"CLAUDE.md"},
				Frozen:    []string{".ledger/history/"},
				PageLimit: 500,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.text))
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tt.text, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.text, got, tt.want)
			}
		})
	}
}

func TestParseRefuses(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "a file with neither required setting",
			text: "",
			want: ".ledger.toml: format is missing: the record's format, 1 for now\n" +
				".ledger.toml: owner is missing: whose agreement Claude's calls wait on",
		},
		{
			name: "a setting it doesn't know",
			text: "format = 1\nowner = \"Lee\"\npeoples = [\"Dalia\"]\n",
			want: `.ledger.toml: unknown setting "peoples"`,
		},
		{
			name: "a format below 1",
			text: "format = 0\nowner = \"Lee\"\n",
			want: ".ledger.toml: format must be 1 or more, not 0",
		},
		{
			name: "an empty owner",
			text: "format = 1\nowner = \" \"\n",
			want: ".ledger.toml: owner is missing: whose agreement Claude's calls wait on",
		},
		{
			name: "an empty name among the people",
			text: "format = 1\nowner = \"Lee\"\npeople = [\"\"]\n",
			want: ".ledger.toml: people holds an empty name",
		},
		{
			name: "a frozen path outside the repository",
			text: "format = 1\nowner = \"Lee\"\nfrozen = [\"../elsewhere/\", \"/abs\"]\n",
			want: `.ledger.toml: frozen path "../elsewhere/" must be inside the repository, from its root` + "\n" +
				`.ledger.toml: frozen path "/abs" must be inside the repository, from its root`,
		},
		{
			name: "an empty page path",
			text: "format = 1\nowner = \"Lee\"\npages = [\"\"]\n",
			want: `.ledger.toml: pages path "" must be inside the repository, from its root`,
		},
		{
			name: "a page limit below 1",
			text: "format = 1\nowner = \"Lee\"\npage_limit = 0\n",
			want: ".ledger.toml: page_limit must be 1 or more, not 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.text))
			if err == nil || err.Error() != tt.want {
				t.Errorf("Parse(%q) error = %v, want %q", tt.text, err, tt.want)
			}
		})
	}
}

func TestParseRefusesTextThatIsNotTOML(t *testing.T) {
	_, err := Parse([]byte("format = = 1\n"))

	if _, ok := errors.AsType[toml.ParseError](err); !ok {
		t.Errorf("Parse(not TOML) error = %v, want a toml.ParseError", err)
	}
}

func TestLoadReadsTheFileAtTheRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, File), []byte("format = 1\nowner = \"Lee\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load(root)

	if err != nil || got.Owner != "Lee" {
		t.Errorf("Load(%s) = %+v, %v; want owner Lee", root, got, err)
	}
}

func TestLoadSaysWhenThereIsNoFile(t *testing.T) {
	_, err := Load(t.TempDir())

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(empty dir) error = %v, want fs.ErrNotExist", err)
	}
}

func TestFreezes(t *testing.T) {
	s := Settings{Frozen: []string{".ledger/history/", ".ledger/old.md", "docs"}}
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/history/a/log.md", true},
		{".ledger/old.md", true},
		{"docs/notes.md", true},
		{".ledger/history.md", false},
		{".ledger/older.md", false},
		{"docsx/notes.md", false},
		{".ledger/sessions/2026-12-01.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := s.Freezes(tt.path); got != tt.want {
				t.Errorf("Freezes(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestEncodeWritesTheRequiredSettingsAlone(t *testing.T) {
	got, err := Encode(Settings{Format: 1, Owner: "Lee", PageLimit: DefaultPageLimit})

	if want := "format = 1\nowner = \"Lee\"\n"; err != nil || string(got) != want {
		t.Errorf("Encode(format 1, owner Lee) = %q, %v; want %q", got, err, want)
	}
}

func TestEncodeIsReadBackAsWhatItEncoded(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
	}{
		{"the required settings", Settings{Format: 1, Owner: `Lee "the owner"`, PageLimit: DefaultPageLimit}},
		{"every setting", Settings{
			Format:    2,
			Owner:     "Lee",
			People:    []string{"Dalia", "Sam"},
			Pages:     []string{"CLAUDE.md"},
			Frozen:    []string{".ledger/history/"},
			PageLimit: 500,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, err := Encode(tt.s)
			if err != nil {
				t.Fatalf("Encode(%+v) error = %v", tt.s, err)
			}

			got, err := Parse(text)

			if err != nil || !reflect.DeepEqual(got, tt.s) {
				t.Errorf("Parse(Encode(%+v)) = %+v, %v; want it back\n%s", tt.s, got, err, text)
			}
		})
	}
}

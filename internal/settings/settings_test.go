package settings

import (
	"errors"
	"reflect"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Settings
	}{
		{
			name: "reads the two required settings",
			text: "format = 2\nowner = \"Lee\"\n",
			want: Settings{Format: 2, Former: Former{Owner: "Lee"}},
		},
		{
			name: "reads every setting",
			text: `format = 2
owner  = "Lee"
people = ["Dalia"]
pages  = ["CLAUDE.md"]
frozen = [".ledger/history/"]
page_limits = { ".ledger/product.md" = 500, "CLAUDE.md" = 80 }
`,
			want: Settings{
				Format:     2,
				Pages:      []string{"CLAUDE.md"},
				Frozen:     []string{".ledger/history/"},
				PageLimits: map[string]int{".ledger/product.md": 500, "CLAUDE.md": 80},
				Former:     Former{Owner: "Lee", People: []string{"Dalia"}},
			},
		},
		{
			name: "reads the people and the contacts from format 7",
			text: `format = 7

[[people]]
id = "p4tq8n"
name = "Lee"

[[people]]
id = "p7dxw2"
name = "Dalia"

[[contacts]]
id = "c7hw2d"
name = "counsel"
`,
			want: Settings{
				Format:   7,
				People:   []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p7dxw2", Name: "Dalia"}},
				Contacts: []record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
			},
		},
		{
			name: "reads format 7 with no one listed",
			text: "format = 7\n",
			want: Settings{Format: 7},
		},
		{
			name: "reads encrypt",
			text: "format = 4\nowner = \"Lee\"\nencrypt = true\n",
			want: Settings{Format: 4, Encrypt: true, Former: Former{Owner: "Lee"}},
		},
		{
			name: "reads page_limits as a table of its own",
			text: "format = 2\nowner = \"Lee\"\n\n[page_limits]\n\".ledger/now.md\" = 60\n",
			want: Settings{Format: 2, PageLimits: map[string]int{".ledger/now.md": 60}, Former: Former{Owner: "Lee"}},
		},
		{
			name: "reads each page's path cleaned",
			text: "format = 2\nowner = \"Lee\"\npage_limits = { \"./.ledger//product.md\" = 500 }\n",
			want: Settings{Format: 2, PageLimits: map[string]int{".ledger/product.md": 500}, Former: Former{Owner: "Lee"}},
		},
		{
			name: "reads format 1's page_limit for migrate to move, giving no page a limit by it",
			text: "format = 1\nowner = \"Lee\"\npage_limit = 500\n",
			want: Settings{Format: 1, Former: Former{Owner: "Lee"}},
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
			want: ".ledger.toml: format is missing: the format the record is in, a whole number from 1, which ledger migrate moves on\n" +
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
			name: "format 1's page limit below 1",
			text: "format = 1\nowner = \"Lee\"\npage_limit = 0\n",
			want: ".ledger.toml: page_limit must be 1 or more, not 0",
		},
		{
			name: "a page's limit below 1",
			text: "format = 2\nowner = \"Lee\"\npage_limits = { \".ledger/now.md\" = 0 }\n",
			want: `.ledger.toml: page_limits: the limit of ".ledger/now.md" must be 1 or more, not 0`,
		},
		{
			name: "a page_limits path outside the repository",
			text: "format = 2\nowner = \"Lee\"\npage_limits = { \"../x.md\" = 5, \"/abs.md\" = 5 }\n",
			want: `.ledger.toml: page_limits path "../x.md" must be inside the repository, from its root` + "\n" +
				`.ledger.toml: page_limits path "/abs.md" must be inside the repository, from its root`,
		},
		{
			name: "an owner from format 7",
			text: "format = 7\nowner = \"Lee\"\n",
			want: ".ledger.toml: owner is a setting before format 7, and the record is format 7, which names no owner: list each person under [[people]]",
		},
		{
			name: "people by name from format 7",
			text: "format = 7\npeople = [\"Dalia\"]\n",
			want: ".ledger.toml: people lists names, as before format 7, and the record is format 7: list each person under [[people]], with an id and a name",
		},
		{
			name: "people with ids before format 7",
			text: "format = 6\nowner = \"Lee\"\n[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n",
			want: ".ledger.toml: people and contacts with ids are settings from format 7, and the record is format 6: ledger migrate moves it on",
		},
		{
			name: "a person's id not of a person's shape",
			text: "format = 7\n[[people]]\nid = \"c7hw2d\"\nname = \"Lee\"\n",
			want: `.ledger.toml: people: "c7hw2d" is not an id of the shape Ledger gives for a person, such as p4tq8n`,
		},
		{
			name: "a contact with no name",
			text: "format = 7\n[[contacts]]\nid = \"c7hw2d\"\nname = \" \"\n",
			want: ".ledger.toml: contacts: c7hw2d has no name",
		},
		{
			name: "a person named Claude",
			text: "format = 7\n[[people]]\nid = \"p4tq8n\"\nname = \"claude\"\n",
			want: ".ledger.toml: people: p4tq8n is named Claude, the name Claude goes by",
		},
		{
			name: "a person without an id",
			text: "format = 7\n[[people]]\nname = \"Lee\"\n",
			want: ".ledger.toml: people holds a table without an id and a name, as strings: map[name:Lee]\n" +
				`.ledger.toml: people: "" is not an id of the shape Ledger gives for a person, such as p4tq8n`,
		},
		{
			name: "a person with a setting it doesn't know",
			text: "format = 7\n[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\nemail = \"x\"\n",
			want: `.ledger.toml: people holds a table with the setting "email", which it doesn't know`,
		},
		{
			name: "an id listed twice",
			text: "format = 7\n[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n[[people]]\nid = \"p4tq8n\"\nname = \"Sam\"\n",
			want: ".ledger.toml: the id p4tq8n is listed twice",
		},
		{
			name: "a page given two limits",
			text: "format = 2\nowner = \"Lee\"\npage_limits = { \".ledger/now.md\" = 50, \"./.ledger/now.md\" = 60 }\n",
			want: ".ledger.toml: page_limits names .ledger/now.md twice",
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

func TestParseRefusesFormat1sPageLimitFromFormat2(t *testing.T) {
	text := "format = 2\nowner = \"Lee\"\npage_limit = 800\n"

	_, err := Parse([]byte(text))

	const (
		want    = ".ledger.toml: page_limit is a setting of format 1, and the record is format 2, where each page has its own limit, in page_limits"
		wantFix = `give each page that needs one its own limit in page_limits, as page_limits = { ".ledger/product.md" = 800 }`
	)
	gone, ok := errors.AsType[*pageLimitError](err)
	if !ok || err.Error() != want || gone.Fix() != wantFix {
		t.Fatalf("Parse(%q) error = %v; want %q, fix %q", text, err, want, wantFix)
	}
}

func TestEncodeWritesTheRequiredSettingsAlone(t *testing.T) {
	got, err := Encode(Settings{Format: 7})

	if want := "format = 7\n"; err != nil || string(got) != want {
		t.Errorf("Encode(format 7) = %q, %v; want %q", got, err, want)
	}
}

func TestEncodeWritesThePeopleAndTheContactsLast(t *testing.T) {
	s := Settings{
		Format:     7,
		People:     []record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}},
		Contacts:   []record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
		Frozen:     []string{".ledger/history/"},
		PageLimits: map[string]int{".ledger/product.md": 500, "CLAUDE.md": 80},
	}

	got, err := Encode(s)

	want := "format = 7\nfrozen = [\".ledger/history/\"]\npage_limits = { \".ledger/product.md\" = 500, \"CLAUDE.md\" = 80 }\n\n" +
		"[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n\n[[contacts]]\nid = \"c7hw2d\"\nname = \"counsel\"\n"
	if err != nil || string(got) != want {
		t.Errorf("Encode(%+v) = %q, %v; want %q", s, got, err, want)
	}
}

func TestEncodeWritesEncryptOnlyWhereItIsOn(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
		want string
	}{
		{"on", Settings{Format: 7, Encrypt: true}, "format = 7\nencrypt = true\n"},
		{"off", Settings{Format: 7}, "format = 7\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Encode(tt.s)

			if err != nil || string(got) != tt.want {
				t.Errorf("Encode(%+v) = %q, %v; want %q", tt.s, got, err, tt.want)
			}
		})
	}
}

func TestEncodeIsReadBackAsWhatItEncoded(t *testing.T) {
	tests := []struct {
		name string
		s    Settings
	}{
		{"the required settings", Settings{Format: 7}},
		{"every setting", Settings{
			Format:     7,
			People:     []record.Named[record.Person]{{ID: "p4tq8n", Name: `Lee "the first"`}, {ID: "p7dxw2", Name: "Dalia"}},
			Contacts:   []record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
			Pages:      []string{"CLAUDE.md"},
			Frozen:     []string{".ledger/history/"},
			PageLimits: map[string]int{".ledger/product.md": 500, "docs/a \"quoted\" page.md": 90},
			Encrypt:    true,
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

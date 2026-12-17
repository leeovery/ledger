package migrate_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// brings7 is what format 7 brings, as migrate says it.
const brings7 = "people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, " +
	"and each of Claude's calls waits on the person whose session made it; and contacts, outside Ledger, whom a question asks, or whose word an entry records"

// The ids the migration makes from the names of the format 6 record below:
// Lee, its owner, a person; Dalia and counsel, its people, and Sam, since
// taken out of them, contacts.
const (
	lee     = "p938es"
	dalia   = "c8a8e2"
	counsel = "c9zeuw"
	sam     = "c8nbdy"
)

// format6Log is a format 6 log naming its owner, the people beyond them,
// Claude, and Sam, since taken out of the people: its last line in an order
// of its own, which nothing rewrites.
var format6Log = strings.Join([]string{
	`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"s.md#a","area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D2","date":"2026-12-01","by":"Claude","said":"s.md#a","area":"ipad","title":"t","text":"x","agreed":["Lee"]}`,
	`{"type":"question","id":"Q1","date":"2026-12-01","by":"Claude","said":"s.md#a","area":"ipad","text":"q"}`,
	`{"type":"question","id":"Q2","date":"2026-12-01","by":"Lee","said":"s.md#a","area":"ipad","for":"counsel","text":"q"}`,
	`{"type":"decision","id":"D3","date":"2026-12-01","by":"Dalia","said":"s.md#a","area":"ipad","title":"t","text":"x","agreed":["Lee"]}`,
	`{"type":"decision","id":"D4","date":"2026-12-01","by":"Claude","said":"s.md#a","area":"ipad","title":"t","text":"x"}`,
	`{"type":"agree","date":"2026-12-02","by":"Lee","said":"s.md#a","ids":["D3"]}`,
	`{"type":"agree","date":"2026-12-02","by":"Lee","said":"s.md#a","ids":["D3","D4"]}`,
	`{"type":"note","id":"Q2","date":"2026-12-02","by":"counsel","said":"s.md#a","text":"n"}`,
	`{"type":"assign","date":"2026-12-02","by":"Lee","said":"s.md#a","ids":["Q1"],"for":"Dalia"}`,
	`{"type":"question","id":"Q3","date":"2026-12-02","by":"Dalia","said":"s.md#a","area":"ipad","for":"Claude","text":"q"}`,
	``,
	`{"by":"Sam","type":"finding","id":"F1","date":"2026-12-02","said":"s.md#a","area":"ipad","text":"f","known":"read"}`,
}, "\n") + "\n"

// format7Log is format6Log migrated.
var format7Log = strings.Join([]string{
	`{"type":"decision","id":"D1","date":"2026-12-01","by":"` + lee + `","said":"s.md#a","area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D2","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":"s.md#a","area":"ipad","title":"t","text":"x","agreed":["` + lee + `"]}`,
	`{"type":"question","id":"Q1","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":"s.md#a","area":"ipad","for":"` + lee + `","text":"q"}`,
	`{"type":"question","id":"Q2","date":"2026-12-01","by":"` + lee + `","said":"s.md#a","area":"ipad","for":"` + lee + `","ask":"` + counsel + `","text":"q"}`,
	`{"type":"decision","id":"D3","date":"2026-12-01","by":"` + lee + `","from":"` + dalia + `","said":"s.md#a","area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D4","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":"s.md#a","area":"ipad","title":"t","text":"x"}`,
	`{"type":"agree","date":"2026-12-02","by":"` + lee + `","said":"s.md#a","ids":["D4"]}`,
	`{"type":"note","id":"Q2","date":"2026-12-02","by":"` + lee + `","from":"` + counsel + `","said":"s.md#a","text":"n"}`,
	`{"type":"assign","date":"2026-12-02","by":"` + lee + `","said":"s.md#a","ids":["Q1"],"for":"` + lee + `","ask":"` + dalia + `"}`,
	`{"type":"question","id":"Q3","date":"2026-12-02","by":"` + lee + `","from":"` + dalia + `","said":"s.md#a","area":"ipad","for":"Claude","text":"q"}`,
	``,
	`{"type":"finding","id":"F1","date":"2026-12-02","by":"` + lee + `","from":"` + sam + `","said":"s.md#a","area":"ipad","text":"f","known":"read"}`,
}, "\n") + "\n"

const settings6 = "format = 6\nowner = \"Lee\"\npeople = [\"Dalia\", \"counsel\"]\n"

// settings7 are settings6 migrated, and people7 the people file it writes.
const (
	settings7 = "format = 7\n"
	people7   = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n]\n\n" +
		"contacts = [\n  { id = \"" + dalia + "\", name = \"Dalia\" },\n  { id = \"" + counsel + "\", name = \"counsel\" },\n" +
		"  { id = \"" + sam + "\", name = \"Sam\" },\n]\n"
)

// The record's attributes before the migration, a line of the project's own
// among them, and after it.
const (
	attributes6 = "record.jsonl merge=union\nsessions/** merge=union\n*.md diff=markdown\n"
	attributes7 = attributes6 + "people.toml merge=union\n"
)

// format6 is a format 6 project holding format6Log, for a Ledger that
// writes format 7.
func format6(t *testing.T) project.Project {
	t.Helper()
	p := newProject(t, 7)
	write(t, p.Root, settings.File, settings6)
	write(t, p.Root, logFile, format6Log)
	write(t, p.Root, attributesFile, attributes6)
	write(t, p.Root, ".ledger/access/LEE", "recipient: age1pq1x\n")
	return p
}

const attributesFile = ".ledger/.gitattributes"

func TestMigrationToFormat7NamesThePeopleByID(t *testing.T) {
	p := format6(t)

	r, err := migrate.Migrator{Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	did := "gave Lee the person's id " + lee + ", in .ledger/people.toml, and made each of the people beyond them, and each other name the log uses, a contact: Dalia " + dalia +
		", counsel " + counsel + " and Sam " + sam + "; renamed .ledger/access/LEE to .ledger/access/" + lee +
		"; rewrote 11 lines of the log to name them by id, and took out 1 line agreeing only decisions now their agreer's own; next, each person joins at their first session after this, as the summary says, as no machine knows its person yet"
	changed := []string{attributesFile, ".ledger/access/" + lee, settings.PeopleFile, logFile, ".ledger/access/LEE", settings.File}
	want := migrate.Report{From: 6, To: 7, Applied: []migrate.Applied{{To: 7, Did: did, Brings: brings7}}, Changed: changed}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v;\nwant %+v", r, err, want)
	}
	if got := read(t, p.Root, logFile); got != format7Log {
		t.Errorf("the log reads\n%s\nwant\n%s", got, format7Log)
	}
	for f, want := range map[string]string{settings.File: settings7, settings.PeopleFile: people7, attributesFile: attributes7, ".ledger/access/" + lee: "recipient: age1pq1x\n"} {
		if got := read(t, p.Root, f); got != want {
			t.Errorf("%s reads %q, want %q", f, got, want)
		}
	}
}

func TestMigrationToFormat7NamesEachAgreementOfAContactItDrops(t *testing.T) {
	p := newProject(t, 7)
	write(t, p.Root, settings.File, settings6)
	write(t, p.Root, logFile, `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","said":"s.md#a","area":"ipad","title":"t","text":"x","agreed":["Dalia","Lee"]}`+"\n"+
		`{"type":"decision","id":"D2","date":"2026-12-01","by":"Lee","said":"s.md#a","area":"ipad","title":"t","text":"x","agreed":["counsel"]}`+"\n")

	r, err := migrate.Migrator{Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	if want := "; dropped each contact's agreement, as only a person agrees: Dalia on D1 and counsel on D2;"; err != nil || len(r.Applied) != 1 || !strings.Contains(r.Applied[0].Did, want) {
		t.Errorf("Migrate() = %+v, %v; want what it did to hold %q", r, err, want)
	}
	if log := read(t, p.Root, logFile); strings.Contains(log, dalia) || strings.Contains(log, counsel) {
		t.Errorf("the log reads\n%s\nwant no contact's agreement left", log)
	}
}

func TestMigrationToFormat7MovesTheOwnersAccessFileToTheirID(t *testing.T) {
	tests := []struct {
		name  string
		files []string // the files in .ledger/access, by name
		moved string   // the one moved to Lee's id; "" for none
	}{
		{"the only one, named for a key", []string{"laptop"}, "laptop"},
		{"the only one, a dotfile beside it", []string{".DS_Store", "laptop"}, "laptop"},
		{"one named by the owner's id already", []string{lee}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := format6(t)
			remove(t, p.Root, ".ledger/access/LEE")
			for _, f := range tt.files {
				write(t, p.Root, ".ledger/access/"+f, "recipient: age1pq1"+f+"\n")
			}

			if _, err := (migrate.Migrator{Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
				t.Fatal(err)
			}

			for _, f := range tt.files {
				_, err := os.Stat(filepath.Join(p.Root, ".ledger", "access", f))
				if gone := err != nil; gone != (f == tt.moved) {
					t.Errorf("access/%s gone: %v, want %v", f, gone, f == tt.moved)
				}
			}
			if tt.moved != "" {
				if got := read(t, p.Root, ".ledger/access/"+lee); got != "recipient: age1pq1"+tt.moved+"\n" {
					t.Errorf("access/%s reads %q, want what access/%s held", lee, got, tt.moved)
				}
			}
		})
	}
}

func TestMigrationToFormat7RefusesEveryAccessFileButTheOwnersAndWritesNothing(t *testing.T) {
	const why = "the migration to format 7 failed: from format 7 each access file is named by its person's id, and Lee, the owner, " +
		"is the one person the migration names, whose access file is the only one, or the one named for them; "
	const then = "then run ledger migrate again, and commit it all together; once migrated, whoever each gave access joins with ledger join, for someone with access to grant them"
	tests := []struct {
		name    string
		files   []string // the files in .ledger/access, by name
		want    string
		wantFix string
	}{
		{
			name:    "others beside the one named for the owner",
			files:   []string{"desk", "lee", "sam"},
			want:    why + "it can't name .ledger/access/desk and .ledger/access/sam; nothing was written",
			wantFix: "take each out with git rm .ledger/access/desk .ledger/access/sam, " + then,
		},
		{
			name:    "a former person's beside the owner's id",
			files:   []string{"dalia", lee},
			want:    why + "it can't name .ledger/access/dalia; nothing was written",
			wantFix: "take each out with git rm .ledger/access/dalia, " + then,
		},
		{
			name:    "several, none named for the owner",
			files:   []string{"desk", "laptop"},
			want:    why + "none of .ledger/access/desk and .ledger/access/laptop is named for Lee, so which is theirs can't be told; nothing was written",
			wantFix: "where one is Lee's, rename it to .ledger/access/Lee with git mv, and take out each other with git rm; " + then,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := format6(t)
			remove(t, p.Root, ".ledger/access/LEE")
			for _, f := range tt.files {
				write(t, p.Root, ".ledger/access/"+f, "recipient: age1pq1"+f+"\n")
			}

			_, err := migrate.Migrator{Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || err.Error() != tt.want || fixer.Fix() != tt.wantFix {
				t.Fatalf("Migrate() with access files %q = %v; want %q, fix %q", tt.files, err, tt.want, tt.wantFix)
			}
			if got := read(t, p.Root, settings.File); got != settings6 {
				t.Errorf("%s after the refusal reads %q, want it as it was", settings.File, got)
			}
			if got := read(t, p.Root, logFile); got != format6Log {
				t.Errorf("the log after the refusal reads\n%s\nwant it as it was", got)
			}
			for _, f := range tt.files {
				if got := read(t, p.Root, ".ledger/access/"+f); got != "recipient: age1pq1"+f+"\n" {
					t.Errorf("access/%s after the refusal reads %q, want it as it was", f, got)
				}
			}
		})
	}
}

func TestMigrationToFormat7KeepsThePeopleFilePlainInAnEncryptedRecord(t *testing.T) {
	p := format6(t)
	encrypted := attributes6 + "* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\n"
	write(t, p.Root, attributesFile, encrypted)

	if _, err := (migrate.Migrator{Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if got, want := read(t, p.Root, attributesFile), encrypted+"people.toml merge=union\npeople.toml -filter -diff\n"; got != want {
		t.Errorf("the attributes read %q, want %q", got, want)
	}
}

func TestMigrationToFormat7IsTheSameOnEveryRun(t *testing.T) {
	first, second := format6(t), format6(t)
	m := migrate.Migrator{Migrations: migrate.Migrations()}

	for _, p := range []project.Project{first, second} {
		if _, err := m.Migrate(t.Context(), p); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range []string{logFile, settings.File, settings.PeopleFile, attributesFile} {
		if a, b := read(t, first.Root, f), read(t, second.Root, f); a != b {
			t.Errorf("%s migrated twice reads\n%s\nthen\n%s\nwant the same bytes", f, a, b)
		}
	}
}

func TestMigrationToFormat7LeavesARecordThatLoads(t *testing.T) {
	p := format6(t)
	if _, err := (migrate.Migrator{Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	p = reopen(t, p, 7)

	state, err := p.Loader().Load(t.Context())
	if err != nil {
		t.Fatalf("Load() after the migration error = %v", err)
	}
	if got := state.Waiting(record.Person(lee)); len(got.Calls) != 0 || len(got.Questions) != 2 {
		t.Errorf("Waiting(Lee) = %d calls, %d questions; want D2 and D4 agreed, and Q1 and Q2 his", len(got.Calls), len(got.Questions))
	}
	if who := p.Rules().People.Name(lee); who != "Lee" {
		t.Errorf("Name(%s) = %q, want Lee", lee, who)
	}
}

// reopen is p opened again, its settings read anew, for a Ledger that
// writes format writes.
func reopen(t *testing.T, p project.Project, writes int) project.Project {
	t.Helper()
	again, err := project.Open(t.Context(), fakeRepo{checkout: git.Checkout{TopLevel: p.Root, CommonDir: p.GitDir()}}, writes)
	if err != nil {
		t.Fatal(err)
	}
	return again
}

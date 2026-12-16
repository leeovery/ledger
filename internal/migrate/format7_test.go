package migrate_test

import (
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
// Lee, its owner, a person; Dalia and counsel, its people, contacts.
const (
	lee     = "p938es"
	dalia   = "c8a8e2"
	counsel = "c9zeuw"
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
	`{"by":"Sam","type":"finding","id":"F1","date":"2026-12-02","said":"s.md#a","area":"ipad","text":"f","known":"read"}`,
}, "\n") + "\n"

const settings6 = "format = 6\nowner = \"Lee\"\npeople = [\"Dalia\", \"counsel\"]\n"

// settings7 are settings6 migrated.
const settings7 = "format = 7\n\n[[people]]\nid = \"" + lee + "\"\nname = \"Lee\"\n\n" +
	"[[contacts]]\nid = \"" + dalia + "\"\nname = \"Dalia\"\n\n[[contacts]]\nid = \"" + counsel + "\"\nname = \"counsel\"\n"

// format6 is a format 6 project holding format6Log, for a Ledger that
// writes format 7.
func format6(t *testing.T) project.Project {
	t.Helper()
	p := newProject(t, 7)
	write(t, p.Root, settings.File, settings6)
	write(t, p.Root, logFile, format6Log)
	return p
}

func TestMigrationToFormat7NamesThePeopleByID(t *testing.T) {
	p := format6(t)

	r, err := migrate.Migrator{Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	did := "gave Lee the person's id " + lee + ", and made each of the people beyond them a contact: Dalia " + dalia + " and counsel " + counsel +
		"; rewrote 10 lines of the log to name them by id, and took out 1 line agreeing only decisions now their agreer's own; next, each person joins at their first session after this, as the summary says, as no machine knows its person yet"
	want := migrate.Report{From: 6, To: 7, Applied: []migrate.Applied{{To: 7, Did: did, Brings: brings7}}, Changed: []string{logFile, settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v;\nwant %+v", r, err, want)
	}
	if got := read(t, p.Root, logFile); got != format7Log {
		t.Errorf("the log reads\n%s\nwant\n%s", got, format7Log)
	}
	if got := read(t, p.Root, settings.File); got != settings7 {
		t.Errorf("the settings read %q, want %q", got, settings7)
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

	for _, f := range []string{logFile, settings.File} {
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

package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

// brings10 is what format 10 brings, as migrate says it.
const brings10 = "the read entry, which records that a closing read of the whole record ran, and in since the day it read from, " +
	"so the summary says when the next one is due"

// applied10 is the migration to format 10, applied.
var applied10 = migrate.Applied{To: 10, Did: "moved the format on, and changed nothing else", Brings: brings10}

func TestMigrationToFormat10MovesTheFormatOnOnceAndChangesNothingElse(t *testing.T) {
	p := newProject(t, 10)
	write(t, p.Root, settings.File, "format = 9\nencrypt = true\n")
	write(t, p.Root, settings.PeopleFile, people7At8)
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	r, err := m.Migrate(t.Context(), p)

	// No OneOff: a move from format 9 makes none of its rewrite.
	want := migrate.Report{From: 9, To: 10, Applied: []migrate.Applied{applied10}, Changed: []string{settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() of a format 9 record = %+v, %v; want %+v", r, err, want)
	}
	after := snapshot(t, p.Root)
	if got := after[settings.File]; got != "format = 10\nencrypt = true\n" {
		t.Errorf("the settings read %q, want the format moved on alone", got)
	}
	delete(before, settings.File)
	delete(after, settings.File)
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond the settings:\n%q\nwant\n%q", after, before)
	}
	if again, err := m.Migrate(t.Context(), p); err != nil || !reflect.DeepEqual(again, migrate.Report{From: 10, To: 10}) {
		t.Errorf("Migrate() again = %+v, %v; want nothing to migrate", again, err)
	}
}

func TestMigrationFromFormat8ToFormat10StillMakesFormat9sRewrite(t *testing.T) {
	p, s := judged(t)
	p = reopen(t, p, 10)

	first, err := migrate9(t, p, s)

	if err != nil || first.To != 8 || !first.Waits() {
		t.Fatalf("Migrate() of a format 8 record needing judgement = %+v, %v; want it waiting at format 8 on its worksheet", first, err)
	}
	write(t, p.Root, migrate.Worksheet9, filled(`commits = ["`+signedAt+`"]`, `commits = ["`+laterCode+`"]`, `kind = "code"
commits = ["`+laterCode+`"]`))

	r, err := migrate9(t, p, s)

	if err != nil || r.From != 8 || r.To != 10 || !r.OneOff.Rewrites() || len(r.Applied) != 2 || r.Applied[0].To != 9 || r.Applied[1] != applied10 {
		t.Fatalf("Migrate() with the worksheet filled in = %+v, %v; want the lines rewritten, then the record moved to format 10", r, err)
	}
	if got := read(t, p.Root, settings.File); got != "format = 10\n" {
		t.Errorf("the settings read %q, want format 10", got)
	}
}

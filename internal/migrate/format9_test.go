package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

// brings9 is what format 9 brings, as migrate says it.
const brings9 = "the commits field, on a decision, a finding, an experiment, a progress entry and a note: code, config included, is named " +
	"by its commits there, never by a path in evidence, each given by its hash, short or full, and stored in full; " +
	"and the moved entry, which records that a path evidence names, a folder's or a file's, moved to another or became a research report, " +
	"or that a commit was rewritten as another, so every read follows it there"

func TestMigrationToFormat9MovesTheFormatOnAndChangesNothingElse(t *testing.T) {
	p := newProject(t, 9)
	write(t, p.Root, settings.File, "format = 8\nencrypt = true\n")
	write(t, p.Root, settings.PeopleFile, people7At8)
	before := snapshot(t, p.Root)

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	did := "rewrote no committed line: nothing in the log needed it"
	want := migrate.Report{From: 8, To: 9, Applied: []migrate.Applied{{To: 9, Did: did, Brings: brings9}},
		Changed: []string{settings.File}, OneOff: &migrate.OneOff{}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() of a format 8 record = %+v, %v; want %+v", r, err, want)
	}
	after := snapshot(t, p.Root)
	if got := after[settings.File]; got != "format = 9\nencrypt = true\n" {
		t.Errorf("the settings read %q, want the format moved on alone", got)
	}
	delete(before, settings.File)
	delete(after, settings.File)
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond the settings:\n%q\nwant\n%q", after, before)
	}
}

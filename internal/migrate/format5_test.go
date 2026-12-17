package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

func TestMigrationToFormat5ChangesNothingButTheFormat(t *testing.T) {
	p := newProject(t, 5)
	write(t, p.Root, settings.File, "format = 4 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	r, err := m.Migrate(t.Context(), p)

	brings := "the encrypt setting: a project may keep its record encrypted in git, each line on its own, " +
		"and plain on disk on every machine with a key"
	want := migrate.Report{From: 4, To: 5, Applied: []migrate.Applied{{To: 5, Did: "nothing to rewrite", Brings: brings}}, Changed: []string{settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() of a format 4 record = %+v, %v; want %+v", r, err, want)
	}
	after := snapshot(t, p.Root)
	if got, want := after[settings.File], "format = 5 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"; got != want {
		t.Errorf("the settings read %q, want %q", got, want)
	}
	delete(before, settings.File)
	delete(after, settings.File)
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond the settings:\n%q\nwant\n%q", after, before)
	}
}

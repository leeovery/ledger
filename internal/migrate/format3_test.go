package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

func TestMigrationToFormat3ChangesNothingButTheFormat(t *testing.T) {
	p := newProject(t, 3)
	write(t, p.Root, settings.File, "format = 2 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	r, err := m.Migrate(t.Context(), p)

	brings := "the keep entry: where an entry the summary names as affected still holds, a keep names what it rests on now, and the summary stops naming it"
	want := migrate.Report{From: 2, To: 3, Applied: []migrate.Applied{{To: 3, Did: "nothing to rewrite", Brings: brings}}, Changed: []string{settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() of a format 2 record = %+v, %v; want %+v", r, err, want)
	}
	after := snapshot(t, p.Root)
	if got, want := after[settings.File], "format = 3 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"; got != want {
		t.Errorf("the settings read %q, want %q", got, want)
	}
	delete(before, settings.File)
	delete(after, settings.File)
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond the settings:\n%q\nwant\n%q", after, before)
	}
}

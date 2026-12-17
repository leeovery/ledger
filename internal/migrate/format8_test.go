package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

// brings8 is what format 8 brings, as migrate says it.
const brings8 = "services: holders of access that aren't people, such as a check on GitHub, each listed in .ledger/people.toml under services, " +
	"with an access file of its own, given with ledger service add NAME KEY and taken with ledger service remove NAME"

// people7At8 is the people file a format 7 record holds, people7, as the
// migration to format 8 leaves it.
const people7At8 = people7 + "\nservices = [\n]\n"

func TestMigrationToFormat8AddsAnEmptyListOfServicesAndNothingElse(t *testing.T) {
	p := newProject(t, 8)
	write(t, p.Root, settings.File, "format = 7\nencrypt = true\n")
	write(t, p.Root, settings.PeopleFile, people7)
	write(t, p.Root, ".ledger/access/"+lee, "recipient: age1pq1x\n")
	before := snapshot(t, p.Root)

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	want := migrate.Report{From: 7, To: 8, Applied: []migrate.Applied{{To: 8, Did: "added an empty list of services to .ledger/people.toml", Brings: brings8}},
		Changed: []string{settings.PeopleFile, settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() of a format 7 record = %+v, %v; want %+v", r, err, want)
	}
	after := snapshot(t, p.Root)
	if got := after[settings.PeopleFile]; got != people7At8 {
		t.Errorf("the people file reads %q, want %q", got, people7At8)
	}
	if got := after[settings.File]; got != "format = 8\nencrypt = true\n" {
		t.Errorf("the settings read %q, want the format moved on alone", got)
	}
	for _, f := range []string{settings.File, settings.PeopleFile} {
		delete(before, f)
		delete(after, f)
	}
	if !maps.Equal(after, before) {
		t.Errorf("the migration changed files beyond the settings and the people file:\n%q\nwant\n%q", after, before)
	}
}

func TestMigrationToFormat8LeavesARecordWithNoPeopleFileAsItIs(t *testing.T) {
	p := newProject(t, 8)
	write(t, p.Root, settings.File, "format = 7\n")

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	did := "nothing to rewrite: there's no .ledger/people.toml, which lists no one"
	if err != nil || len(r.Applied) != 1 || r.Applied[0].Did != did || !reflect.DeepEqual(r.Changed, []string{settings.File}) {
		t.Fatalf("Migrate() of a format 7 record with no people file = %+v, %v; want it to say %q, and change the settings alone", r, err, did)
	}
	if _, wrote := snapshot(t, p.Root)[settings.PeopleFile]; wrote {
		t.Errorf("the migration wrote %s, which wasn't there", settings.PeopleFile)
	}
}

// A record from before format 7 passes through format 7's people file on
// its way, and ends with the people file format 8 writes, as a record
// migrated to 7 and then to 8 does: the two meet line for line.
func TestMigrationFromFormat6ToFormat8WritesThePeopleFileAsFormat8ListsIt(t *testing.T) {
	p := reopen(t, format6(t), 8)

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	if err != nil || r.From != 6 || r.To != 8 || len(r.Applied) != 2 {
		t.Fatalf("Migrate() of a format 6 record = %+v, %v; want it moved to format 8 by two migrations", r, err)
	}
	if got := read(t, p.Root, settings.PeopleFile); got != people7At8 {
		t.Errorf("the people file reads %q, want %q", got, people7At8)
	}
	who, err := settings.ParsePeople([]byte(people7At8))
	if err != nil {
		t.Fatal(err)
	}
	if encoded := string(settings.EncodePeople(who)); encoded != people7At8 {
		t.Errorf("EncodePeople() of the people the migration lists = %q, want the migration's own text, %q", encoded, people7At8)
	}
}

// A commit at format 7, read by a Ledger that writes format 8, reads as the
// migration writes it: its people file with a list of services.
func TestCurrentReadsACommitAtFormat7AsTheMigrationToFormat8WritesIt(t *testing.T) {
	p := newProject(t, 8)
	write(t, p.Root, settings.File, "format = 7\n")
	write(t, p.Root, settings.PeopleFile, people7)
	tree := committedTree(t, p.Root)

	got, err := migrate.Current(migrate.Migrations(), p, tree)

	if f := filesOf(t, got); err != nil || f[settings.PeopleFile] != people7At8 || f[settings.File] != "format = 8\n" {
		t.Errorf("Current() of a format 7 commit = %q, %v; want its people file %q, at format 8", f, err, people7At8)
	}
}

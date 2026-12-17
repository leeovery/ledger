package migrate_test

import (
	"maps"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/settings"
)

// brings6 is what format 6 brings, as migrate says it.
const brings6 = "random ids, such as D7k2mx, so branches rarely clash, and Ledger refuses a clash; and the log and session files merged by git's union rule, " +
	"so a branch merges or rebases as the project does, with nothing renumbered"

func TestMigrationToFormat6WritesTheUnionLinesAndNothingElse(t *testing.T) {
	const filterLines = "* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\n"
	tests := []struct {
		name   string
		before string // the record's attributes before; "" for none there
		want   string
	}{
		{"no attributes", "", "record.jsonl merge=union\nsessions/** merge=union\n"},
		{"an encrypted record's, the filter's lines", filterLines, filterLines + "record.jsonl merge=union\nsessions/** merge=union\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProject(t, 6)
			write(t, p.Root, settings.File, "format = 5 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
			if tt.before != "" {
				write(t, p.Root, attributes.File, tt.before)
			}
			before := snapshot(t, p.Root)
			m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

			r, err := m.Migrate(t.Context(), p)

			did := "wrote the union lines into .ledger/.gitattributes; next, a branch made before this conflicts once, in the log and the session files, " +
				"when it merges the default branch, because git reads the union lines from the branch checked out: keep both sides' lines, or rebase the branch instead"
			want := migrate.Report{From: 5, To: 6, Applied: []migrate.Applied{{To: 6, Did: did, Brings: brings6}},
				Changed: []string{attributes.File, settings.File}}
			if err != nil || !reflect.DeepEqual(r, want) {
				t.Fatalf("Migrate() of a format 5 record = %+v, %v; want %+v", r, err, want)
			}
			after := snapshot(t, p.Root)
			if got := after[attributes.File]; got != tt.want {
				t.Errorf("the attributes read %q, want %q", got, tt.want)
			}
			if got, want := after[settings.File], "format = 6 # moved on by migrate\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"; got != want {
				t.Errorf("the settings read %q, want %q", got, want)
			}
			for _, f := range []string{settings.File, attributes.File} {
				delete(before, f)
				delete(after, f)
			}
			if !maps.Equal(after, before) {
				t.Errorf("the migration changed files beyond the settings and the attributes:\n%q\nwant\n%q", after, before)
			}
		})
	}
}

func TestMigrationToFormat6LeavesUnionLinesThereAsTheyAre(t *testing.T) {
	p := newProject(t, 6)
	write(t, p.Root, settings.File, "format = 5\nowner = \"Lee\"\n")
	there := string(attributes.Union()) + string(filter.Attributes())
	write(t, p.Root, attributes.File, there)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	r, err := m.Migrate(t.Context(), p)

	did := "nothing to rewrite: .ledger/.gitattributes holds the union lines"
	if err != nil || len(r.Applied) != 1 || r.Applied[0].Did != did {
		t.Fatalf("Migrate() of a format 5 record holding the union lines = %+v, %v; want it to say %q", r, err, did)
	}
	if got := read(t, p.Root, attributes.File); got != there {
		t.Errorf("the attributes read %q, want them as they were, %q", got, there)
	}
}

func TestMigrationOnFromFormat6ToFormat7LeavesOutFormat6sStepForOlderBranches(t *testing.T) {
	p := newProject(t, 7)
	write(t, p.Root, settings.File, "format = 5\nowner = \"Lee\"\n")

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	// Format 7 refuses a branch that merges or rebases before it migrates,
	// so format 6's step for such a branch, keeping both sides' lines or
	// rebasing, no longer holds.
	if err != nil || len(r.Applied) != 2 || r.Applied[0].Did != "wrote the union lines into .ledger/.gitattributes" {
		t.Errorf("Migrate() of a format 5 record to format 7 = %+v, %v; want format 6's line to say only what it wrote", r, err)
	}
}

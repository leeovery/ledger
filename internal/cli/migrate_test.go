package cli_test

import (
	"bytes"
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
)

// retitle is the migration to format to that retitles each entry titled old
// as new.
func retitle(to int, old, new string) migrate.Migration {
	return migrate.Migration{
		To:    to,
		Reads: []migrate.Part{migrate.Log},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			log := ".ledger/record.jsonl"
			text := bytes.ReplaceAll(in[log], []byte(`"title":`+q(old)), []byte(`"title":`+q(new)))
			return migrate.Change{Write: migrate.Texts{log: text}, Did: "retitled " + old + " as " + new}, nil
		},
	}
}

// olderRecord is a project holding D1, titled "t", whose Ledger writes format
// 3, moving the record on from 1 through two migrations of the log.
func olderRecord(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	l.add(dec())
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	l.writes = 3
	l.migrator = migrate.Migrator{Git: l.git, Migrations: []migrate.Migration{
		retitle(2, "t", "two"),
		retitle(3, "two", "three"),
	}}
	return l
}

func TestMigratePrintsEachMigrationApplied(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"migrate", []string{"migrate"}},
		{"migrate.json", []string{"migrate", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l := olderRecord(t)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 0 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestMigrateMovesTheRecordAndItsFormatOn(t *testing.T) {
	l := olderRecord(t)

	if code, _, stderr := l.run(t.Context(), "", "migrate"); code != 0 {
		t.Fatalf("ledger migrate = %d, stderr %q", code, stderr)
	}

	if got, want := read(t, l.root, ".ledger/record.jsonl"), line("D1", "title", q("three")); got != want {
		t.Errorf("the log reads %q, want %q", got, want)
	}
	if got, want := read(t, l.root, ".ledger.toml"), "format = 3\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"; got != want {
		t.Errorf(".ledger.toml reads %q, want %q", got, want)
	}
}

func TestMigrateSaysWhenThereIsNothingToMigrate(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"as text", []string{"migrate"}, "nothing to migrate: the record is format 2, the format this Ledger writes\n"},
		{"as JSON", []string{"migrate", "--json"}, `{"from":2,"to":2,"applied":[]}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger %q with nothing to migrate changed the files", tt.args)
			}
		})
	}
}

// formatOne is a project of format 1, with page_limit set and a plan.md,
// whose Ledger ships its own migrations.
func formatOne(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\npage_limit = 3000\n")
	write(t, filepath.Join(l.root, ".ledger", "plan.md"), "# Plan\n\n## Where we are\n")
	return l
}

func TestMigrateMovesAFormat1RecordToFormat2(t *testing.T) {
	l := formatOne(t)

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "format 2: renamed .ledger/plan.md to .ledger/now.md, and moved page_limit into page_limits, as the limit of .ledger/product.md; " +
		"next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md\n" +
		"migrated the record from format 1 to format 2\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if got, want := read(t, l.root, ".ledger.toml"), "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\npage_limits = { \".ledger/product.md\" = 3000 }\n"; got != want {
		t.Errorf(".ledger.toml reads %q, want %q", got, want)
	}
	if got := read(t, l.root, ".ledger/now.md"); got != "# Plan\n\n## Where we are\n" {
		t.Errorf(".ledger/now.md reads %q, want plan.md's text", got)
	}
}

func TestMigrateRefusesARecordHoldingPlanAndNowAndSaysWhatToDo(t *testing.T) {
	l := formatOne(t)
	write(t, filepath.Join(l.root, ".ledger", "now.md"), "# Now\n")
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "ledger: the migration to format 2 failed: .ledger/plan.md and .ledger/now.md both exist, so plan.md can't be renamed to now.md; nothing was written\n" +
		"fix: delete one, keeping in the other what's current, then run ledger migrate again\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger migrate = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Error("ledger migrate that was refused changed the files")
	}
}

func TestMigrateRefusesARecordNewerThanThisLedger(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 3\nowner = \"Lee\"\n")

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "ledger: .ledger.toml: the record is format 3, newer than this Ledger, which knows format 2 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\n" +
		"fix: upgrade Ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger migrate = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func TestMigrateSaysWhichMigrationFailedAndWritesNothing(t *testing.T) {
	l := olderRecord(t)
	l.migrator.Migrations[1] = migrate.Migration{
		To:    3,
		Reads: []migrate.Part{migrate.Log},
		Apply: func(migrate.Texts) (migrate.Change, error) { return migrate.Change{}, errors.New("D1 has no title") },
	}
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "migrate", "--json")

	want := `{"error":{"kind":"failed","message":"the migration to format 3 failed: D1 has no title; nothing was written"}}` + "\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("ledger migrate --json = %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Error("ledger migrate that failed changed the files")
	}
}

func TestRenumberRefusesARecordNewerThanThisLedger(t *testing.T) {
	l, _ := rebased(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 3\nowner = \"Lee\"\n")
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	want := "ledger: .ledger.toml: the record is format 3, newer than this Ledger, which knows format 2 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\n" +
		"fix: upgrade Ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger renumber = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Error("ledger renumber of a newer record changed the files")
	}
}

func TestRenumberRefusesARecordOlderThanThisLedger(t *testing.T) {
	l, _ := rebased(t)
	l.writes = 3
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	want := "ledger: .ledger.toml: the record is format 2, older than this Ledger, which writes format 3, so it can be read but not written until it's migrated\n" +
		"fix: ledger migrate\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger renumber = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Error("ledger renumber of an older record changed the files")
	}
}

func TestAddRefusesARecordOlderThanThisLedger(t *testing.T) {
	l := newLedger(t)
	l.writes = 3

	code, _, stderr := l.run(t.Context(), dec(), "add")

	if want := "fix: ledger migrate\n"; code != 1 || !strings.HasSuffix(stderr, want) {
		t.Errorf("ledger add = %d, stderr %q; want 1, ending %q", code, stderr, want)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != "" {
		t.Errorf("the log reads %q after a refused add, want it empty", got)
	}
}

func TestHookSessionStartSaysWhenTheRecordIsOlder(t *testing.T) {
	l := newLedger(t)
	l.writes = 3

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	want := "\naffected: none\nlive specs: none\n.ledger.toml: the record is format 2, older than this Ledger, which writes format 3, so it can be read but not written until it's migrated\n" +
		"fix: ledger migrate\n\n# How to keep the record\n"
	if code != 0 || !strings.Contains(stdout, want) || stderr != "" {
		t.Errorf("ledger hook session-start = %d, stdout %q, stderr %q; want 0, holding %q", code, stdout, stderr, want)
	}
}

func TestHookSessionStartSaysWhenTheRecordIsNewerThenGivesThePractice(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		owner    string
	}{
		{"its settings all ones this Ledger knows", "format = 3\nowner = \"Sam\"\n", "Sam"},
		{"a setting only a newer Ledger knows", "format = 3\nowner = \"Sam\"\nlenses = [\"x\"]\n", "Sam"},
		{"no owner this Ledger can read", "format = 3\nkeeper = \"Sam\"\n", "the owner"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger.toml"), tt.settings)

			code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

			want := "# Where the record stands\n.ledger.toml: the record is format 3, newer than this Ledger, which knows format 2 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\nfix: upgrade Ledger\n\n# How to keep the record\n"
			if code != 0 || !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, tt.owner+" is the owner") || stderr != "" {
				t.Errorf("ledger hook session-start = %d, stdout %q, stderr %q; want 0, opening %q, %s the owner", code, stdout, stderr, want, tt.owner)
			}
		})
	}
}

package migrate_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

const (
	logFile     = record.LogPath
	sessionFile = ".ledger/sessions/2026-12-01.md"
	productFile = ".ledger/product.md"
	settings1   = "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"
)

// decision is a line of the log: decision id, titled title.
func decision(id, title string) string {
	return fmt.Sprintf(`{"type":"decision","id":%q,"date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"ipad","title":%q,"text":"x"}`+"\n", id, title)
}

// newProject is a project of format 1, owned by Lee with Dalia, whose log
// holds D1, titled "one", with a session file and a product page, for a
// Ledger that writes format writes.
func newProject(t *testing.T, writes int) project.Project {
	t.Helper()
	root := t.TempDir()
	write(t, root, settings.File, settings1)
	write(t, root, logFile, decision("D1", "one"))
	write(t, root, sessionFile, "# 1 Dec 2026\n\n## The iPad key\n")
	write(t, root, productFile, "# Product\n\n- One (D1).\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), fakeRepo{checkout: git.Checkout{TopLevel: root, CommonDir: filepath.Join(root, ".git")}}, writes)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// renameIn is the migration to format to that rewrites old as new in the log.
func renameIn(to int, old, new string) migrate.Migration {
	return migrate.Migration{
		To:     to,
		Brings: "titles of " + new,
		Reads:  []migrate.Part{migrate.Log},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			text := bytes.ReplaceAll(in[logFile], []byte(old), []byte(new))
			return migrate.Change{Write: migrate.Texts{logFile: text}, Did: "renamed " + old + " to " + new}, nil
		},
	}
}

// failing is the migration to format to that fails, saying why.
func failing(to int, why string) migrate.Migration {
	return migrate.Migration{
		To:    to,
		Reads: []migrate.Part{migrate.Log},
		Apply: func(migrate.Texts) (migrate.Change, error) { return migrate.Change{}, errors.New(why) },
	}
}

// changing is the migration to format to, reading parts and files, that
// makes c of what it's handed.
func changing(to int, parts []migrate.Part, files []string, c migrate.Change) migrate.Migration {
	return migrate.Migration{
		To:    to,
		Reads: parts,
		Files: files,
		Apply: func(migrate.Texts) (migrate.Change, error) { return c, nil },
	}
}

func TestMigrateAppliesEachMigrationInOrderOfItsFormat(t *testing.T) {
	p := newProject(t, 3)
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{renameIn(3, `"two"`, `"three"`), renameIn(2, `"one"`, `"two"`)}}

	r, err := m.Migrate(t.Context(), p)

	want := migrate.Report{From: 1, To: 3, Applied: []migrate.Applied{
		{To: 2, Did: `renamed "one" to "two"`, Brings: `titles of "two"`},
		{To: 3, Did: `renamed "two" to "three"`, Brings: `titles of "three"`},
	}, Changed: []string{logFile, settings.File}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	if got := read(t, p.Root, logFile); got != decision("D1", "three") {
		t.Errorf("the log reads %q, want D1 titled three", got)
	}
}

func TestMigrateChangesOnlyTheFormatOfTheSettingsNoMigrationRewrites(t *testing.T) {
	p := newProject(t, 2)
	write(t, p.Root, settings.File, "# Ledger's settings\nowner = \"Lee\"   # the owner\nformat = 1 # moved on by migrate\nfrozen = [\".ledger/history/\"]\n")
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{renameIn(2, `"one"`, `"two"`)}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	want := "# Ledger's settings\nowner = \"Lee\"   # the owner\nformat = 2 # moved on by migrate\nfrozen = [\".ledger/history/\"]\n"
	if got := read(t, p.Root, settings.File); got != want {
		t.Errorf("the settings after migrating read %q, want %q", got, want)
	}
}

func TestMigrateHandsAMigrationOnlyThePartsItReads(t *testing.T) {
	p := newProject(t, 2)
	var handed []string
	m := migrate.Migrator{Git: gittest.New(), Migrations: []migrate.Migration{{
		To:    2,
		Reads: []migrate.Part{migrate.Sessions, migrate.Pages},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			handed = slices.Sorted(maps.Keys(in))
			return migrate.Change{Write: migrate.Texts{sessionFile: append(in[sessionFile], "\n## Later\n"...)}, Did: "added a heading"}, nil
		},
	}}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if want := []string{productFile, sessionFile}; !slices.Equal(handed, want) {
		t.Errorf("the migration was handed %q, want the pages that exist and the session files, %q", handed, want)
	}
	if got := read(t, p.Root, sessionFile); got != "# 1 Dec 2026\n\n## The iPad key\n\n## Later\n" {
		t.Errorf("the session file reads %q, want the heading added", got)
	}
}

func TestMigrateHandsAMigrationTheSettingsAndEachOfItsFilesThereIs(t *testing.T) {
	p := newProject(t, 2)
	var handed migrate.Texts
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{{
		To:    2,
		Reads: []migrate.Part{migrate.Settings},
		Files: []string{productFile, ".ledger/now.md"},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			handed = in
			return migrate.Change{}, nil
		},
	}}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	want := migrate.Texts{settings.File: []byte(settings1), productFile: []byte("# Product\n\n- One (D1).\n")}
	if !reflect.DeepEqual(handed, want) {
		t.Errorf("the migration was handed %q, want the settings and the one of its files there is, %q", handed, want)
	}
}

func TestMigrateMovesAFileAndRewritesTheSettingsBeyondTheirFormat(t *testing.T) {
	p := newProject(t, 2)
	moved := ".ledger/moved.md"
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{changing(2, []migrate.Part{migrate.Settings}, []string{productFile, moved}, migrate.Change{
		Write:  migrate.Texts{moved: []byte("# Product\n\n- One (D1).\n"), settings.File: []byte(settings1 + "frozen = [\".ledger/history/\"]\n")},
		Remove: []string{productFile},
	})}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if got := read(t, p.Root, moved); got != "# Product\n\n- One (D1).\n" {
		t.Errorf("%s reads %q, want the text moved to it", moved, got)
	}
	if _, err := os.Stat(filepath.Join(p.Root, productFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there after the migration moved it: %v", productFile, err)
	}
	if got, want := read(t, p.Root, settings.File), "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\nfrozen = [\".ledger/history/\"]\n"; got != want {
		t.Errorf("the settings read %q, want the line the migration added, at format 2: %q", got, want)
	}
}

func TestMigrateKeepsAFilesModeThroughEachMove(t *testing.T) {
	p := newProject(t, 3)
	if err := os.Chmod(filepath.Join(p.Root, productFile), 0o600); err != nil {
		t.Fatal(err)
	}
	first, second := ".ledger/first.md", ".ledger/second.md"
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{
		changing(2, nil, []string{productFile, first}, migrate.Change{Move: map[string]string{productFile: first}}),
		changing(3, nil, []string{first, second}, migrate.Change{Move: map[string]string{first: second}}),
	}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(p.Root, second))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%s, moved twice from %s at 0600, = %v, %v; want it at 0600", second, productFile, info, err)
	}
	if got := read(t, p.Root, second); got != "# Product\n\n- One (D1).\n" {
		t.Errorf("%s reads %q, want %s's text", second, got, productFile)
	}
	for _, gone := range []string{productFile, first} {
		if _, err := os.Stat(filepath.Join(p.Root, gone)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there after the moves: %v", gone, err)
		}
	}
}

func TestMigrateHandsALaterMigrationTheFilesAnEarlierOneLeft(t *testing.T) {
	p := newProject(t, 3)
	moved := ".ledger/moved.md"
	var handed []string
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{
		changing(2, nil, []string{productFile, moved}, migrate.Change{Write: migrate.Texts{moved: []byte("# Moved\n")}, Remove: []string{productFile}}),
		{
			To:    3,
			Files: []string{productFile, moved},
			Apply: func(in migrate.Texts) (migrate.Change, error) {
				handed = slices.Sorted(maps.Keys(in))
				return migrate.Change{}, nil
			},
		},
	}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if want := []string{moved}; !slices.Equal(handed, want) {
		t.Errorf("the later migration was handed %q, want the file the earlier one added and not the one it removed, %q", handed, want)
	}
}

func TestMigrateRemovesNothingWhenAFileCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	p := newProject(t, 2)
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{changing(2, nil, []string{productFile, ".ledger/now.md"}, migrate.Change{
		Write:  migrate.Texts{".ledger/now.md": []byte("# Product\n\n- One (D1).\n")},
		Remove: []string{productFile},
	})}}
	before := snapshot(t, p.Root)
	if err := os.Chmod(p.Root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p.Root, 0o755) })

	_, err := m.Migrate(t.Context(), p)

	if err == nil || !strings.HasSuffix(err.Error(), "; nothing was changed") {
		t.Errorf("Migrate() where the settings, last, can't be written error = %v, want it to say nothing was changed", err)
	}
	if after := snapshot(t, p.Root); !maps.Equal(after, before) {
		t.Errorf("Migrate() that couldn't write left the files\n%q\nwant them as they were\n%q", after, before)
	}
}

func TestMigrateTakesOutTheFoldersItMadeWhenAFileCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	p := newProject(t, 2)
	moved := ".ledger/new/deeper/product.md"
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{
		changing(2, nil, []string{productFile, moved}, migrate.Change{Move: map[string]string{productFile: moved}}),
	}}
	if err := os.Chmod(p.Root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p.Root, 0o755) })

	_, err := m.Migrate(t.Context(), p)

	if err == nil {
		t.Fatal("Migrate() where the settings, last, can't be written error = nil, want it refused")
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".ledger", "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder made for %s is there after the failure: %v; want it taken out", moved, err)
	}
}

func TestMigrateWritesAPageThatIsALinkThroughIt(t *testing.T) {
	p := newProject(t, 2)
	write(t, p.Root, settings.File, settings1+"pages = [\"CLAUDE.md\"]\n")
	write(t, p.Root, "AGENTS.md", "# Agents (D1)\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(p.Root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), fakeRepo{checkout: git.Checkout{TopLevel: p.Root, CommonDir: filepath.Join(p.Root, ".git")}}, 2)
	if err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().Stdout("ls-files --cached --others --exclude-standard --full-name -z -- :(top,literal).ledger/product.md :(top,literal).ledger/plan.md :(top,literal).ledger/glossary.md :(top,literal)CLAUDE.md",
		".ledger/product.md\x00CLAUDE.md\x00")
	m := migrate.Migrator{Git: fake, Migrations: []migrate.Migration{{
		To:    2,
		Reads: []migrate.Part{migrate.Pages},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			return migrate.Change{Write: migrate.Texts{"CLAUDE.md": bytes.ReplaceAll(in["CLAUDE.md"], []byte("D1"), []byte("D9"))}, Did: "renamed D1"}, nil
		},
	}}}

	if _, err := m.Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if link, err := os.Readlink(filepath.Join(p.Root, "CLAUDE.md")); err != nil || link != "AGENTS.md" {
		t.Errorf("CLAUDE.md links to %q, %v; want the link kept", link, err)
	}
	if got := read(t, p.Root, "AGENTS.md"); got != "# Agents (D9)\n" {
		t.Errorf("AGENTS.md reads %q, want the page written through its link", got)
	}
}

func TestMigrateWritesNothingWhenItFails(t *testing.T) {
	log := []migrate.Part{migrate.Log}
	rewritesTheSettings := changing(2, log, nil, migrate.Change{Write: migrate.Texts{settings.File: []byte("format = 9\n")}})
	addsAFileItDoesNotName := changing(2, log, nil, migrate.Change{Write: migrate.Texts{".ledger/now.md": []byte("# Now\n")}})
	removesAFileItDoesNotRead := changing(2, log, nil, migrate.Change{Remove: []string{productFile}})
	writesAndRemovesOne := changing(2, log, nil, migrate.Change{Write: migrate.Texts{logFile: nil}, Remove: []string{logFile}})
	writesOneTwice := changing(2, log, []string{productFile, ".ledger/moved.md"}, migrate.Change{
		Write: migrate.Texts{".ledger/moved.md": []byte("# Moved\n")},
		Move:  map[string]string{productFile: ".ledger/moved.md"},
	})
	unreadableSettings := changing(2, []migrate.Part{migrate.Settings}, nil, migrate.Change{Write: migrate.Texts{settings.File: []byte(settings1 + "lenses = [\"x\"]\n")}})
	tests := []struct {
		name       string
		migrations []migrate.Migration
		want       string
	}{
		{
			name:       "at the first migration that fails, after one that worked",
			migrations: []migrate.Migration{renameIn(2, `"one"`, `"two"`), failing(3, "the log holds a line it can't read"), renameIn(4, `"two"`, `"four"`)},
			want:       "the migration to format 3 failed: the log holds a line it can't read; nothing was written",
		},
		{
			name:       "where what the migrations leave doesn't replay",
			migrations: []migrate.Migration{renameIn(2, `"D1"`, `"Q1"`), renameIn(3, `"two"`, `"three"`), renameIn(4, `"four"`, `"four"`)},
			want:       "the record migrated from format 1 to 4 doesn't load: .ledger/record.jsonl:1: a decision's id starts D, so Q1 is not one; nothing was written",
		},
		{
			name:       "where a migration rewrites a file it doesn't read",
			migrations: []migrate.Migration{rewritesTheSettings, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the migration to format 2 failed: it wrote .ledger.toml, which it doesn't read; nothing was written",
		},
		{
			name:       "where a migration adds a file it doesn't name",
			migrations: []migrate.Migration{addsAFileItDoesNotName, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the migration to format 2 failed: it wrote .ledger/now.md, which it doesn't read; nothing was written",
		},
		{
			name:       "where a migration removes a file it isn't handed",
			migrations: []migrate.Migration{removesAFileItDoesNotRead, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the migration to format 2 failed: it removed .ledger/product.md, which it wasn't handed; nothing was written",
		},
		{
			name:       "where a migration both writes and removes a file",
			migrations: []migrate.Migration{writesAndRemovesOne, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the migration to format 2 failed: it both wrote and removed .ledger/record.jsonl; nothing was written",
		},
		{
			name:       "where a migration writes a file twice",
			migrations: []migrate.Migration{writesOneTwice, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the migration to format 2 failed: it wrote .ledger/moved.md twice; nothing was written",
		},
		{
			name:       "where the settings the migrations leave don't read",
			migrations: []migrate.Migration{unreadableSettings, renameIn(3, `"one"`, `"three"`), renameIn(4, `"three"`, `"four"`)},
			want:       "the settings migrated from format 1 to 4 don't read: .ledger.toml: unknown setting \"lenses\"; nothing was written",
		},
		{
			name:       "where a format has no migration to it",
			migrations: []migrate.Migration{renameIn(2, `"one"`, `"two"`), renameIn(4, `"two"`, `"four"`)},
			want:       "this Ledger writes format 4 but has no migration to format 3, so it can't move the record from format 1; nothing was written",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newProject(t, 4)
			before := snapshot(t, p.Root)
			m := migrate.Migrator{Git: newStager(), Migrations: tt.migrations}

			_, err := m.Migrate(t.Context(), p)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Migrate() error = %v, want %q", err, tt.want)
			}
			if after := snapshot(t, p.Root); !maps.Equal(after, before) {
				t.Errorf("Migrate() that failed left the files\n%q\nwant them as they were\n%q", after, before)
			}
		})
	}
}

func TestMigrateReplaysTheRecordByTheRulesOfTheSettingsItLeaves(t *testing.T) {
	p := newProject(t, 7)
	write(t, p.Root, settings.File, "format = 6\nowner = \"Lee\"\n")
	write(t, p.Root, logFile, `{"type":"decision","id":"D1","date":"2026-12-01","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"ipad","title":"t","text":"x"}`+"\n")
	before := snapshot(t, p.Root)
	leavesNoWith := changing(7, []migrate.Part{migrate.Settings}, []string{settings.PeopleFile}, migrate.Change{Write: migrate.Texts{
		settings.File:       []byte("format = 6\n"),
		settings.PeopleFile: []byte("people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]\n\ncontacts = [\n]\n"),
	}})

	_, err := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{leavesNoWith}}.Migrate(t.Context(), p)

	want := "the record migrated from format 6 to 7 doesn't load: .ledger/record.jsonl:1: with is missing: each of Claude's entries names the person whose session made it, as ledger add gives it; nothing was written"
	if err == nil || err.Error() != want {
		t.Errorf("Migrate() leaving one of Claude's entries with no with at format 7 error = %v, want %q", err, want)
	}
	if after := snapshot(t, p.Root); !maps.Equal(after, before) {
		t.Error("Migrate() that failed changed the files")
	}
}

func TestMigrateRunsNoMigrationAfterOneThatFails(t *testing.T) {
	p := newProject(t, 3)
	ran := false
	after := migrate.Migration{
		To:    3,
		Reads: []migrate.Part{migrate.Log},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			ran = true
			return migrate.Change{Write: in, Did: "ran"}, nil
		},
	}
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{failing(2, "no"), after}}

	if _, err := m.Migrate(t.Context(), p); err == nil {
		t.Fatal("Migrate() with a failing migration = nil, want its error")
	}

	if ran {
		t.Error("the migration after the one that failed ran")
	}
}

func TestMigrateLeavesARecordOfTheFormatThisLedgerWrites(t *testing.T) {
	p := newProject(t, 1)
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{failing(2, "never run")}}

	r, err := m.Migrate(t.Context(), p)

	if want := (migrate.Report{From: 1, To: 1}); err != nil || !reflect.DeepEqual(r, want) {
		t.Errorf("Migrate() of a record of format 1 = %+v, %v; want %+v", r, err, want)
	}
	if after := snapshot(t, p.Root); !maps.Equal(after, before) {
		t.Errorf("Migrate() with nothing to migrate changed the files\n%q\nwant\n%q", after, before)
	}
}

func TestMigrateRefusesARecordNewerThanThisLedgerBeforeASettingItDoesNotKnow(t *testing.T) {
	p := newProject(t, 2)
	write(t, p.Root, settings.File, "format = 3\nowner = \"Lee\"\nlenses = [\"a setting only format 3 knows\"]\n")
	before := snapshot(t, p.Root)
	m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{renameIn(2, `"one"`, `"two"`)}}

	_, err := m.Migrate(t.Context(), p)

	want := ".ledger.toml: the record is format 3, newer than this Ledger, which knows format 2 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it"
	if fix := fixOf(err); err == nil || err.Error() != want || fix != "upgrade Ledger" {
		t.Errorf("Migrate() error = %v, fix %q; want %q, fix %q", err, fix, want, "upgrade Ledger")
	}
	if after := snapshot(t, p.Root); !maps.Equal(after, before) {
		t.Errorf("Migrate() of a newer record changed the files\n%q\nwant\n%q", after, before)
	}
}

func TestMigrateReadsTheFormatUnderTheLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t, 2)
		held, release := make(chan struct{}), make(chan struct{})
		go func() {
			_ = p.Log().Hold(t.Context(), func() error {
				close(held)
				<-release
				write(t, p.Root, logFile, decision("D1", "two"))
				write(t, p.Root, settings.File, "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
				return nil
			})
		}()
		<-held
		go func() {
			synctest.Wait()
			close(release)
		}()
		m := migrate.Migrator{Git: newStager(), Migrations: []migrate.Migration{renameIn(2, `"one"`, `"two"`)}}

		r, err := m.Migrate(t.Context(), p)

		if want := (migrate.Report{From: 2, To: 2}); err != nil || !reflect.DeepEqual(r, want) {
			t.Errorf("Migrate() after another migrated the record = %+v, %v; want %+v", r, err, want)
		}
	})
}

func TestEachShippedMigrationSaysWhatItsFormatBrings(t *testing.T) {
	for _, m := range migrate.Migrations() {
		if m.Brings == "" {
			t.Errorf("the migration to format %d says nothing of what the format brings", m.To)
		}
	}
}

func TestTheShippedMigrationsReachTheFormatThisLedgerWrites(t *testing.T) {
	var formats []int
	for _, m := range migrate.Migrations() {
		formats = append(formats, m.To)
	}
	var want []int
	for f := 2; f <= record.Format; f++ {
		want = append(want, f)
	}

	if !slices.Equal(formats, want) {
		t.Errorf("Migrations() move the record to formats %v, want one to each format after the first up to %d, in order: %v", formats, record.Format, want)
	}
}

// fakeRepo is git finding the checkout.
type fakeRepo struct{ checkout git.Checkout }

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, nil }

func (fakeRepo) Holds(context.Context, string, string) (bool, error) { return false, nil }

func (fakeRepo) BranchHolding(context.Context, string) (string, bool, error) { return "", false, nil }

func write(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// snapshot is every file under root, by its path, with its text: the lock
// left out, as taking it creates it.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == ".git/ledger.lock" {
			return err
		}
		data, err := fs.ReadFile(os.DirFS(root), p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func fixOf(err error) string {
	if f, ok := errors.AsType[interface {
		error
		Fix() string
	}](err); ok {
		return f.Fix()
	}
	return ""
}

func remove(t *testing.T, root, name string) {
	t.Helper()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
		t.Fatal(err)
	}
}

// index is git's listing of the index under specs, literal pathspecs from
// the top, in the repository at root: each file there on disk, but those
// untracked.
func (s *stager) index(root string, specs []string) git.Result {
	var out strings.Builder
	for _, spec := range specs {
		f := strings.TrimPrefix(spec, ":(top,literal)")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err == nil && !slices.Contains(s.untracked, f) {
			fmt.Fprintf(&out, "100644 %s 0\t%s\x00", strings.Repeat("1", 40), f)
		}
	}
	return git.Result{Stdout: []byte(out.String())}
}

// stager is git as Migrate runs it: it answers git add and git rm as they
// answer where they stage, recording the arguments of each; lists the index
// as tracking each file asked for that is on disk, but those untracked; and
// lists the working tree as gittest does.
type stager struct {
	listing   *gittest.Runner
	untracked []string // from the repository's root
	mu        sync.Mutex
	staged    [][]string
}

func newStager() *stager { return &stager{listing: gittest.New()} }

// indexListing is the start of git's listing of the index.
const indexListing = "ls-files --stage --full-name -z --"

func (s *stager) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	if args := strings.Join(cmd.Args, " "); strings.HasPrefix(args, indexListing) {
		return s.index(cmd.Dir, strings.Fields(strings.TrimPrefix(args, indexListing))), nil
	}
	if cmd.Args[0] != "add" && cmd.Args[0] != "rm" {
		return s.listing.Run(ctx, cmd)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staged = append(s.staged, cmd.Args)
	return git.Result{}, nil
}

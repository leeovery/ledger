package cli_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
)

// retitle is the migration to format to that retitles each entry titled old
// as new.
func retitle(to int, old, new string) migrate.Migration {
	return migrate.Migration{
		To:     to,
		Brings: "entries titled " + new,
		Reads:  []migrate.Part{migrate.Log},
		Apply: func(in migrate.Texts) (migrate.Change, error) {
			log := ".ledger/record.jsonl"
			text := bytes.ReplaceAll(in[log], []byte(`"title":`+q(old)), []byte(`"title":`+q(new)))
			return migrate.Change{Write: migrate.Texts{log: text}, Did: "retitled " + old + " as " + new}, nil
		},
	}
}

// reread is migrate's last lines, once it moved the record on: that each
// branch made before the migration's commit migrates itself before it
// merges, then to reread the practice.
const reread = "then each branch made before this commit runs ledger migrate, and commits it, before it merges, so its lines merge as one\n" +
	"once the steps above are done, run ledger agent again and reread the practice before going on, because this session read it before the record moved on\n"

// staged is migrate's line naming the files it wrote or removed, the
// settings last, which it staged, to commit.
func staged(files string) string { return "staged " + files + "; next: commit them\n" }

// stages seeds l's git to stage the files a migration wrote, written, and
// those it took out, removed, each from the repository's root.
func (l *ledger) stages(written []string, removed ...string) {
	l.git.Stdout("add -- "+literal(written), "")
	if len(removed) > 0 {
		l.git.Stdout("rm --cached --quiet --ignore-unmatch -- "+literal(removed), "")
	}
}

// literal is paths as git is given them, from the repository's root,
// joined by spaces.
func literal(paths []string) string {
	specs := make([]string, len(paths))
	for i, p := range paths {
		specs[i] = ":(top,literal)" + p
	}
	return strings.Join(specs, " ")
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
	l.stages([]string{".ledger/record.jsonl", ".ledger.toml"})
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

func TestMigrateSaysWhatOfTheRecordGitIgnoresAmongItsSteps(t *testing.T) {
	l := olderRecord(t)
	ignoresTheFolder(l)

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	if want := "format 3 brings entries titled three\n" + folderIgnoredReport + staged(".ledger/record.jsonl and .ledger.toml") + reread; code != 0 || stderr != "" || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger migrate where git ignores .ledger/ = %d, stderr %q:\n%s\nwant it to end %q", code, stderr, stdout, want)
	}
}

func TestMigrateThatCantReadWhatGitIgnoresStillSucceeds(t *testing.T) {
	l := olderRecord(t)
	l.git.Exit(folderIgnored, 128)

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	const notice = "ledger: the record is migrated, but what of it git ignores can't be read: "
	if code != 0 || !strings.HasPrefix(stderr, notice) || !strings.HasSuffix(stdout, "format 3 brings entries titled three\n"+staged(".ledger/record.jsonl and .ledger.toml")+reread) {
		t.Errorf("ledger migrate, git check-ignore failing = %d, stdout %q, stderr %q; want 0, the steps, and a notice starting %q", code, stdout, stderr, notice)
	}
}

func TestMigrateJSONGivesWhatOfTheRecordGitIgnoresAsReports(t *testing.T) {
	l := olderRecord(t)
	ignoresTheFolder(l)

	_, stdout, _ := l.run(t.Context(), "", "migrate", "--json")

	report := strings.TrimSuffix(strings.TrimPrefix(folderIgnoredReport, "report: "), "\n")
	if want := `,"reports":[` + q(report) + "]}\n"; !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger migrate --json where git ignores .ledger/ = %s\nwant it to end %s", stdout, want)
	}
}

func TestMigrateThatCantStageSaysSoAndLeavesTheFilesToStage(t *testing.T) {
	l := olderRecord(t)
	l.git.Seed("add -- "+literal([]string{".ledger/record.jsonl", ".ledger.toml"}), git.Result{}, errors.New("index.lock exists"))

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	const notice = "ledger: the record is migrated, but git couldn't stage it: git add: index.lock exists\n"
	want := "format 3 brings entries titled three\nnext: stage and commit .ledger/record.jsonl and .ledger.toml\n" + reread
	if code != 0 || stderr != notice || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger migrate, git add failing = %d, stdout %q, stderr %q; want 0, ending %q, and %q", code, stdout, stderr, want, notice)
	}
	if got := read(t, l.root, ".ledger.toml"); got != "format = 3\nowner = \"Lee\"\npeople = [\"Dalia\"]\n" {
		t.Errorf(".ledger.toml reads %q, want the record migrated", got)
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
		{"as text", []string{"migrate"}, "nothing to migrate: the record is format 9, the format this Ledger writes\n"},
		{"as JSON", []string{"migrate", "--json"}, `{"from":9,"to":9,"applied":[]}` + "\n"},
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

// A worksheet of format 9's migration left at format 9, as a teammate's is
// once a pull brings the migration in, is named to delete, and left alone.
func TestMigrateAtFormat9SaysItsWorksheetIsLeftOver(t *testing.T) {
	const report = ".ledger/migrate-9.toml: is left over from format 9's one-off migration, which is done: delete it"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"as text", []string{"migrate"}, "nothing to migrate: the record is format 9, the format this Ledger writes\nreport: " + report + "\n"},
		{"as JSON", []string{"migrate", "--json"}, `{"from":9,"to":9,"applied":[],"reports":["` + report + `"]}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "migrate-9.toml"), "# written while the record waited\n")

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

// formatOne is a project of format 1, with page_limit set and a plan.md,
// whose Ledger ships its own migrations and writes format 2.
func formatOne(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\npage_limit = 3000\n")
	write(t, filepath.Join(l.root, ".ledger", "plan.md"), "# Plan\n\n## Where we are\n")
	l.writes = 2
	l.stages([]string{".ledger/now.md", ".ledger.toml"}, ".ledger/plan.md")
	l.git.Stdout("ls-files --stage --full-name -z -- :(top,literal).ledger/plan.md", "100644 "+strings.Repeat("1", 40)+" 0\t.ledger/plan.md\x00")
	return l
}

func TestMigrateMovesAFormat1RecordToFormat2(t *testing.T) {
	l := formatOne(t)

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "format 2: renamed .ledger/plan.md to .ledger/now.md, and moved page_limit into page_limits, as the limit of .ledger/product.md; " +
		"next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md\n" +
		"migrated the record from format 1 to format 2\n" +
		"format 2 brings pages with one job each and a limit of their own: now.md holds what's in flight, one line per thread, and page_limits in .ledger.toml sets each page's limit\n" +
		staged(".ledger/now.md, .ledger/plan.md and .ledger.toml") +
		reread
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

func TestAFormat2RecordIsRefusedAKeepAndMigratesToFormat3RewritingNothing(t *testing.T) {
	l := newLedger(t)
	l.add(dec(), dec(), dec("relies_on", `["D1"]`), dec("replaces", `["D1"]`, "reason", q("changed-mind")))
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 2\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	l.writes = 3
	l.stages([]string{".ledger.toml"})
	l.git.Stdout(personRead, "global\tLee\n")
	keep := entry("keep", "by", q("Lee"), "said", saidLine, "id", q("D3"), "relies_on", `["D4"]`)
	log := read(t, l.root, ".ledger/record.jsonl")

	code, _, stderr := l.run(t.Context(), keep, "add")

	refused := "ledger: .ledger.toml: the record is format 2, older than this Ledger, which writes format 3, so it neither reads nor writes it until it's migrated\n" +
		migrateFix
	if code != 1 || stderr != refused || read(t, l.root, ".ledger/record.jsonl") != log {
		t.Fatalf("ledger add of a keep at format 2 = %d, stderr %q; want 1, %q, and the log as it was", code, stderr, refused)
	}

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	migrated := "format 3: nothing to rewrite\n" +
		"migrated the record from format 2 to format 3\n" +
		"format 3 brings the keep entry: where an entry the summary names as affected still holds, a keep names what it rests on now, and the summary stops naming it\n" +
		staged(".ledger.toml") +
		reread
	if code != 0 || stdout != migrated || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, migrated)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != log {
		t.Errorf("ledger migrate rewrote the log to %q, want it as it was", got)
	}
}

func TestAFormat3RecordIsRefusedAWithdrawAndMigratesToFormat4RewritingNothing(t *testing.T) {
	l := newLedger(t)
	l.add(dec())
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 3\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	l.writes = 4
	l.stages([]string{".ledger.toml"})
	l.git.Stdout(personRead, "global\tLee\n")
	withdraw := entry("withdraw", "by", q("Lee"), "said", saidLine, "id", q("D1"), "why", q("Recorded before it was settled."))
	log := read(t, l.root, ".ledger/record.jsonl")

	code, _, stderr := l.run(t.Context(), withdraw, "add")

	refused := "ledger: .ledger.toml: the record is format 3, older than this Ledger, which writes format 4, so it neither reads nor writes it until it's migrated\n" +
		migrateFix
	if code != 1 || stderr != refused || read(t, l.root, ".ledger/record.jsonl") != log {
		t.Fatalf("ledger add of a withdraw at format 3 = %d, stderr %q; want 1, %q, and the log as it was", code, stderr, refused)
	}

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	migrated := "format 4: nothing to rewrite\n" +
		"migrated the record from format 3 to format 4\n" +
		"format 4 brings the withdraw entry: an entry recorded too soon, or saying what wasn't said, leaves force with nothing in its place, " +
		"and a question it answered opens again\n" +
		staged(".ledger.toml") +
		reread
	if code != 0 || stdout != migrated || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, migrated)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != log {
		t.Errorf("ledger migrate rewrote the log to %q, want it as it was", got)
	}
}

func TestMigrateMovesAFormat4RecordToFormat5RewritingNothing(t *testing.T) {
	l := newLedger(t)
	l.add(dec())
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 4\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	log := read(t, l.root, ".ledger/record.jsonl")
	l.writes = 5
	l.stages([]string{".ledger.toml"})

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	migrated := "format 5: nothing to rewrite\n" +
		"migrated the record from format 4 to format 5\n" +
		"format 5 brings the encrypt setting: a project may keep its record encrypted in git, each line on its own, " +
		"and plain on disk on every machine with a key\n" +
		staged(".ledger.toml") +
		reread
	if code != 0 || stdout != migrated || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, migrated)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != log {
		t.Errorf("ledger migrate rewrote the log to %q, want it as it was", got)
	}
}

func TestMigrateMovesAFormat5RecordToFormat6WritingTheUnionLinesAlone(t *testing.T) {
	l := newLedger(t)
	l.add(dec())
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 5\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	log := read(t, l.root, ".ledger/record.jsonl")
	l.writes = 6
	l.stages([]string{".ledger/.gitattributes", ".ledger.toml"})

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	migrated := "format 6: wrote the union lines into .ledger/.gitattributes\n" +
		"migrated the record from format 5 to format 6\n" +
		"format 6 brings random ids, such as D7k2mx, so branches rarely clash, and Ledger refuses a clash; and the log and session files merged by git's union rule, " +
		"with nothing renumbered\n" +
		staged(".ledger/.gitattributes and .ledger.toml") +
		reread
	if code != 0 || stdout != migrated || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, migrated)
	}
	if got, want := read(t, l.root, ".ledger/.gitattributes"), "record.jsonl merge=union\nsessions/** merge=union\n"; got != want {
		t.Errorf(".ledger/.gitattributes after ledger migrate reads %q, want %q", got, want)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != log {
		t.Errorf("ledger migrate rewrote the log to %q, want it as it was: numbered ids stay valid", got)
	}
}

// TestALedgerOlderThanFormat6RefusesARecordAtFormat6AsNewer is the Ledger
// before random ids reading a record that may hold them: it says to
// upgrade, rather than refuse an id it can't read.
func TestALedgerOlderThanFormat6RefusesARecordAtFormat6AsNewer(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 6\nowner = \"Lee\"\n")
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), line("D7k2mx"))
	l.writes = 5

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: .ledger.toml: the record is format 6, newer than this Ledger, which knows format 5 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\n" +
		"fix: upgrade Ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger list by a format 5 Ledger of a format 6 record = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

// TestALedgerOlderThanFormat5RefusesAnEncryptedRecordAsNewer is a Ledger
// that writes format 4 reading the settings of a record encrypted at format
// 5: it says to upgrade, before it reads encrypt.
func TestALedgerOlderThanFormat5RefusesAnEncryptedRecordAsNewer(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 5\nencrypt = true\nowner = \"Lee\"\n")
	l.writes = 4

	code, stdout, stderr := l.run(t.Context(), "", "list")

	want := "ledger: .ledger.toml: the record is format 5, newer than this Ledger, which knows format 4 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\n" +
		"fix: upgrade Ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger list by a format 4 Ledger of an encrypted format 5 record = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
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
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 10\n")

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "ledger: .ledger.toml: the record is format 10, newer than this Ledger, which knows format 9 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\n" +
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

// migrateFix is the fix a writer gives for a record at an older format, as
// Execute shows it.
const migrateFix = "fix: run ledger migrate now, do the steps it prints, and commit, then run this command again\n"

// olderRefused is how a command that reads or writes the record refuses
// one at format 9, to a Ledger that writes format 10, as Execute shows it.
const olderRefused = "ledger: .ledger.toml: the record is format 9, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated\n" +
	migrateFix

func TestAWriterRefusesAnOlderRecordSayingToMigrateNow(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(t *testing.T) *ledger
		stdin string
		args  []string
	}{
		{"add", newLedger, dec(), []string{"add"}},
		{"encrypt on", newLedger, "", []string{"encrypt", "on"}},
		{"encrypt off", encryptedAndSetUp, "", []string{"encrypt", "off"}},
		{"access add", encryptedAndSetUp, "", []string{"access", "add", "dalia", "age1pq1x"}},
		{"access remove", encryptedAndSetUp, "", []string{"access", "remove", "lee"}},
		{"access rotate", encryptedAndSetUp, "", []string{"access", "rotate"}},
		{"join, kept plain", unseatedLedger, "", []string{"join", "--name", "Sam"}},
		{"join, encrypted and open here", unseatedAndEncrypted, "", []string{"join", "--name", "Sam"}},
		{"contact add", newLedger, "", []string{"contact", "add", "the accountant"}},
		{"leave", newLedger, "", []string{"leave", "Dalia"}},
		{"service add", encryptedAndSetUp, "", []string{"service", "add", "GitHub checks", "age1pq1x"}},
		{"service remove", newLedger, "", []string{"service", "remove", "GitHub checks"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.setUp(t)
			l.writes = 10
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			if code != 1 || stdout != "" || stderr != olderRefused {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, olderRefused)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger %q of an older record changed the files", tt.args)
			}
		})
	}
}

// unseatedLedger is a plain project on a machine with no person.
func unseatedLedger(t *testing.T) *ledger {
	t.Helper()
	return newLedger(t).unseated()
}

// unseatedAndEncrypted is encryptedAndSetUp on a machine with no person,
// the record open on it.
func unseatedAndEncrypted(t *testing.T) *ledger {
	t.Helper()
	return encryptedAndSetUp(t).unseated()
}

// encryptedAndSetUp is an encrypted ledger on a machine with Ledger's
// filter set up, whose index holds nothing of the record.
func encryptedAndSetUp(t *testing.T) *ledger {
	t.Helper()
	l := encryptedLedger(t)
	l.filterSetUp().Index(map[string]string{})
	return l
}

func TestAReaderRefusesAnOlderRecordSayingToMigrateNow(t *testing.T) {
	tests := []struct {
		setUp func(t *testing.T) *ledger
		args  []string
	}{
		{newLedger, []string{"show", "D1"}},
		{newLedger, []string{"overview"}},
		{newLedger, []string{"area", "ipad"}},
		{newLedger, []string{"list"}},
		{newLedger, []string{"affected"}},
		{newLedger, []string{"search", "globe"}},
		{newLedger, []string{"refs", sessionPath}},
		{newLedger, []string{"agent", "close"}},
		{newLedger, []string{"agent", "spec"}},
		{encryptedAndSetUp, []string{"access", "list"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l := tt.setUp(t)
			l.writes = 10

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 1 || stdout != "" || stderr != olderRefused {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, olderRefused)
			}
		})
	}
}

func TestACommandThatDoesntReadTheRecordGoesOnAtAnOlderFormat(t *testing.T) {
	// A refusal to store a plain line says the migration waits, as the
	// filter's own test pins, so the filter checks a line out here.
	filtering := func(*ledger) string {
		return packets("git-filter-client", "version=2") + packets("capability=clean", "capability=smudge") +
			packets("command=smudge", "pathname=.ledger/now.md") + packets("a plain line")
	}
	none := func(*ledger) string { return "" }
	tests := []struct {
		args    []string
		arrange func(l *ledger) (stdin string)
	}{
		{[]string{"setup"}, none},
		{[]string{"key", "list"}, none},
		{[]string{"filter"}, filtering},
		{[]string{"help"}, none},
		{[]string{"show", "--help"}, none},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l := newLedger(t)
			stdin := tt.arrange(l)
			wantCode, wantStdout, wantStderr := l.run(t.Context(), stdin, tt.args...)
			l.writes = 10

			code, stdout, stderr := l.run(t.Context(), stdin, tt.args...)

			if code != wantCode || stdout != wantStdout || stderr != wantStderr {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q; want it as at the format this Ledger writes: %d, %q and %q",
					tt.args, code, stdout, stderr, wantCode, wantStdout, wantStderr)
			}
		})
	}
}

func TestAReaderGivenJSONRefusesAnOlderRecordInItsDocument(t *testing.T) {
	const want = `{"error":{"kind":"failed","message":".ledger.toml: the record is format 9, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated",` +
		`"fix":"run ledger migrate now, do the steps it prints, and commit, then run this command again"}}` + "\n"
	for _, args := range [][]string{{"show", "D1", "--json"}, {"overview", "--json"}, {"list", "--json"}, {"area", "ipad", "--json"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := newLedger(t)
			l.writes = 10

			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 1 || stdout != want || stderr != "" {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q; want 1, %q and nothing", args, code, stdout, stderr, want)
			}
		})
	}
}

// olderChecked is what a check, or a git hook, finds of the working tree or
// the index while the record is format 9, to a Ledger that writes format 10.
const olderChecked = ".ledger.toml: the record is format 9, older than this Ledger, which writes format 10: run ledger migrate now, do the steps it prints, and commit\n"

func TestACheckOfAnOlderRecordFindsOnlyThatItWaitsOnItsMigration(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"check"}, olderChecked},
		{[]string{"check", "--staged"}, olderChecked},
		{[]string{"check", "--json"}, `{"problems":[{"file":".ledger.toml","message":"the record is format 9, older than this Ledger, which writes format 10: run ledger migrate now, do the steps it prints, and commit"}],"reports":[]}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			l := newLedger(t)
			// A page citing what doesn't exist, which the check would
			// otherwise refuse.
			write(t, filepath.Join(l.root, ".ledger", "product.md"), "- A point (D8).\n")
			l.git.Index(map[string]string{".ledger.toml": read(t, l.root, ".ledger.toml"), peopleFile: thePeople, ".ledger/record.jsonl": "", ".ledger/product.md": "- A point (D8).\n"})
			l.writes = 10

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 1 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q; want 1, %q alone, and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

// writingFormat10 is l as a Ledger that writes format 10, its migration to 10
// changing nothing.
func writingFormat10(l *ledger) {
	l.writes = 10
	l.migrator.Migrations = append(migrate.Migrations(), migrate.Migration{
		To:     10,
		Brings: "nothing new",
		Apply:  func(migrate.Texts) (migrate.Change, error) { return migrate.Change{}, nil },
	})
}

func TestACheckOfACommitAtAnOlderFormatReadsItThroughTheMigrations(t *testing.T) {
	for _, commit := range []string{"good", "bad"} {
		t.Run(commit, func(t *testing.T) {
			l, good, bad := pushed(t)
			id := map[string]string{"good": good, "bad": bad}[commit]
			wantCode, wantStdout, wantStderr := l.run(t.Context(), "", "check", "--commit", id)
			writingFormat10(l)

			code, stdout, stderr := l.run(t.Context(), "", "check", "--commit", id)

			if code != wantCode || stdout != wantStdout || stderr != wantStderr {
				t.Errorf("ledger check --commit of a format 9 commit, by a Ledger writing format 10 = %d, stdout %q, stderr %q; want it judged as at format 10: %d, %q and %q",
					code, stdout, stderr, wantCode, wantStdout, wantStderr)
			}
		})
	}
}

func TestACheckOfACommitThatCantBeMigratedSaysWhy(t *testing.T) {
	l, good, _ := pushed(t)
	l.writes = 10

	code, stdout, stderr := l.run(t.Context(), "", "check", "--commit", good)

	want := "ledger: read commit " + good + " as format 10: this Ledger writes format 10 but has no migration to format 10, so it can't move the record from format 9\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger check --commit of a format 9 commit, with no migration to format 10 = %d, stdout %q, stderr %q; want 1, nothing, and %q", code, stdout, stderr, want)
	}
}

func TestTheSummaryOfAnOlderRecordSaysOnlyToMigrate(t *testing.T) {
	for _, args := range [][]string{{"agent"}, {"hook", "session-start"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := newLedger(t)
			l.writes = 10

			code, stdout, stderr := l.run(t.Context(), "", args...)

			want := "# Where the record stands\n" +
				".ledger.toml: the record is format 9, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated\n" +
				"fix: run ledger migrate now, do the steps it prints, and commit, then run ledger agent again and reread the practice\n\n# How to keep the record\n"
			if code != 0 || !strings.HasPrefix(stdout, want) || stderr != "" {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q; want 0, opening %q, then the practice, and nothing", args, code, stdout, stderr, want)
			}
		})
	}
}

func TestHookSessionStartSaysWhenTheRecordIsNewerThenGivesThePractice(t *testing.T) {
	tests := []struct {
		name     string
		settings string
	}{
		{"its settings all ones this Ledger knows", "format = 10\n"},
		{"a setting only a newer Ledger knows", "format = 10\nlenses = [\"x\"]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger.toml"), tt.settings)

			code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

			want := "# Where the record stands\n.ledger.toml: the record is format 10, newer than this Ledger, which knows format 9 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it\nfix: upgrade Ledger\n\n# How to keep the record\n"
			if code != 0 || !strings.HasPrefix(stdout, want) || !strings.Contains(stdout, "Don't ask the person at the keyboard first") || stderr != "" {
				t.Errorf("ledger hook session-start = %d, stdout %q, stderr %q; want 0, opening %q, the practice worded for the person at the keyboard", code, stdout, stderr, want)
			}
		})
	}
}

// codeEvidence is a finding on line 1 of the log naming code as evidence,
// as a record before format 9 may.
const codeEvidence = `{"type":"finding","id":"F1","date":"2026-12-01","by":"` + lee + `","said":` + saidLine +
	`,"area":"ipad","text":"Read.","known":"read","evidence":["../main.go"]}` + "\n"

// waitsOnItsWorksheet is a project whose record is format 8, holding a
// finding naming code as evidence, which format 9's migration asks of.
func waitsOnItsWorksheet(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 8\n")
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), codeEvidence)
	l.git.Stdout("rev-parse --path-format=absolute --git-path info/exclude", filepath.Join(t.TempDir(), "exclude")+"\n")
	return l
}

// movedSheet is a worksheet written before a pull moved codeEvidence's
// line from line 2 to line 1, its item not yet filled in.
func movedSheet() string {
	print := sha256.Sum256([]byte(strings.TrimSuffix(codeEvidence, "\n")))
	return "[[evidence]]\nline = 2\nentry = \"F1\"\nfingerprint = \"" + hex.EncodeToString(print[:8]) + "\"\npath = \"../main.go\"\nkind = \"\"\ncommits = []\n"
}

// unheldSheet is a worksheet answering codeEvidence's item with a commit the
// repository doesn't hold, which leaves it to fill in, saying why.
func unheldSheet() string {
	print := sha256.Sum256([]byte(strings.TrimSuffix(codeEvidence, "\n")))
	return "[[evidence]]\nline = 1\nentry = \"F1\"\nfingerprint = \"" + hex.EncodeToString(print[:8]) + "\"\npath = \"../main.go\"\nkind = \"code\"\ncommits = [\"5555555\"]\n"
}

// readAt is the commit the code codeEvidence names was read at.
const readAt = "4444444444444444444444444444444444444444"

func TestMigrateNamesWhatFormat9sWorksheetLeavesToFillIn(t *testing.T) {
	tests := []struct {
		golden string
		sheet  string // the worksheet before, where there is one
		args   []string
	}{
		{"migrate-waits", "", []string{"migrate"}},
		{"migrate-waits.json", "", []string{"migrate", "--json"}},
		{"migrate-waits-added", "# written before the log gained its line\n", []string{"migrate"}},
		{"migrate-waits-moved", movedSheet(), []string{"migrate"}},
		{"migrate-waits-moved.json", movedSheet(), []string{"migrate", "--json"}},
		{"migrate-waits-unheld", unheldSheet(), []string{"migrate"}},
		{"migrate-waits-unheld.json", unheldSheet(), []string{"migrate", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l := waitsOnItsWorksheet(t)
			if tt.sheet != "" {
				write(t, filepath.Join(l.root, ".ledger", "migrate-9.toml"), tt.sheet)
			}

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 0 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
			if got := read(t, l.root, ".ledger.toml"); got != "format = 8\n" {
				t.Errorf(".ledger.toml reads %q, want the record left at format 8", got)
			}
		})
	}
}

// A note answered with a commit the repository doesn't hold is left, its
// line naming the note once, as its entry does, then why.
func TestMigrateNamesANoteAnsweredWithACommitItCantTakeOnce(t *testing.T) {
	l := newLedger(t)
	note := `{"type":"note","id":"D1","date":"2026-12-01","by":"` + lee + `","said":` + saidLine + `,"text":"Built."}`
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 8\n")
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), `{"type":"decision","id":"D1","date":"2026-12-01","by":"`+lee+`","said":`+saidLine+
		`,"area":"ipad","title":"Keys","text":"Keys are read."}`+"\n"+note+"\n")
	l.git.Stdout("rev-parse --path-format=absolute --git-path info/exclude", filepath.Join(t.TempDir(), "exclude")+"\n")
	print := sha256.Sum256([]byte(note))
	write(t, filepath.Join(l.root, ".ledger", "migrate-9.toml"), "[[note]]\nline = 2\nentry = \"note on D1\"\nfingerprint = \""+hex.EncodeToString(print[:8])+
		"\"\ncommits = [\"5555555\"]\nnone = false\n")

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "left: .ledger/record.jsonl:2, note on D1: names commit 5555555, which this repository doesn't hold: give one by its hash, long enough to name only it\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
		t.Errorf("ledger migrate = %d, stdout %q, stderr %q; want 0, saying %q", code, stdout, stderr, want)
	}
}

func TestMigrateAcrossFormat9SaysItsRewriteIsAOneOff(t *testing.T) {
	tests := []struct {
		golden string
		answer string
		args   []string
	}{
		{"migrate-across-9", `kind = "code"` + "\ncommits = [\"" + readAt + "\"]", []string{"migrate"}},
		{"migrate-across-9.json", `kind = "code"` + "\ncommits = [\"" + readAt + "\"]", []string{"migrate", "--json"}},
		{"migrate-across-9-none", `kind = "artefact"` + "\ncommits = []", []string{"migrate"}},
		{"migrate-across-9-none.json", `kind = "artefact"` + "\ncommits = []", []string{"migrate", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l := waitsOnItsWorksheet(t)
			l.git.Tree(readAt, map[string]string{"main.go": "package main\n"})
			print := sha256.Sum256([]byte(strings.TrimSuffix(codeEvidence, "\n")))
			write(t, filepath.Join(l.root, ".ledger", "migrate-9.toml"), "[[evidence]]\nline = 1\nentry = \"F1\"\nfingerprint = \""+hex.EncodeToString(print[:8])+
				"\"\npath = \"../main.go\"\n"+tt.answer+"\n")
			written := []string{".ledger.toml"}
			if strings.HasPrefix(tt.answer, `kind = "code"`) {
				written = []string{".ledger/record.jsonl", ".ledger.toml"}
			}
			l.stages(written, ".ledger/migrate-9.toml")

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 0 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

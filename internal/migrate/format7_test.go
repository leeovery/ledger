package migrate_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// brings7 is what format 7 brings, as migrate says it.
const brings7 = "people by id, their names as labels, with no owner: anyone may change anyone's decision, Claude saying whose it was, " +
	"and each of Claude's calls waits on the person whose session made it; contacts, outside Ledger, whom a question asks, or whose word an entry records; " +
	"and a session file for each person each day, at sessions/<year>/<month>/<day>-<person id>.md, a said naming its heading, and specs named in specs by name"

// The ids the migration makes from the names of the format 6 record below:
// Lee, its owner, a person; Dalia and counsel, its people, and Sam, since
// taken out of them, contacts.
const (
	lee     = "p938es"
	dalia   = "c8a8e2"
	counsel = "c9zeuw"
	sam     = "c8nbdy"
)

// format6Log is a format 6 log naming its owner, the people beyond them,
// Claude, and Sam, since taken out of the people: F1's line in an order of
// its own, which the rewrite puts in the line's order. Its entries were said in its session
// files of 30 Nov and 1 Dec, by their paths, and in a frozen file, and name
// specs by their paths in evidence, live and built, however written, and a
// session file whole.
var format6Log = strings.Join([]string{
	`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"sessions/2026-11-30.md#keys","area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D2","date":"2026-12-01","by":"Claude","said":"sessions/2026-12-01.md#keys","area":"ipad","title":"t","text":"x","agreed":["Lee"],` +
		`"evidence":["specs/keys.md","../src/keys.go","specs/built/first.md","./specs/keys.md","sessions/2026-11-30.md","../.ledger/specs/keys.md"],"cites":["sessions/2026-11-30.md#keys","history/old.md#a"]}`,
	`{"type":"question","id":"Q1","date":"2026-12-01","by":"Claude","said":"history/old.md#a","area":"ipad","text":"q"}`,
	`{"type":"question","id":"Q2","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#keys","area":"ipad","for":"counsel","text":"q"}`,
	`{"type":"decision","id":"D3","date":"2026-12-01","by":"Dalia","said":"sessions/2026-12-01.md#keys","area":"ipad","title":"t","text":"x","agreed":["Lee"]}`,
	`{"type":"decision","id":"D4","date":"2026-12-01","by":"Claude","said":"sessions/2026-12-01.md#keys","area":"ipad","title":"t","text":"x"}`,
	`{"type":"agree","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#keys","ids":["D3"]}`,
	`{"type":"agree","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#keys","ids":["D3","D4"]}`,
	`{"type":"note","id":"Q2","date":"2026-12-02","by":"counsel","said":"sessions/2026-12-01.md#keys","text":"n"}`,
	`{"type":"assign","date":"2026-12-02","by":"Lee","said":"sessions/2026-12-01.md#keys","ids":["Q1"],"for":"Dalia"}`,
	`{"type":"question","id":"Q3","date":"2026-12-02","by":"Dalia","said":"sessions/2026-12-01.md#keys","area":"ipad","for":"Claude","text":"q"}`,
	``,
	`{"by":"Sam","type":"finding","id":"F1","date":"2026-12-02","said":"history/old.md#a","area":"ipad","text":"f","known":"read"}`,
	`{"type":"retag","date":"2026-12-02","by":"Lee","ids":["F1"],"area":"keys","why":"w"}`,
}, "\n") + "\n"

// at30Nov and at1Dec are the sections of the owner's session files that
// format6Log names by their paths, as the migration names them.
const (
	at30Nov = `{"day":"2026-11-30","person":"` + lee + `","heading":"keys"}`
	at1Dec  = `{"day":"2026-12-01","person":"` + lee + `","heading":"keys"}`
)

// format7Log is format6Log migrated.
var format7Log = strings.Join([]string{
	`{"type":"decision","id":"D1","date":"2026-12-01","by":"` + lee + `","said":` + at30Nov + `,"area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D2","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":` + at1Dec + `,"area":"ipad","title":"t","text":"x",` +
		`"evidence":["../src/keys.go","sessions/2026/11/30-` + lee + `.md"],"specs":["keys","first"],"agreed":["` + lee + `"],"cites":[` + at30Nov + `,"history/old.md#a"]}`,
	`{"type":"question","id":"Q1","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":"history/old.md#a","area":"ipad","for":"` + lee + `","text":"q"}`,
	`{"type":"question","id":"Q2","date":"2026-12-01","by":"` + lee + `","said":` + at1Dec + `,"area":"ipad","for":"` + lee + `","ask":"` + counsel + `","text":"q"}`,
	`{"type":"decision","id":"D3","date":"2026-12-01","by":"` + lee + `","from":"` + dalia + `","said":` + at1Dec + `,"area":"ipad","title":"t","text":"x"}`,
	`{"type":"decision","id":"D4","date":"2026-12-01","by":"Claude","with":"` + lee + `","said":` + at1Dec + `,"area":"ipad","title":"t","text":"x"}`,
	`{"type":"agree","date":"2026-12-02","by":"` + lee + `","said":` + at1Dec + `,"ids":["D4"]}`,
	`{"type":"note","id":"Q2","date":"2026-12-02","by":"` + lee + `","from":"` + counsel + `","said":` + at1Dec + `,"text":"n"}`,
	`{"type":"assign","date":"2026-12-02","by":"` + lee + `","said":` + at1Dec + `,"ids":["Q1"],"for":"` + lee + `","ask":"` + dalia + `"}`,
	`{"type":"question","id":"Q3","date":"2026-12-02","by":"` + lee + `","from":"` + dalia + `","said":` + at1Dec + `,"area":"ipad","for":"Claude","text":"q"}`,
	``,
	`{"type":"finding","id":"F1","date":"2026-12-02","by":"` + lee + `","from":"` + sam + `","said":"history/old.md#a","area":"ipad","text":"f","known":"read"}`,
	`{"type":"retag","date":"2026-12-02","by":"` + lee + `","area":"keys","ids":["F1"],"why":"w"}`,
}, "\n") + "\n"

const settings6 = "format = 6\nowner = \"Lee\"\npeople = [\"Dalia\", \"counsel\"]\nfrozen = [\".ledger/history/\"]\n"

// settings7 are settings6 migrated, and people7 the people file it writes.
const (
	settings7 = "format = 7\nfrozen = [\".ledger/history/\"]\n"
	people7   = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n]\n\n" +
		"contacts = [\n  { id = \"" + dalia + "\", name = \"Dalia\" },\n\n  { id = \"" + counsel + "\", name = \"counsel\" },\n\n" +
		"  { id = \"" + sam + "\", name = \"Sam\" },\n\n]\n"
)

// The record's attributes before the migration, a line of the project's own
// among them, and after it.
const (
	attributes6 = "record.jsonl merge=union\nsessions/** merge=union\n*.md diff=markdown\n"
	attributes7 = attributes6 + "people.toml merge=union\n"
)

// The session files of the format 6 record below, the owner's, before and
// after the migration, and files beside them that are none: a note, a file
// named for a day that is none, and a dotfile, which is no file of the
// record.
const (
	session30Nov    = ".ledger/sessions/2026-11-30.md"
	session1Dec     = ".ledger/sessions/2026-12-01.md"
	moved30Nov      = ".ledger/sessions/2026/11/30-" + lee + ".md"
	moved1Dec       = ".ledger/sessions/2026/12/01-" + lee + ".md"
	sessionNotes    = ".ledger/sessions/notes.md"
	sessionNoDay    = ".ledger/sessions/2026-13-01.md"
	sessionDotfile  = ".ledger/sessions/.DS_Store"
	sessionText30   = "# 30 Nov 2026\n\n## Keys\n"
	sessionText1Dec = "# 1 Dec 2026\n\n## Keys\n"
)

// format6 is a format 6 project holding format6Log, its session files of 30
// Nov and 1 Dec, a frozen file, its specs, and the owner's access file, for
// a Ledger that writes format 7.
func format6(t *testing.T) project.Project {
	t.Helper()
	p := newProject(t, 7)
	write(t, p.Root, settings.File, settings6)
	write(t, p.Root, logFile, format6Log)
	write(t, p.Root, attributesFile, attributes6)
	write(t, p.Root, ".ledger/access/LEE", "recipient: age1pq1x\n")
	write(t, p.Root, session30Nov, sessionText30)
	write(t, p.Root, session1Dec, sessionText1Dec)
	write(t, p.Root, sessionNotes, "# Notes\n")
	write(t, p.Root, sessionNoDay, "# No day\n")
	write(t, p.Root, sessionDotfile, "finder\n")
	write(t, p.Root, ".ledger/history/old.md", "# Old\n\n## A\n")
	write(t, p.Root, ".ledger/specs/keys.md", "# Keys\n")
	write(t, p.Root, ".ledger/specs/built/first.md", "# First\n")
	write(t, p.Root, "src/keys.go", "package keys\n")
	return p
}

const attributesFile = ".ledger/.gitattributes"

func TestMigrationToFormat7NamesThePeopleByID(t *testing.T) {
	p := format6(t)

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	did := "gave Lee the person's id " + lee + ", in .ledger/people.toml, and made each of the people beyond them, and each other name the log uses, a contact: Dalia " + dalia +
		", counsel " + counsel + " and Sam " + sam + "; renamed .ledger/access/LEE to .ledger/access/" + lee +
		"; moved 2 session files into .ledger/sessions/<year>/<month>/<day>-" + lee + ".md, as Lee's" +
		"; left each file under sessions/ that is no session file where it is: .ledger/sessions/2026-13-01.md and .ledger/sessions/notes.md; " +
		"only session files may lie there, so move each out of sessions/, with git mv where git tracks it" +
		"; rewrote 12 lines of the log to name the people by id, the sections of session files and the specs by name, " +
		"and the session files evidence names by the paths they moved to, and took out 1 line agreeing only decisions now their agreer's own"
	changed := []string{
		attributesFile, ".ledger/access/" + lee, settings.PeopleFile, logFile, moved30Nov, moved1Dec,
		".ledger/access/LEE", session30Nov, session1Dec, settings.File,
	}
	want := migrate.Report{From: 6, To: 7, Applied: []migrate.Applied{{To: 7, Did: did, Brings: brings7}}, Changed: changed}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v;\nwant %+v", r, err, want)
	}
	if got := read(t, p.Root, logFile); got != format7Log {
		t.Errorf("the log reads\n%s\nwant\n%s", got, format7Log)
	}
	for f, want := range map[string]string{settings.File: settings7, settings.PeopleFile: people7, attributesFile: attributes7, ".ledger/access/" + lee: "recipient: age1pq1x\n"} {
		if got := read(t, p.Root, f); got != want {
			t.Errorf("%s reads %q, want %q", f, got, want)
		}
	}
}

func TestMigrationToFormat7RenamesALiveSpecNamedAsABuiltSpecIsToTheFirstFreeName(t *testing.T) {
	p := format6(t)
	write(t, p.Root, ".ledger/specs/first.md", "# First, again\n")
	write(t, p.Root, ".ledger/specs/first-2.md", "# First, the second\n")
	write(t, p.Root, logFile, format6Log+
		`{"type":"finding","id":"F2","date":"2026-12-02","by":"Claude","said":"history/old.md#a","area":"ipad","text":"f","known":"read","evidence":["specs/first.md"]}`+"\n"+
		citingFirst+"\n")

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	const renamed = "; renamed .ledger/specs/first.md to .ledger/specs/first-3.md, as the built spec specs/built/first.md has its name, " +
		"and the record names a spec by its name, live or built; the entries whose evidence named it name it first-3, and each cites of a heading in it cites it there"
	if err != nil || len(r.Applied) != 1 || !strings.Contains(r.Applied[0].Did, renamed) {
		t.Fatalf("Migrate() = %+v, %v; want what it did to hold %q", r, err, renamed)
	}
	if got := read(t, p.Root, ".ledger/specs/first-3.md"); got != "# First, again\n" {
		t.Errorf("the live spec renamed reads %q, want what specs/first.md held", got)
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".ledger", "specs", "first.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("specs/first.md is still there once renamed: %v", err)
	}
	log := read(t, p.Root, logFile)
	if !strings.Contains(log, `"specs":["keys","first"]`) || !strings.Contains(log, `"specs":["first-3"]}`+"\n") {
		t.Errorf("the log reads\n%s\nwant D2 naming the built spec first, and F2 the live one, first-3", log)
	}
	if want := `"cites":["specs/first-3.md#plan","specs/built/first.md#plan"]}` + "\n"; !strings.HasSuffix(log, want) {
		t.Errorf("the log reads\n%s\nwant F3 to cite the live spec's heading at its new name, and the built one's as it was: %s", log, want)
	}
}

// citingFirst is a finding, F3, citing a heading of the live spec first,
// then the built one's of that name.
const citingFirst = `{"type":"finding","id":"F3","date":"2026-12-02","by":"Claude","said":"history/old.md#a","area":"ipad","text":"f","known":"read",` +
	`"cites":["specs/first.md#plan","specs/built/first.md#plan"]}`

func TestMigrationToFormat7MovesAnUntrackedLiveSpecItRenamesButStagesNeitherPath(t *testing.T) {
	p := format6(t)
	write(t, p.Root, ".ledger/specs/first.md", "# First, a draft\n")
	git := newStager()
	git.untracked = []string{".ledger/specs/first.md"}

	r, err := migrate.Migrator{Git: git, Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, p.Root, ".ledger/specs/first-2.md"); got != "# First, a draft\n" {
		t.Errorf("the draft renamed reads %q, want what specs/first.md held", got)
	}
	for _, f := range []string{".ledger/specs/first.md", ".ledger/specs/first-2.md"} {
		if slices.Contains(r.Changed, f) || slices.ContainsFunc(git.staged, func(args []string) bool { return slices.Contains(args, ":(top,literal)"+f) }) {
			t.Errorf("Migrate() staged %s, or named it as changed: %q, %q; want it left untracked, as git tracked the draft", f, git.staged, r.Changed)
		}
	}
}

func TestMigrationToFormat7NamesEachPageAndCLAUDEmdThatNamesSessionFilesByTheOldLayout(t *testing.T) {
	p := format6(t)
	write(t, p.Root, "CLAUDE.md", "# Project\n\n- `.ledger/sessions/<date>.md`: one file per day.\n")
	write(t, p.Root, ".claude/CLAUDE.md", "# Project\n\nNothing of sessions here.\n")
	write(t, p.Root, ".ledger/product.md", "# Product\n\n- Keys, as sessions/2026-11-30.md#keys says.\n")
	write(t, p.Root, ".ledger/now.md", "# Now\n\n- The keys, in sessions/2026/11/30-p938es.md.\n")
	write(t, p.Root, ".ledger/research/01-keys.md", "# Keys\n\nFrom sessions/2026-11-30.md.\n")

	r, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	const next = "; next, bring up to date each that names session files by the layout before format 7, as sessions/<date>.md: " +
		".ledger/product.md and CLAUDE.md; each now lies at sessions/<year>/<month>/<day>-<person id>.md, as sessions/2026/12/16-p4tq8n.md"
	if err != nil || len(r.Applied) != 1 || !strings.HasSuffix(r.Applied[0].Did, next) {
		t.Errorf("Migrate() = %+v, %v; want what it did to end %q", r, err, next)
	}
}

func TestMigrationToFormat7MovesTheOwnersAccessFileToTheirID(t *testing.T) {
	tests := []struct {
		name  string
		files []string // the files in .ledger/access, by name
		moved string   // the one moved to Lee's id; "" for none
	}{
		{"the only one, named for a key", []string{"laptop"}, "laptop"},
		{"the only one, a dotfile beside it", []string{".DS_Store", "laptop"}, "laptop"},
		{"one named by the owner's id already", []string{lee}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := format6(t)
			remove(t, p.Root, ".ledger/access/LEE")
			for _, f := range tt.files {
				write(t, p.Root, ".ledger/access/"+f, "recipient: age1pq1"+f+"\n")
			}

			if _, err := (migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
				t.Fatal(err)
			}

			for _, f := range tt.files {
				_, err := os.Stat(filepath.Join(p.Root, ".ledger", "access", f))
				if gone := err != nil; gone != (f == tt.moved) {
					t.Errorf("access/%s gone: %v, want %v", f, gone, f == tt.moved)
				}
			}
			if tt.moved != "" {
				if got := read(t, p.Root, ".ledger/access/"+lee); got != "recipient: age1pq1"+tt.moved+"\n" {
					t.Errorf("access/%s reads %q, want what access/%s held", lee, got, tt.moved)
				}
			}
		})
	}
}

func TestMigrationToFormat7RefusesEveryAccessFileButTheOwnersAndWritesNothing(t *testing.T) {
	const why = "the migration to format 7 failed: from format 7 each access file is named by its person's id, and Lee, the owner, " +
		"is the one person the migration names, whose access file is the only one, or the one named for them; "
	const then = "then run ledger migrate again, and commit it all together; once migrated, run ledger access rotate, " +
		"as the key each file taken out was for still opens the project key in use, and so each line sealed until it changes; " +
		"whoever should keep access joins with ledger join, which asks for it"
	tests := []struct {
		name    string
		files   []string // the files in .ledger/access, by name
		want    string
		wantFix string
	}{
		{
			name:    "others beside the one named for the owner",
			files:   []string{"desk", "lee", "sam"},
			want:    why + "it can't name .ledger/access/desk and .ledger/access/sam; nothing was written",
			wantFix: "take each out with git rm .ledger/access/desk .ledger/access/sam, " + then,
		},
		{
			name:    "a former person's beside the owner's id",
			files:   []string{"dalia", lee},
			want:    why + "it can't name .ledger/access/dalia; nothing was written",
			wantFix: "take each out with git rm .ledger/access/dalia, " + then,
		},
		{
			name:    "several, none named for the owner",
			files:   []string{"desk", "laptop"},
			want:    why + "none of .ledger/access/desk and .ledger/access/laptop is named for Lee, so which is theirs can't be told; nothing was written",
			wantFix: "where one is Lee's, rename it to .ledger/access/Lee with git mv, and take out each other with git rm; " + then,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := format6(t)
			remove(t, p.Root, ".ledger/access/LEE")
			for _, f := range tt.files {
				write(t, p.Root, ".ledger/access/"+f, "recipient: age1pq1"+f+"\n")
			}

			_, err := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || err.Error() != tt.want || fixer.Fix() != tt.wantFix {
				t.Fatalf("Migrate() with access files %q = %v; want %q, fix %q", tt.files, err, tt.want, tt.wantFix)
			}
			if got := read(t, p.Root, settings.File); got != settings6 {
				t.Errorf("%s after the refusal reads %q, want it as it was", settings.File, got)
			}
			if got := read(t, p.Root, logFile); got != format6Log {
				t.Errorf("the log after the refusal reads\n%s\nwant it as it was", got)
			}
			for _, f := range tt.files {
				if got := read(t, p.Root, ".ledger/access/"+f); got != "recipient: age1pq1"+f+"\n" {
					t.Errorf("access/%s after the refusal reads %q, want it as it was", f, got)
				}
			}
		})
	}
}

func TestMigrationToFormat7KeepsThePeopleFilePlainInAnEncryptedRecord(t *testing.T) {
	p := format6(t)
	encrypted := attributes6 + "* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\n"
	write(t, p.Root, attributesFile, encrypted)

	if _, err := (migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	if got, want := read(t, p.Root, attributesFile), encrypted+"people.toml merge=union\npeople.toml -filter -diff\n"; got != want {
		t.Errorf("the attributes read %q, want %q", got, want)
	}
}

func TestMigrationToFormat7IsTheSameOnEveryRun(t *testing.T) {
	first, second := format6(t), format6(t)
	m := migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}

	var reports []migrate.Report
	for _, p := range []project.Project{first, second} {
		r, err := m.Migrate(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		reports = append(reports, r)
	}

	if a, b := snapshot(t, first.Root), snapshot(t, second.Root); !maps.Equal(a, b) {
		t.Errorf("the record migrated twice holds\n%q\nthen\n%q\nwant the same files, of the same bytes", a, b)
	}
	if !reflect.DeepEqual(reports[0], reports[1]) {
		t.Errorf("Migrate() twice = %+v, then %+v; want the same", reports[0], reports[1])
	}
}

func TestMigrationToFormat7MovesEachSessionFileIntoTheLayoutUnderTheOwner(t *testing.T) {
	p := format6(t)

	if _, err := (migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	for f, want := range map[string]string{moved30Nov: sessionText30, moved1Dec: sessionText1Dec, sessionNotes: "# Notes\n", sessionNoDay: "# No day\n", sessionDotfile: "finder\n"} {
		if got := read(t, p.Root, f); got != want {
			t.Errorf("%s reads %q, want %q", f, got, want)
		}
	}
	for _, gone := range []string{session30Nov, session1Dec} {
		if _, err := os.Stat(filepath.Join(p.Root, gone)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there once moved: %v", gone, err)
		}
	}
}

func TestMigrationToFormat7StagesEverythingItWritesAndCommitsNothing(t *testing.T) {
	p := format6(t)
	git := newStager()

	r, err := migrate.Migrator{Git: git, Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	written := []string{attributesFile, ".ledger/access/" + lee, settings.PeopleFile, logFile, moved30Nov, moved1Dec, settings.File}
	removed := []string{".ledger/access/LEE", session30Nov, session1Dec}
	want := [][]string{
		append([]string{"add", "--"}, literal(written)...),
		append([]string{"rm", "--cached", "--quiet", "--ignore-unmatch", "--"}, literal(removed)...),
	}
	if err != nil || r.Unstaged != nil || !reflect.DeepEqual(git.staged, want) {
		t.Errorf("Migrate() = %v, unstaged %v, staging\n%q\nwant\n%q", err, r.Unstaged, git.staged, want)
	}
}

func TestMigrationToFormat7SaysWhyItLeftTheRecordUnstaged(t *testing.T) {
	p := format6(t)
	ignored := errors.New("the folder is ignored")
	refusing := gittest.New().Seed("add -- "+strings.Join(literal([]string{
		attributesFile, ".ledger/access/" + lee, settings.PeopleFile, logFile, moved30Nov, moved1Dec, settings.File,
	}), " "), git.Result{}, ignored).Index(map[string]string{".ledger/access/LEE": "", session30Nov: sessionText30, session1Dec: sessionText1Dec})

	r, err := migrate.Migrator{Git: refusing, Migrations: migrate.Migrations()}.Migrate(t.Context(), p)

	if err != nil || r.To != 7 || !errors.Is(r.Unstaged, ignored) {
		t.Errorf("Migrate() where git can't stage = %+v, %v; want the record migrated, unstaged as git said", r, err)
	}
	if got := read(t, p.Root, settings.File); got != settings7 {
		t.Errorf("the settings read %q, want them migrated: %q", got, settings7)
	}
}

// literal is each of paths as git is given it, from the repository's root.
func literal(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = ":(top,literal)" + p
	}
	return out
}

func TestMigrationToFormat7LeavesARecordThatLoads(t *testing.T) {
	p := format6(t)
	if _, err := (migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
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
	files := p.Files(gittest.New())
	reports, err := files.Reports()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range state.Lines() {
		if problems := append(record.Places(l, files.Frozen), state.Missing(t.Context(), l, files, reports)...); len(problems) > 0 {
			t.Errorf("after the migration, %v; want each section, spec and path it names there", problems)
		}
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

// committedTree is every file under root but git's, as a commit holding them
// reads out of git, each read.
func committedTree(t *testing.T, root string) git.Tree {
	t.Helper()
	const commit = "1111111111111111111111111111111111111111"
	files := snapshot(t, root)
	maps.DeleteFunc(files, func(f, _ string) bool { return strings.HasPrefix(f, ".git/") })
	tree, err := git.Repo{Runner: gittest.New().Tree(commit, files)}.CommitTree(t.Context(), commit, []string{"."}, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// filesOf is every file tree holds, by its path, with its text.
func filesOf(t *testing.T, tree fs.FS) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(tree, p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestCurrentReadsACommitAtFormat6AsTheMigrationWritesItButItsAccessFiles(t *testing.T) {
	p := format6(t)
	tree := committedTree(t, p.Root)
	if _, err := (migrate.Migrator{Git: newStager(), Migrations: migrate.Migrations()}).Migrate(t.Context(), p); err != nil {
		t.Fatal(err)
	}

	got, err := migrate.Current(migrate.Migrations(), p, tree)

	if err != nil {
		t.Fatalf("Current() error = %v", err)
	}
	want := filesOf(t, committedTree(t, p.Root))
	delete(want, ".ledger/access/"+lee)
	want[".ledger/access/LEE"] = "recipient: age1pq1x\n"
	if read := filesOf(t, got); !maps.Equal(read, want) {
		t.Errorf("Current() reads\n%q\nwant what migrate writes, the access file as it was\n%q", read, want)
	}
	if before := filesOf(t, tree); before[settings.File] != settings6 {
		t.Errorf("the tree read through the migrations holds settings %q after, want it left as it was", before[settings.File])
	}
}

func TestCurrentRenamesALiveSpecNamedAsABuiltSpecIsAsTheMigrationDoes(t *testing.T) {
	p := format6(t)
	write(t, p.Root, ".ledger/specs/first.md", "# First, again\n")
	write(t, p.Root, logFile, format6Log+citingFirst+"\n")

	got, err := migrate.Current(migrate.Migrations(), p, committedTree(t, p.Root))

	if f := filesOf(t, got); err != nil || f[".ledger/specs/first-2.md"] != "# First, again\n" || f[".ledger/specs/first.md"] != "" {
		t.Errorf("Current() = %q, %v; want the live spec first at first-2", f, err)
	}
	if log := filesOf(t, got)[logFile]; !strings.Contains(log, `"cites":["specs/first-2.md#plan","specs/built/first.md#plan"]`) {
		t.Errorf("Current() reads the log\n%s\nwant F3 to cite the live spec's heading at first-2", log)
	}
}

func TestCurrentReadsACommitHoldingAccessFilesTheMigrationRefuses(t *testing.T) {
	p := format6(t)
	write(t, p.Root, ".ledger/access/sam", "recipient: age1pq1y\n")
	tree := committedTree(t, p.Root)

	got, err := migrate.Current(migrate.Migrations(), p, tree)

	if err != nil {
		t.Fatalf("Current() of a commit holding Sam's access file beside Lee's error = %v, want it read", err)
	}
	if f := filesOf(t, got); f[".ledger/access/sam"] == "" || f[".ledger/access/LEE"] == "" || f[logFile] != format7Log {
		t.Errorf("Current() reads\n%q\nwant both access files as they were, and the log migrated", f)
	}
}

func TestCurrentLeavesATreeItHasNothingToMigrate(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{"at the format this Ledger writes", map[string]string{settings.File: "format = 7\n", logFile: decision("D1", "one")}},
		{"holding no settings", map[string]string{"README.md": "# Old\n"}},
		{"its format newer", map[string]string{settings.File: "format = 8\n", logFile: decision("D1", "one")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const commit = "1111111111111111111111111111111111111111"
			tree, err := git.Repo{Runner: gittest.New().Tree(commit, tt.files)}.CommitTree(t.Context(), commit, []string{"."}, func(string) bool { return true })
			if err != nil {
				t.Fatal(err)
			}
			ran := false
			migrations := []migrate.Migration{{To: 7, Reads: []migrate.Part{migrate.Log}, Apply: func(migrate.Texts) (migrate.Change, error) {
				ran = true
				return migrate.Change{}, nil
			}}}

			got, err := migrate.Current(migrations, newProject(t, 7), tree)

			if err != nil || ran || !maps.Equal(filesOf(t, got), tt.files) {
				t.Errorf("Current() = %q, %v, a migration run %t; want the tree as it was, none run", filesOf(t, got), err, ran)
			}
		})
	}
}

func TestCurrentSaysWhichMigrationFailed(t *testing.T) {
	p := format6(t)
	write(t, p.Root, logFile, "not a line of the log\n")

	_, err := migrate.Current(migrate.Migrations(), p, committedTree(t, p.Root))

	if want := "the migration to format 7 failed: .ledger/record.jsonl:1: "; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Current() of a log that doesn't parse error = %v, want it to start %q", err, want)
	}
}

func TestCurrentHandsAMigrationThePagesTheTreeHolds(t *testing.T) {
	p := newProject(t, 2)
	write(t, p.Root, settings.File, settings1+"pages = [\"docs/*.md\"]\n")
	write(t, p.Root, "docs/a.md", "# A (D1)\n")
	var handed []string
	migrations := []migrate.Migration{{To: 2, Reads: []migrate.Part{migrate.Pages}, Apply: func(in migrate.Texts) (migrate.Change, error) {
		handed = slices.Sorted(maps.Keys(in))
		return migrate.Change{Did: "read the pages"}, nil
	}}}

	if _, err := migrate.Current(migrations, p, committedTree(t, p.Root)); err != nil {
		t.Fatal(err)
	}

	if want := []string{productFile, "docs/a.md"}; !slices.Equal(handed, slices.Sorted(slices.Values(want))) {
		t.Errorf("a migration reading the pages of a commit is handed %q, want %q", handed, want)
	}
}

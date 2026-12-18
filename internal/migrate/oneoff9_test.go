package migrate_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// headAt8 is the commit HEAD names in a project at8 makes, holding its log
// at format 8; laterCode is a commit holding code; movedTo8 is the commit
// that moved the record from format 7 to 8.
const (
	headAt8   = "3333333333333333333333333333333333333333"
	laterCode = "4444444444444444444444444444444444444444"
	movedTo8  = "9999999999999999999999999999999999999999"
)

// settingsEdits is git log -p's answer for the settings HEAD holds in a
// project at8 makes, the newest commit first: movedTo8 moving the format
// from 7 to 8; a commit turning encryption on; and the commit making the
// settings, at format 7.
const settingsEdits = movedTo8 + " 8888888888888888888888888888888888888888\n\ndiff --git a/.ledger.toml b/.ledger.toml\n--- a/.ledger.toml\n+++ b/.ledger.toml\n" +
	"@@ -1 +1 @@\n-format = 7\n+format = 8\n" +
	"8888888888888888888888888888888888888888 7777777777777777777777777777777777777777\n\ndiff --git a/.ledger.toml b/.ledger.toml\n--- a/.ledger.toml\n+++ b/.ledger.toml\n" +
	"@@ -1,0 +2 @@ format = 7\n+encrypt = true\n" +
	"7777777777777777777777777777777777777777\n\ndiff --git a/.ledger.toml b/.ledger.toml\nnew file mode 100644\n--- /dev/null\n+++ b/.ledger.toml\n" +
	"@@ -0,0 +1 @@\n+format = 7\n"

// decided is a decision on a line of the log: id, its text text, then the
// fields more gives, as JSON.
func decided(id, text, more string) string {
	return `{"type":"decision","id":"` + id + `","date":"2026-12-01","by":"` + lee + `","said":{"day":"2026-12-01","person":"` + lee +
		`","heading":"the-ipad-key"},"area":"ipad","title":"t","text":"` + text + `"` + more + `}`
}

// noted is a note on id, on a line of the log, then the fields more gives.
func noted(id, text, more string) string {
	return `{"type":"note","id":"` + id + `","date":"2026-12-02","by":"` + lee + `","said":{"day":"2026-12-02","person":"` + lee +
		`","heading":"the-ipad-key"},"text":"` + text + `"` + more + `}`
}

// asked is a question on a line of the log.
func asked(id string) string {
	return `{"type":"question","id":"` + id + `","date":"2026-12-01","by":"` + lee + `","said":{"day":"2026-12-01","person":"` + lee +
		`","heading":"the-ipad-key"},"area":"ipad","text":"Which key?"}`
}

// at8 is a project whose record is format 8, its log lines, for a Ledger
// that writes format 9, and git as Migrate runs it: signedAt holds the spec
// keys live, builtIn holds it built, laterCode holds code, and HEAD names
// headAt8, holding the settings settingsEdits made and the log at format
// 8, each line first held by the commit whose id is its number, repeated,
// as git blame reads it past movedTo8 alone.
func at8(t *testing.T, lines ...string) (project.Project, *stager) {
	t.Helper()
	p := newProject(t, 9)
	log := strings.Join(lines, "\n") + "\n"
	write(t, p.Root, settings.File, "format = 8\n")
	write(t, p.Root, settings.PeopleFile, people7At8)
	write(t, p.Root, logFile, log)
	s := newStager()
	s.listing.Tree(signedAt, map[string]string{".ledger/specs/keys.md": "# Keys\n"}).
		Tree(builtIn, map[string]string{".ledger/specs/built/keys.md": "# Keys\n"}).
		Tree(laterCode, map[string]string{"main.go": "package main\n"}).
		Tree(headAt8, map[string]string{settings.File: "format = 8\n", logFile: log}).
		Stdout("rev-parse --verify --quiet --end-of-options HEAD^{commit}", headAt8+"\n").
		Stdout("log --full-history -p -U0 --format=%H %P --no-color --no-ext-diff --no-textconv --no-renames --end-of-options "+headAt8+" -- :(top,literal).ledger.toml", settingsEdits).
		Stdout("blame --porcelain --ignore-rev "+movedTo8+" "+headAt8+" -- "+logFile, blameOf(len(lines)))
	return p, s
}

// blameOf is git blame's answer for a log of n lines, each first held by
// the commit lineCommit names.
func blameOf(n int) string {
	var out strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&out, "%s %d %d 1\nfilename %s\n\tline\n", lineCommit(i), i, i, logFile)
	}
	return out.String()
}

// lineCommit is the commit that first held line n of a log at8 makes.
func lineCommit(n int) string { return strings.Repeat(fmt.Sprint(n%10), 40) }

// migrate9 runs migrate on p with git as s, as this Ledger's migrations.
func migrate9(t *testing.T, p project.Project, s *stager) (migrate.Report, error) {
	t.Helper()
	return migrate.Migrator{Git: s, Migrations: migrate.Migrations()}.Migrate(t.Context(), p)
}

func TestFormat9GivesASignOffOrAScrappingTheCommitItsTextNamesInOneRun(t *testing.T) {
	tests := []struct {
		name, text, specs, commit string
	}{
		{"a sign-off, at commit, of a spec the commit holds live", "Lee signed off specs/keys.md at commit " + signedAt + ".", `,"specs":["keys"]`, signedAt},
		{"a sign-off of a spec the commit holds built", "Lee signed off specs/keys.md at commit " + builtIn + ".", `,"specs":["keys"]`, builtIn},
		{"a scrapping, where its text says the spec was last", "No keys. specs/keys.md was last at " + signedAt + ".", "", signedAt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s := at8(t, decided("D1", tt.text, tt.specs))

			r, err := migrate9(t, p, s)

			if err != nil || r.To != 9 || !reflect.DeepEqual(r.OneOff, &migrate.OneOff{}) {
				t.Fatalf("Migrate() = %+v, %v; want the record at format 9, the one-off done in one run", r, err)
			}
			want := decided("D1", tt.text, `,"commits":["`+tt.commit+`"]`+tt.specs) + "\n"
			if got := read(t, p.Root, logFile); got != want {
				t.Errorf("the log reads %q, want the decision's text as it was, and the commit in commits: %q", got, want)
			}
			if _, err := os.Stat(filepath.Join(p.Root, migrate.Worksheet9)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the migration wrote %s, with nothing to judge: %v", migrate.Worksheet9, err)
			}
		})
	}
}

func TestFormat9AsksOfASignOffItCantSettle(t *testing.T) {
	tests := []struct {
		name, text string
	}{
		{"its commit holds none of its specs", "Lee signed off specs/keys.md at commit " + laterCode + "."},
		{"git finds no commit", "Lee signed off specs/keys.md at commit 5555555."},
		{"its text names no commit", "Lee signed off specs/keys.md on the board."},
		{"its text names the commit otherwise", "Lee signed off specs/keys.md, as committed at " + signedAt + "."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := decided("D1", tt.text, `,"specs":["keys"]`)
			p, s := at8(t, line)

			r, err := migrate9(t, p, s)

			left := []migrate.Item{{Ask: migrate.AskSignOff, Line: 1, Entry: "D1"}}
			if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: left, Wrote: true}}); err != nil || !reflect.DeepEqual(r, want) {
				t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
			}
			if got := read(t, p.Root, logFile); got != line+"\n" {
				t.Errorf("the log reads %q, want it as it was", got)
			}
			if got := read(t, p.Root, settings.File); got != "format = 8\n" {
				t.Errorf("the settings read %q, want the record left at format 8", got)
			}
		})
	}
}

func TestFormat9WritesItsWorksheetOfWhatNeedsJudgement(t *testing.T) {
	p, s := at8(t,
		decided("D1", "Lee signed off specs/keys.md on the board.", `,"specs":["keys"]`),
		decided("D2", "Built with no spec.", ""),
		noted("D2", "Built 2 Dec in 4444444.", ""),
		decided("D3", "Cited by the spec.", ""),
		noted("D3", "Built with the spec.", ""),
		asked("Q1"),
		noted("Q1", "Asked again.", ""),
		finding("Read.", `"../main.go","../docs/a.md","specs/keys.md","https://example.com/a"`, ""),
	)
	write(t, p.Root, ".ledger/specs/keys.md", "# Keys\n\nAs D3 says.\n")

	r, err := migrate9(t, p, s)

	left := []migrate.Item{
		{Ask: migrate.AskSignOff, Line: 1, Entry: "D1"},
		{Ask: migrate.AskNote, Line: 3, Entry: "note on D2"},
		{Ask: migrate.AskEvidence, Line: 8, Entry: "F1", Path: "../main.go"},
		{Ask: migrate.AskEvidence, Line: 8, Entry: "F1", Path: "../docs/a.md"},
	}
	if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: left, Wrote: true}}); err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	sheet := read(t, p.Root, migrate.Worksheet9)
	header, items, _ := strings.Cut(sheet, "\n\n[[")
	for _, says := range []string{"a one-off", "Lee\n# agreed it once", "never to be used again", "any later\n# correction is a new entry", "run ledger migrate again"} {
		if !strings.Contains(header, says) {
			t.Errorf("the worksheet's header reads %q, want it to say %q", header, says)
		}
	}
	want := `signoff]]
line = 1
entry = "D1"
commits = []
none = false

[[note]]
line = 3
entry = "note on D2"
commits = []
none = false

[[evidence]]
line = 8
entry = "F1"
path = "../main.go"
kind = ""
commits = ["` + lineCommit(8) + `"]

[[evidence]]
line = 8
entry = "F1"
path = "../docs/a.md"
kind = ""
commits = ["` + lineCommit(8) + `"]
`
	if items != want {
		t.Errorf("the worksheet's items read\n%s\nwant\n%s", items, want)
	}
	if len(s.staged) != 0 {
		t.Errorf("the migration staged %q, want nothing, the worksheet left uncommitted", s.staged)
	}
}

// A line git blame gives to a commit that moved the format on, even blamed
// past it, is one that commit added, or one git couldn't match to an
// earlier line: it has no suggestion, rather than the migration's commit.
func TestFormat9SuggestsNoCommitForALineBlamedOnAMigration(t *testing.T) {
	lines := make([]string, 0, 9)
	for i := 1; i <= 8; i++ {
		lines = append(lines, asked(fmt.Sprintf("Q%d", i)))
	}
	p, s := at8(t, append(lines, finding("Read.", `"../main.go"`, ""))...)

	if _, err := migrate9(t, p, s); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	sheet := read(t, p.Root, migrate.Worksheet9)
	if _, item, _ := strings.Cut(sheet, "[[evidence]]\n"); item != "line = 9\nentry = \"F1\"\npath = \"../main.go\"\nkind = \"\"\ncommits = []\n" {
		t.Errorf("the worksheet's item for line 9, which git blame gives to %s, reads %q; want no commit suggested", movedTo8, item)
	}
}

// filled is the worksheet for a record of a sign-off on line 1, a note on
// line 2, and evidence on line 3, code and an artefact, each answered.
func filled(signOff, note, code string) string {
	return `[[signoff]]
line = 1
entry = "D1"
` + signOff + `

[[note]]
line = 2
entry = "note on D1"
` + note + `

[[evidence]]
line = 3
entry = "F1"
path = "../main.go"
` + code + `

[[evidence]]
line = 3
entry = "F1"
path = "../docs/a.md"
kind = "artefact"
commits = ["` + lineCommit(3) + `"]
`
}

// judged is a record whose every kind of line needs judgement, as filled
// answers it.
func judged(t *testing.T) (project.Project, *stager) {
	t.Helper()
	return at8(t,
		decided("D1", "Lee signed off specs/keys.md on the board.", `,"specs":["keys"]`),
		noted("D1", "Built in 4444444.", ""),
		finding("Read.", `"../main.go","../docs/a.md"`, ""),
	)
}

func TestFormat9RewritesTheLinesItsFinishedWorksheetAnswers(t *testing.T) {
	p, s := judged(t)
	write(t, p.Root, migrate.Worksheet9, filled(`commits = ["`+signedAt+`"]`, `commits = ["`+laterCode+`"]`, `kind = "code"
commits = ["`+laterCode+`"]`))

	r, err := migrate9(t, p, s)

	did := "rewrote 3 committed lines in place, a one-off by Lee's agreement: 1 more gained its commit from the worksheet, " +
		"1 note gained the commits where its decision was built and 1 code path left evidence for commits, and deleted .ledger/migrate-9.toml"
	want := migrate.Report{From: 8, To: 9, Applied: []migrate.Applied{{To: 9, Did: did, Brings: brings9}},
		Changed: []string{logFile, settings.File}, OneOff: &migrate.OneOff{}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	wantLog := decided("D1", "Lee signed off specs/keys.md on the board.", `,"commits":["`+signedAt+`"],"specs":["keys"]`) + "\n" +
		noted("D1", "Built in 4444444.", `,"commits":["`+laterCode+`"]`) + "\n" +
		finding("Read.", `"../docs/a.md"`, `"`+laterCode+`"`) + "\n"
	if got := read(t, p.Root, logFile); got != wantLog {
		t.Errorf("the log reads\n%s\nwant\n%s", got, wantLog)
	}
	if _, err := os.Stat(filepath.Join(p.Root, migrate.Worksheet9)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the migration left %s: %v", migrate.Worksheet9, err)
	}
	if got := read(t, p.Root, settings.File); got != "format = 9\n" {
		t.Errorf("the settings read %q, want format 9", got)
	}
}

func TestFormat9WaitsOnAWorksheetNotYetFinished(t *testing.T) {
	p, s := judged(t)
	sheet := filled(`commits = ["`+signedAt+`"]`, "none = false", `kind = ""`)
	write(t, p.Root, migrate.Worksheet9, sheet)
	before := snapshot(t, p.Root)

	r, err := migrate9(t, p, s)

	left := []migrate.Item{{Ask: migrate.AskNote, Line: 2, Entry: "note on D1"}, {Ask: migrate.AskEvidence, Line: 3, Entry: "F1", Path: "../main.go"}}
	if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: left}}); err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	if after := snapshot(t, p.Root); !maps.Equal(after, before) {
		t.Errorf("the migration waiting on its worksheet changed files:\n%q\nwant\n%q", after, before)
	}
}

func TestFormat9RefusesAWorksheetThatCantBeRead(t *testing.T) {
	tests := []struct {
		name  string
		sheet string
		want  string
	}{
		{
			"commits and none both given",
			filled(`commits = ["`+signedAt+`"]`+"\nnone = true", "none = true", `kind = "artefact"`),
			".ledger/record.jsonl:1, D1: give its commits or none = true, not both",
		},
		{
			"a kind that is none",
			filled("none = true", "none = true", `kind = "docs"`),
			`.ledger/record.jsonl:3, F1: kind is "docs": it is artefact or code`,
		},
		{
			"a commit the repository doesn't hold",
			filled(`commits = ["5555555"]`, "none = true", `kind = "artefact"`),
			".ledger/migrate-9.toml: .ledger/record.jsonl:1, D1, signoff, names commit 5555555, which this repository doesn't hold: " +
				"give one by its hash, long enough to name only it",
		},
		{
			"a key it doesn't know",
			filled("none = true\nsure = true", "none = true", `kind = "artefact"`),
			".ledger/migrate-9.toml: unknown signoff.sure",
		},
		{
			"an item the record doesn't ask",
			strings.Replace(filled("none = true", "none = true", `kind = "artefact"`), "line = 2", "line = 7", 1),
			".ledger/migrate-9.toml doesn't match the record: it lacks .ledger/record.jsonl:2, note on D1, a note on a decision no spec cites: " +
				"commits, where the decision was built, or none = true where it names no build; delete it and run ledger migrate again, which writes it afresh",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s := judged(t)
			write(t, p.Root, migrate.Worksheet9, tt.sheet)
			before := snapshot(t, p.Root)

			_, err := migrate9(t, p, s)

			if want := tt.want + "; nothing was written"; err == nil || err.Error() != want {
				t.Errorf("Migrate() error = %v, want %q", err, want)
			}
			if after := snapshot(t, p.Root); !maps.Equal(after, before) {
				t.Errorf("a refused migration changed files:\n%q\nwant\n%q", after, before)
			}
		})
	}
}

// A record before format 8 moves to format 8 while the worksheet waits, so
// the lines it names are the log on disk.
func TestFormat9FromAnOlderFormatWaitsAtFormat8(t *testing.T) {
	p, s := judged(t)
	write(t, p.Root, settings.File, "format = 7\n")
	write(t, p.Root, settings.PeopleFile, people7)

	r, err := migrate9(t, p, s)

	if err != nil || r.From != 7 || r.To != 8 || !r.OneOff.Waits() || !r.OneOff.Wrote {
		t.Fatalf("Migrate() of a format 7 record = %+v, %v; want it moved to format 8, waiting on the worksheet it wrote", r, err)
	}
	if got := read(t, p.Root, settings.PeopleFile); got != people7At8 {
		t.Errorf("the people file reads %q, want it as format 8 writes it", got)
	}
	if !reflect.DeepEqual(r.Changed, []string{settings.PeopleFile, settings.File}) {
		t.Errorf("Migrate() changed %q, want the people file and the settings, the worksheet left untracked", r.Changed)
	}
}

func TestCurrentReadsACommitAtFormat8WithItsLinesAsTheyAre(t *testing.T) {
	p, _ := at8(t, decided("D1", "Lee signed off specs/keys.md at commit "+signedAt+".", `,"specs":["keys"]`))
	tree := committedTree(t, p.Root)

	got, err := migrate.Current(migrate.Migrations(), p, tree)
	if err != nil {
		t.Fatal(err)
	}

	if log, _ := fs.ReadFile(got, logFile); string(log) != read(t, p.Root, logFile) {
		t.Errorf("Current() reads the log as %q, want it as committed, the rewrite left to ledger migrate", log)
	}
	if text, _ := fs.ReadFile(got, settings.File); string(text) != "format = 9\n" {
		t.Errorf("Current() reads the settings as %q, want the format moved on", text)
	}
}

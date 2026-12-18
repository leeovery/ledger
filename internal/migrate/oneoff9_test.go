package migrate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// headAt8 is the commit HEAD names in a project at8 makes, holding its log
// at format 8; laterCode is a commit holding code; movedTo8 is the commit
// that moved the record from format 7 to 8; and before is the one commit
// written before the day of every entry at8's tests make, 30 Nov, as
// lineCommit(6) names it.
const (
	headAt8   = "3333333333333333333333333333333333333333"
	laterCode = "4444444444444444444444444444444444444444"
	movedTo8  = "9999999999999999999999999999999999999999"
	before    = "6666666666666666666666666666666666666666"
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
// as git blame reads it past movedTo8 alone; and the repository's own
// exclude file in the project's .git.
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
		Stdout("blame --porcelain --ignore-rev "+movedTo8+" "+headAt8+" -- "+logFile, blameOf(len(lines))).
		Stdout("rev-parse --path-format=absolute --git-path info/exclude", excludeFile(p)+"\n").
		Stdout("log --no-walk=unsorted --stdin --format=%H %as", commitDays())
	return p, s
}

// commitDays is git log's answer for the day each commit lineCommit names
// was written: 5 Dec, after every entry at8's tests make, but before's.
func commitDays() string {
	var out strings.Builder
	for n := range 10 {
		day := "2026-12-05"
		if lineCommit(n) == before {
			day = "2026-11-30"
		}
		fmt.Fprintf(&out, "%s %s\n", lineCommit(n), day)
	}
	return out.String()
}

// excludeFile is the repository's own exclude file of a project at8 makes.
func excludeFile(p project.Project) string { return filepath.Join(p.Root, ".git", "info", "exclude") }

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

			if err != nil || r.To != 9 || !reflect.DeepEqual(r.OneOff, &migrate.OneOff{Rewrote: 1}) {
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

// A decision naming a spec is a sign-off or a scrapping only where its
// title or text says it signed the spec off or scrapped it: one that rests
// on the spec is asked nothing.
// The migration asks of more than the check holds to a spec, as an extra
// question costs little and a missed one leaves a commit unrecorded: a
// sign-off by its title, as the practice writes one, or by words saying it
// signs off or scraps a spec it names, or a pre-format 9 scrapping saying
// where its spec was last.
func TestFormat9AsksOnlyOfADecisionThatSaysItSignsOffOrScrapsASpec(t *testing.T) {
	tests := []struct {
		name, line string
		asked      bool
	}{
		{"a decision resting on a spec", decided("D1", "Keys are read at start.", `,"specs":["keys"]`), false},
		{"a sign-off by its title", strings.Replace(decided("D1", "Lee read it, and agreed.", `,"specs":["keys"]`), `"title":"t"`, `"title":"Sign off specs/keys.md"`, 1), true},
		{"a sign-off by its text", decided("D1", "Lee signed off specs/keys.md on the board.", `,"specs":["keys"]`), true},
		{"a scrapping", decided("D1", "No keys: specs/keys.md is scrapped.", `,"specs":["keys"]`), true},
		{"a sign-off as a word alone", decided("D1", "A sign-off gives its commit.", `,"specs":["keys"]`), false},
		{"a scrap as a word alone", decided("D1", "The window scraps any word.", `,"specs":["keys"]`), false},
		{"a sign-off of a spec it doesn't name", decided("D1", "Lee signed off specs/other.md.", `,"specs":["keys"]`), false},
		{"a sign-off worded as \"is signed off as it stands\"", decided("D1", "The spec specs/keys.md is signed off as it stands.", `,"specs":["keys"]`), true},
		{"a decision keeping its spec and scrapping a draft", decided("D1", "specs/keys.md stays; the old draft is scrapped.", `,"specs":["keys"]`), true},
		{"a scrapping saying where its spec was last", decided("D1", "No keys: specs/keys.md was last at 4444444.", ""), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s := at8(t, tt.line)

			r, err := migrate9(t, p, s)

			want := migrate.Report{From: 8, To: 9, Applied: []migrate.Applied{{To: 9, Did: "rewrote no committed line: nothing in the log needed it", Brings: brings9}},
				Changed: []string{settings.File}, OneOff: &migrate.OneOff{}}
			if tt.asked {
				want = migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: []migrate.Item{{Ask: migrate.AskSignOff, Line: 1, Entry: "D1"}}, Wrote: true}}
			}
			if err != nil || !reflect.DeepEqual(r, want) {
				t.Errorf("Migrate() = %+v, %v; want %+v", r, err, want)
			}
		})
	}
}

func TestFormat9WritesItsWorksheetOfWhatNeedsJudgement(t *testing.T) {
	logged := []string{
		decided("D1", "Lee signed off specs/keys.md on the board.", `,"specs":["keys"]`),
		decided("D2", "Built with no spec.", ""),
		noted("D2", "Built 2 Dec in 4444444.", ""),
		decided("D3", "Cited by the spec.", ""),
		noted("D3", "Built with the spec.", ""),
		asked("Q1"),
		noted("Q1", "Asked again.", ""),
		finding("Read.", `"../main.go","../docs/a.md","specs/keys.md","https://example.com/a"`, ""),
	}
	p, s := at8(t, logged...)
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
	for _, says := range []string{"a one-off", "made for format 9's migration alone", "never to be used again", "any later correction is a new entry", "run ledger migrate again",
		"Where the work was built on a branch, give the commit where it merged into the default branch: " +
			"a commit on a branch deleted later is reported as one the repository doesn't hold."} {
		if !strings.Contains(strings.Join(strings.Fields(strings.ReplaceAll(header, "#", "")), " "), says) {
			t.Errorf("the worksheet's header reads %q, want it to say %q", header, says)
		}
	}
	if strings.Contains(header, "Lee") {
		t.Errorf("the worksheet's header reads %q, want it to name no one, as every project that migrates reads it", header)
	}
	want := `signoff]]
line = 1
entry = "D1"
fingerprint = "` + printOf(logged[0]) + `"
commits = []
none = false

[[note]]
line = 3
entry = "note on D2"
fingerprint = "` + printOf(logged[2]) + `"
commits = []
none = false

[[evidence]]
line = 8
entry = "F1"
fingerprint = "` + printOf(logged[7]) + `"
path = "../main.go"
kind = ""
commits = ["` + lineCommit(8) + `"]

[[evidence]]
line = 8
entry = "F1"
fingerprint = "` + printOf(logged[7]) + `"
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
	if got, err := os.ReadFile(excludeFile(p)); err != nil || string(got) != "/"+migrate.Worksheet9+"\n" {
		t.Errorf("the repository's own exclude file reads %q, %v; want the worksheet kept out of git", got, err)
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
	if _, item, _ := strings.Cut(sheet, "[[evidence]]\n"); !strings.HasPrefix(item, "line = 9\n") || !strings.HasSuffix(item, "path = \"../main.go\"\nkind = \"\"\ncommits = []\n") {
		t.Errorf("the worksheet's item for line 9, which git blame gives to %s, reads %q; want no commit suggested", movedTo8, item)
	}
}

// A line blame gives to a commit written before the entry on it was made,
// as git matched a line a move added to an older one like it, has no
// suggestion: the commit can't have recorded it.
func TestFormat9SuggestsNoCommitWrittenBeforeTheEntryOnTheLine(t *testing.T) {
	lines := make([]string, 0, 6)
	for i := 1; i <= 5; i++ {
		lines = append(lines, asked(fmt.Sprintf("Q%d", i)))
	}
	p, s := at8(t, append(lines, finding("Read.", `"../main.go"`, ""))...)

	if _, err := migrate9(t, p, s); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	sheet := read(t, p.Root, migrate.Worksheet9)
	if _, item, _ := strings.Cut(sheet, "[[evidence]]\n"); !strings.Contains(item, "line = 6\n") || !strings.Contains(item, "commits = []\n") {
		t.Errorf("the worksheet's item for line 6, which git blame gives to %s, written 30 Nov, before its entry, reads %q; want no commit suggested", before, item)
	}
}

// filled is the worksheet for judgedLines: a sign-off on line 1, a note on
// line 2, and evidence on line 3, code and an artefact, each answered, and
// each tied to its line by the line's fingerprint.
func filled(signOff, note, code string) string {
	return `[[signoff]]
line = 1
entry = "D1"
fingerprint = "` + printOf(judgedLines[0]) + `"
` + signOff + `

[[note]]
line = 2
entry = "note on D1"
fingerprint = "` + printOf(judgedLines[1]) + `"
` + note + `

[[evidence]]
line = 3
entry = "F1"
fingerprint = "` + printOf(judgedLines[2]) + `"
path = "../main.go"
` + code + `

[[evidence]]
line = 3
entry = "F1"
fingerprint = "` + printOf(judgedLines[2]) + `"
path = "../docs/a.md"
kind = "artefact"
commits = ["` + lineCommit(3) + `"]
`
}

// printOf is the fingerprint the worksheet ties an item to its line by:
// the first 8 bytes of the SHA-256 of the line's text, in hex.
func printOf(line string) string {
	sum := sha256.Sum256([]byte(line))
	return hex.EncodeToString(sum[:8])
}

// judgedLines is a log whose every kind of line needs judgement, as filled
// answers it.
var judgedLines = []string{
	decided("D1", "Lee signed off specs/keys.md on the board.", `,"specs":["keys"]`),
	noted("D1", "Built in 4444444.", ""),
	finding("Read.", `"../main.go","../docs/a.md"`, ""),
}

// judged is a record whose log is judgedLines.
func judged(t *testing.T) (project.Project, *stager) {
	t.Helper()
	return at8(t, judgedLines...)
}

func TestFormat9RewritesTheLinesItsFinishedWorksheetAnswers(t *testing.T) {
	p, s := judged(t)
	write(t, p.Root, ".git/info/exclude", "*.log\n/"+migrate.Worksheet9+"\n/build/\n")
	write(t, p.Root, migrate.Worksheet9, filled(`commits = ["`+signedAt+`"]`, `commits = ["`+laterCode+`"]`, `kind = "code"
commits = ["`+laterCode+`"]`))

	r, err := migrate9(t, p, s)

	did := "rewrote 3 committed lines in place, a one-off made for format 9 alone: 1 more gained its commit from the worksheet, " +
		"1 note gained the commits where its decision was built and 1 code path left evidence for commits, and deleted .ledger/migrate-9.toml"
	want := migrate.Report{From: 8, To: 9, Applied: []migrate.Applied{{To: 9, Did: did, Brings: brings9}},
		Changed: []string{logFile, settings.File}, OneOff: &migrate.OneOff{Rewrote: 3}}
	if err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	unstaged := []string{"rm", "--cached", "--quiet", "--ignore-unmatch", "--", ":(top,literal)" + migrate.Worksheet9}
	if !slices.ContainsFunc(s.staged, func(args []string) bool { return slices.Equal(args, unstaged) }) {
		t.Errorf("the migration ran %q, want the worksheet's removal staged, where git add staged it", s.staged)
	}
	if got := read(t, p.Root, ".git/info/exclude"); got != "*.log\n/build/\n" {
		t.Errorf("info/exclude reads %q, want the worksheet's rule taken out and every other line kept", got)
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

// A worksheet staged by hand before it was kept out of git, as by git add
// -A, is kept out of it from then on.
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
	after := snapshot(t, p.Root)
	if got := after[".git/info/exclude"]; got != "/"+migrate.Worksheet9+"\n" {
		t.Errorf("the repository's own exclude file reads %q, want the worksheet kept out of git", got)
	}
	delete(after, ".git/info/exclude")
	if !maps.Equal(after, before) {
		t.Errorf("the migration waiting on its worksheet changed the record:\n%q\nwant\n%q", after, before)
	}
}

// The log only grows: a line gained while the worksheet waits, as by a
// pull, adds what it asks to the worksheet, each answer given kept; and an
// item the log no longer asks, whose line holds it still, as a note on a
// decision a spec now cites, is passed over.
func TestFormat9CarriesAWorksheetsAnswersOverToTheLinesTheLogGains(t *testing.T) {
	more := []string{decided("D2", "Built with no spec.", ""), noted("D2", "Built again.", "")}
	p, s := at8(t, append(slices.Clone(judgedLines), more...)...)
	write(t, p.Root, migrate.Worksheet9, filled(`commits = ["`+signedAt+`"]`, "none = true", `kind = "code"
commits = ["`+laterCode+`"]`))
	write(t, p.Root, ".ledger/specs/other.md", "# Other\n\nAs D1 says.\n")

	r, err := migrate9(t, p, s)

	left := []migrate.Item{{Ask: migrate.AskNote, Line: 5, Entry: "note on D2"}}
	if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: left, Wrote: true, Added: 1}}); err != nil || !reflect.DeepEqual(r, want) {
		t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
	}
	_, items, _ := strings.Cut(read(t, p.Root, migrate.Worksheet9), "\n\n[[")
	want := `signoff]]
line = 1
entry = "D1"
fingerprint = "` + printOf(judgedLines[0]) + `"
commits = ["` + signedAt + `"]
none = false

[[note]]
line = 5
entry = "note on D2"
fingerprint = "` + printOf(more[1]) + `"
commits = []
none = false

[[evidence]]
line = 3
entry = "F1"
fingerprint = "` + printOf(judgedLines[2]) + `"
path = "../main.go"
kind = "code"
commits = ["` + laterCode + `"]

[[evidence]]
line = 3
entry = "F1"
fingerprint = "` + printOf(judgedLines[2]) + `"
path = "../docs/a.md"
kind = "artefact"
commits = ["` + lineCommit(3) + `"]
`
	if items != want {
		t.Errorf("the worksheet's items read\n%s\nwant\n%s", items, want)
	}
}

// A pull with rebase slots a teammate's line in before one of this
// branch's own not yet pushed: each answer follows its line, by the line's
// text, to where it stands now, never onto the line now on its number.
func TestFormat9CarriesEachAnswerToWhereItsLineStandsAfterAPullWithRebase(t *testing.T) {
	answers := filled(`commits = ["`+signedAt+`"]`, `commits = ["`+laterCode+`"]`, `kind = "code"
commits = ["`+laterCode+`"]`)
	t.Run("a teammate's line the worksheet asks of too", func(t *testing.T) {
		theirs := noted("D1", "Built elsewhere.", "")
		p, s := at8(t, judgedLines[0], theirs, judgedLines[1], judgedLines[2])
		write(t, p.Root, migrate.Worksheet9, answers)

		r, err := migrate9(t, p, s)

		left := []migrate.Item{{Ask: migrate.AskNote, Line: 2, Entry: "note on D1"}}
		if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: left, Wrote: true, Added: 1, Moved: 3}}); err != nil || !reflect.DeepEqual(r, want) {
			t.Fatalf("Migrate() = %+v, %v; want %+v", r, err, want)
		}
		sheet := read(t, p.Root, migrate.Worksheet9)
		mine := "line = 3\nentry = \"note on D1\"\nfingerprint = \"" + printOf(judgedLines[1]) + "\"\ncommits = [\"" + laterCode + "\"]\n"
		yours := "line = 2\nentry = \"note on D1\"\nfingerprint = \"" + printOf(theirs) + "\"\ncommits = []\nnone = false\n"
		if !strings.Contains(sheet, mine) || !strings.Contains(sheet, yours) {
			t.Errorf("the worksheet reads\n%s\nwant the note's answer on line 3, where its line now stands, and the teammate's note on line 2 unanswered", sheet)
		}
	})
	t.Run("a teammate's line the worksheet asks nothing of", func(t *testing.T) {
		theirs := decided("D9", "Cited by the spec.", "")
		p, s := at8(t, judgedLines[0], theirs, judgedLines[1], judgedLines[2])
		write(t, p.Root, ".ledger/specs/keys.md", "# Keys\n\nAs D9 says.\n")
		write(t, p.Root, migrate.Worksheet9, answers)

		r, err := migrate9(t, p, s)

		if err != nil || r.To != 9 || !reflect.DeepEqual(r.OneOff, &migrate.OneOff{Rewrote: 3}) {
			t.Fatalf("Migrate() = %+v, %v; want the record at format 9, its 3 answered lines rewritten", r, err)
		}
		want := judgedLines[0][:len(judgedLines[0])-len(`,"specs":["keys"]}`)] + `,"commits":["` + signedAt + `"],"specs":["keys"]}` + "\n" + theirs + "\n" +
			noted("D1", "Built in 4444444.", `,"commits":["`+laterCode+`"]`) + "\n" +
			finding("Read.", `"../docs/a.md"`, `"`+laterCode+`"`) + "\n"
		if got := read(t, p.Root, logFile); got != want {
			t.Errorf("the log reads\n%s\nwant\n%s", got, want)
		}
	})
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
			"a key it doesn't know",
			filled("none = true\nsure = true", "none = true", `kind = "artefact"`),
			".ledger/migrate-9.toml: unknown signoff.sure",
		},
		{
			"an item whose line the log no longer holds",
			strings.Replace(filled("none = true", "none = true", `kind = "artefact"`), printOf(judgedLines[1]), "0000000000000000", 1),
			".ledger/migrate-9.toml doesn't match the record: it answers .ledger/record.jsonl:2, note on D1, a line the log no longer holds; " +
				"delete it and run ledger migrate again, which writes it afresh",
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

// An answer the rewrite can't take, a commit the repository doesn't hold,
// or a sign-off's holding none of its specs, is no answer: its item stays
// left, saying why, whether or not the rest is filled in, and the record
// waits at format 8.
func TestFormat9KeepsAnAnswerTheRewriteCantTakeLeftSayingWhy(t *testing.T) {
	const unheld = "names commit 5555555, which this repository doesn't hold: give one by its hash, long enough to name only it"
	signOff := migrate.Item{Ask: migrate.AskSignOff, Line: 1, Entry: "D1"}
	note := migrate.Item{Ask: migrate.AskNote, Line: 2, Entry: "note on D1"}
	tests := []struct {
		name  string
		sheet string
		left  []migrate.Item
		why   map[migrate.Item]string
	}{
		{
			"a commit the repository doesn't hold, the rest filled in",
			filled(`commits = ["5555555"]`, "none = true", `kind = "artefact"`),
			[]migrate.Item{signOff}, map[migrate.Item]string{signOff: unheld},
		},
		{
			"a commit the repository doesn't hold, a note not yet filled in",
			filled(`commits = ["5555555"]`, "none = false", `kind = "artefact"`),
			[]migrate.Item{signOff, note}, map[migrate.Item]string{signOff: unheld},
		},
		{
			"a note's commit the repository doesn't hold",
			filled(`commits = ["`+signedAt+`"]`, `commits = ["5555555"]`, `kind = "artefact"`),
			[]migrate.Item{note}, map[migrate.Item]string{note: unheld},
		},
		{
			"a sign-off's commit that holds none of its specs",
			filled(`commits = ["`+laterCode+`"]`, "none = true", `kind = "artefact"`),
			[]migrate.Item{signOff}, map[migrate.Item]string{signOff: "names commit " + laterCode + ", which holds none of specs/keys.md, live or built: " +
				"give the commit its spec was agreed at, or for a scrapping the last that held it"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, s := judged(t)
			write(t, p.Root, migrate.Worksheet9, tt.sheet)

			r, err := migrate9(t, p, s)

			if want := (migrate.Report{From: 8, To: 8, OneOff: &migrate.OneOff{Left: tt.left, Why: tt.why}}); err != nil || !reflect.DeepEqual(r, want) {
				t.Errorf("Migrate() = %+v, %v; want %+v", r, err, want)
			}
			if got := read(t, p.Root, settings.File); got != "format = 8\n" {
				t.Errorf(".ledger.toml reads %q, want the record waiting at format 8", got)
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

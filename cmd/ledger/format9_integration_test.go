//go:build integration

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// worksheet is where format 9's migration writes what needs judgement.
const worksheet = ".ledger/migrate-9.toml"

// line8 is a line of a format 8 log: an entry of type kind, then the
// fields given, as JSON, said in the session file's one heading.
func line8(kind, fields string) string {
	return `{"type":"` + kind + `",` + fields + `,"date":"2026-12-01","by":"` + lee + `","said":{"day":"2026-12-01","person":"` + lee +
		`","heading":"the-ipad-key"}}` + "\n"
}

// toFormat9 is a flow whose record is format 8, committed and pushed past
// the hooks, as a Ledger writing format 8 committed it: the spec keys in a
// commit of its own, and code and a doc in the next; then a log of a
// sign-off of the spec, its commit named short in its text; a decision
// built with no spec citing it, and a note saying where; and a finding
// reading the code and the doc. record is the commit of the log.
type toFormat9 struct {
	*flow
	spec, code, record string
	signOff, finding   string
}

func atFormat8(t *testing.T) toFormat9 {
	t.Helper()
	f := before8(t)
	f.commitLog(f.signOff +
		line8("decision", `"id":"D2","area":"a","title":"Keys at start","text":"Keys are read at start."`) +
		line8("note", `"id":"D2","text":"Built 1 Dec in `+f.code[:7]+`."`) +
		f.finding)
	return f
}

// commitLog commits and pushes log as the log, past the hooks.
func (f *toFormat9) commitLog(log string) {
	f.t.Helper()
	write(f.t, filepath.Join(f.root, logFile), log)
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "the record at format 8")
	f.git("push", "-q", "--no-verify", "origin", "main")
	f.record = f.commitID("HEAD")
}

// before8 is toFormat9 before its log.
func before8(t *testing.T) toFormat9 {
	t.Helper()
	f := toFormat9{flow: newFlow(t)}
	write(t, filepath.Join(f.root, ".ledger.toml"), "format = 8\n")
	write(t, filepath.Join(f.root, ".ledger/specs/keys.md"), "# Keys\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "the spec keys")
	f.spec = f.commitID("HEAD")
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	write(t, filepath.Join(f.root, "docs/keys.md"), "# Keys\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "code")
	f.code = f.commitID("HEAD")
	f.signOff = line8("decision", `"id":"D1","area":"a","title":"Sign off specs/keys.md","text":"Lee signed off specs/keys.md at commit `+
		f.spec[:7]+`.","specs":["keys"]`)
	f.finding = line8("finding", `"id":"F1","area":"a","text":"The key is read at start.","known":"read","evidence":["../main.go","../docs/keys.md"]`)
	return f
}

// fill writes the worksheet's answers: the note's commit, main.go as code
// at the commit suggested, and the doc as an artefact.
func (f toFormat9) fill() {
	f.t.Helper()
	sheet := f.read(worksheet)
	sheet = regexp.MustCompile(`(entry = "note on D2"\nfingerprint = "[0-9a-f]+"\n)commits = \[\]`).ReplaceAllString(sheet, `${1}commits = ["`+f.code[:7]+`"]`)
	sheet = strings.Replace(sheet, "path = \"../main.go\"\nkind = \"\"", "path = \"../main.go\"\nkind = \"code\"", 1)
	sheet = strings.Replace(sheet, "path = \"../docs/keys.md\"\nkind = \"\"", "path = \"../docs/keys.md\"\nkind = \"artefact\"", 1)
	write(f.t, filepath.Join(f.root, worksheet), sheet)
}

func TestAFormat8RecordMigratesToFormat9ThroughItsWorksheetAndTheHooks(t *testing.T) {
	t.Parallel()
	f := atFormat8(t)
	at8 := f.record
	before := f.read(logFile)

	first := f.mustLedger("migrate")

	if !strings.Contains(first, "wrote .ledger/migrate-9.toml, left uncommitted, asking 3 things of the log for you to judge\n") ||
		!strings.Contains(first, "left: .ledger/record.jsonl:3, note on D2: ") || !strings.Contains(first, "a one-off made for format 9 alone") {
		t.Fatalf("ledger migrate of a record needing judgement = %q; want it to write the worksheet, name what's left, and say the rewrite is a one-off", first)
	}
	if got := f.read(".ledger.toml"); got != "format = 8\n" || f.read(logFile) != before {
		t.Fatalf("the record once the worksheet is written: settings %q, log changed %t; want it as it was, at format 8", got, f.read(logFile) != before)
	}
	if sheet := f.read(worksheet); !strings.Contains(sheet, "commits = [\""+at8+"\"]") {
		t.Errorf("the worksheet reads %q, want the evidence's commits suggested as %s, which first held the finding's line", sheet, at8)
	}
	if code, _, stderr := f.ledger("", "show", "D1"); code != 1 || !strings.Contains(stderr, "run ledger migrate") {
		t.Errorf("ledger show D1 while the worksheet waits = %d, stderr %q; want 1, naming ledger migrate", code, stderr)
	}
	if again := f.mustLedger("migrate"); !strings.HasPrefix(again, "format 9 waits on .ledger/migrate-9.toml, which leaves 3 things to fill in\n") {
		t.Errorf("ledger migrate again, nothing filled in = %q, want it to name what's left", again)
	}
	f.git("add", "-A")
	if staged := f.git("diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("git add -A while the worksheet waits staged %q, want nothing, the worksheet kept out of git", staged)
	}

	f.fill()
	f.git("add", "-f", worksheet)
	done := f.mustLedger("migrate")

	if !strings.Contains(done, "migrated the record from format 8 to format 10\n") || !strings.Contains(done, "a one-off made for format 9 alone, never to be used again") {
		t.Fatalf("ledger migrate with the worksheet filled in = %q; want the record past format 9, and the rewrite said to be a one-off", done)
	}
	if log := f.read(logFile); !strings.Contains(log, `"text":"Lee signed off specs/keys.md at commit `+f.spec[:7]+`.","commits":["`+f.spec+`"]`) ||
		!strings.Contains(log, `"text":"Built 1 Dec in `+f.code[:7]+`.","commits":["`+f.code+`"]`) ||
		!strings.Contains(log, `"evidence":["../docs/keys.md"],"commits":["`+at8+`"]`) {
		t.Errorf("the log reads\n%s\nwant the sign-off's text as it was, the sign-off's, the note's and the code's commits in full, and the doc left in evidence", log)
	}
	if _, err := os.Stat(filepath.Join(f.root, worksheet)); err == nil {
		t.Errorf("the migration left %s", worksheet)
	}
	if exclude := f.read(".git/info/exclude"); strings.Contains(exclude, "/"+worksheet) {
		t.Errorf("info/exclude reads %q once the migration is done, want the worksheet's rule taken out", exclude)
	}
	if staged := f.git("diff", "--cached", "--name-only"); staged != ".ledger.toml\n.ledger/record.jsonl\n" {
		t.Errorf("the migration staged %q, want the settings and the log, the worksheet staged by hand taken out", staged)
	}
	if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 9"); err != nil || out != "" {
		t.Fatalf("git commit of the migration = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
		t.Fatalf("git push of the migration = %v, %q; want the pre-push check to pass", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check", "--commit", at8); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit of the format 8 commit = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

// A line an earlier migration rewrote is suggested at the commit that held
// it before, as git blame looks past each commit that moved the format on.
func TestFormat9SuggestsTheCommitThatHeldALineBeforeAMigrationRewroteIt(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	write(t, filepath.Join(f.root, ".ledger.toml"), "format = 7\n")
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "code")
	read := line8("finding", `"id":"F1","area":"a","text":"The key is read at start.","known":"read","evidence":["../main.go"]`)
	write(t, filepath.Join(f.root, logFile), strings.Replace(read, `"known":"read",`, "", 1))
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "the record at format 7")
	held := f.commitID("HEAD")
	write(t, filepath.Join(f.root, ".ledger.toml"), "format = 8\n")
	write(t, filepath.Join(f.root, logFile), read)
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "migrate to format 8")

	f.mustLedger("migrate")

	if sheet := f.read(worksheet); !strings.Contains(sheet, "path = \"../main.go\"\nkind = \"\"\ncommits = [\""+held+"\"]\n") {
		t.Errorf("the worksheet reads %q, want the evidence's commits suggested as %s, which held the line before format 8's migration rewrote it", sheet, held)
	}
}

func TestACommitAfterTheMigrationToFormat9CantRewriteALineAgain(t *testing.T) {
	t.Parallel()
	f := atFormat8(t)
	f.mustLedger("migrate")
	f.fill()
	f.mustLedger("migrate")
	f.git("commit", "-q", "-m", "migrate to format 9")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), `"commits":["`+f.spec+`"]`, `"commits":["`+f.spec+`","`+f.code+`"]`, 1))
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "a commit more")

	if want := ".ledger/record.jsonl:1: changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back\n"; err == nil || out != want {
		t.Errorf("git commit of a line rewritten after the migration = %v, %q; want the pre-commit check to refuse it: %q", err, out, want)
	}
}

func TestAFormat8RecordWithNothingToJudgeMigratesToFormat9InOneRun(t *testing.T) {
	t.Parallel()
	f := before8(t)
	f.commitLog(f.signOff)

	stdout := f.mustLedger("migrate")

	if !strings.Contains(stdout, "format 9: rewrote 1 committed line in place, a one-off made for format 9 alone: 1 sign-off or scrapping gained the commit its text gives\n") {
		t.Errorf("ledger migrate = %q, want the sign-off given its commit in one run", stdout)
	}
	if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 9"); err != nil || out != "" {
		t.Errorf("git commit of the migration = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
}

// Each line git stores of an encrypted log is one sealed line, and git
// blame, which reads each version through the filter on a machine holding
// the key, finds the commit that first held each line, before it was
// sealed. A line the migration rewrites is sealed afresh as git stages it,
// the rest keeping what git stored.
func TestAnEncryptedFormat8RecordMigratesToFormat9ResealingWhatItRewrites(t *testing.T) {
	t.Parallel()
	f := atFormat8(t)
	plain := f.record
	f.mustLedger("key", "new", "lee")
	write(t, filepath.Join(f.root, ".ledger.toml"), "format = 10\n")
	f.mustLedger("encrypt", "on")
	write(t, filepath.Join(f.root, ".ledger.toml"), strings.Replace(f.read(".ledger.toml"), "format = 10", "format = 8", 1))
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "encrypted, at format 8")
	f.git("push", "-q", "--no-verify", "origin", "main")
	stored := f.storedLines(f.root, "HEAD", logFile)

	f.mustLedger("migrate")
	if sheet := f.read(worksheet); !strings.Contains(sheet, "commits = [\""+plain+"\"]") {
		t.Errorf("the worksheet reads %q, want the evidence's commits suggested as %s, which first held the finding's line", sheet, plain)
	}
	f.fill()
	f.mustLedger("migrate")

	now := f.storedLines(f.root, "", logFile)
	rewritten := []int{0, 2, 3}
	if len(now) != len(stored) || now[1] != stored[1] || slices.ContainsFunc(rewritten, func(i int) bool { return now[i] == stored[i] }) || !allStored(strings.Join(now, "\n")) {
		t.Errorf("git stages the log as\n%q\nwant every line sealed, the lines rewritten, 1, 3 and 4, sealed afresh, and line 2 as HEAD stored it\n%q", now, stored)
	}
	if log := f.read(logFile); !strings.Contains(log, `"commits":["`+f.spec+`"]`) {
		t.Errorf("the log reads %q, want the sign-off's commit in full", log)
	}
	if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 9"); err != nil || out != "" {
		t.Fatalf("git commit of the encrypted migration = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
		t.Errorf("git push of the encrypted migration = %v, %q; want the pre-push check to pass", err, out)
	}
}

// The push race: you migrate and commit, a teammate still at format 8
// pushes a line first, so your push is refused, and you pull. Either pull
// keeps the line your migration rewrote twice, as it was and as rewritten,
// as git's union rule keeps both: the hooks refuse it, saying how to mend
// it, and the log mended as they say passes them and pushes.
func TestAPullAcrossTheMigrationKeepingALineTwiceSaysHowToMendIt(t *testing.T) {
	tests := []struct {
		name, pull string
		// refused pulls, then runs the hook that refuses what the pull made.
		refused func(f toFormat9) (string, error)
		want    func(migration string) string
		// mended mends the log, lines, as the hook says, and commits it.
		mended func(f toFormat9, migration string, lines []string)
	}{
		{
			name: "by a merge", pull: "--no-rebase",
			refused: func(f toFormat9) (string, error) {
				return f.gitMay("pull", "-q", "--no-rebase", "--no-edit", "origin", "main")
			},
			want: func(string) string {
				return ".ledger/record.jsonl:2: is D1 as it was before format 9's one-off migration rewrote it, as line 1 holds it: " +
					"a merge or a rebase across the migration kept both; delete this line, keeping line 1\n"
			},
			mended: func(f toFormat9, _ string, lines []string) {
				write(f.t, filepath.Join(f.root, logFile), lines[0]+lines[2])
				f.git("add", logFile)
				f.git("commit", "-q", "--no-edit")
			},
		},
		{
			name: "by a rebase", pull: "--rebase",
			refused: func(f toFormat9) (string, error) {
				f.git("pull", "-q", "--rebase", "origin", "main")
				return f.gitMay("push", "-q", "origin", "main")
			},
			want: func(migration string) string {
				return ".ledger/record.jsonl:1: is D1 as it was before format 9's one-off migration rewrote it, as line 3 holds it: " +
					"a merge or a rebase across the migration kept both; a later commit can't mend it, so undo it and any after it before they're pushed, " +
					"keeping their changes, with git reset --soft '" + migration + "^', then move line 3 here, in place of this line, " +
					"so the rewritten line stands where the older stood, and commit again\n"
			},
			mended: func(f toFormat9, migration string, lines []string) {
				f.git("reset", "-q", "--soft", migration+"^")
				write(f.t, filepath.Join(f.root, logFile), lines[2]+lines[1])
				f.git("add", logFile)
				f.git("commit", "-q", "-m", "migrate to format 9")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := before8(t)
			f.commitLog(f.signOff)
			mate := filepath.Join(t.TempDir(), "mate")
			f.gitAt(f.root, "clone", "-q", "-b", "main", f.remote, mate)
			f.setUp(mate)
			theirs := line8("decision", `"id":"D2","area":"a","title":"Keys at start","text":"Keys are read at start."`)
			write(t, filepath.Join(mate, logFile), f.signOff+theirs)
			f.gitAt(mate, "commit", "-q", "--no-verify", "-am", "a decision at format 8")
			f.gitAt(mate, "push", "-q", "--no-verify", "origin", "main")
			f.mustLedger("migrate")
			f.git("commit", "-q", "-m", "migrate to format 9")
			if _, err := f.gitMay("push", "-q", "origin", "main"); err == nil {
				t.Fatal("git push of the migration behind the teammate's line passed, want it refused as behind")
			}

			out, err := tt.refused(f)

			migration := f.commitID("HEAD")
			if want := tt.want(migration); err == nil || !strings.Contains(out, want) {
				t.Fatalf("git pull %s, then the hooks = %v, %q; want them to refuse it, saying %q", tt.pull, err, out, want)
			}
			tt.mended(f, migration, strings.SplitAfter(f.read(logFile), "\n"))
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
				t.Errorf("git push of the log mended as the hooks say = %v, %q; want it through", err, out)
			}
			if log := f.pushedLog(); strings.Count(log, `"id":"D1"`) != 1 || !strings.Contains(log, `"commits":["`+f.spec+`"]`) || !strings.Contains(log, `"id":"D2"`) {
				t.Errorf("the log pushed reads\n%s\nwant D1 once, as rewritten, and the teammate's D2", log)
			}
		})
	}
}

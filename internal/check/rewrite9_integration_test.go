//go:build integration

package check

import (
	"reflect"
	"strings"
	"testing"
)

// format9 is a repository whose record is format 8, shared as main: the
// spec keys in a commit of its own, then a log of a sign-off of it and a
// finding read from code; and the lines of that log, as format 9's
// migration rewrites them, the commit giving the spec's.
type format9 struct {
	*repo
	spec                             string
	signOff, readCode                string
	signOffMigrated, readCodeMigrate string
}

func atFormat8(t *testing.T) format9 {
	t.Helper()
	r := newRepo(t, "format = 8\n")
	r.write(".ledger/specs/keys.md", "# Keys\n")
	r.commit()
	spec := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	f := format9{
		repo:     r,
		spec:     spec,
		signOff:  dec("D1", "text", q("Lee signed off specs/keys.md at commit "+spec[:7]+"."), "specs", `["keys"]`),
		readCode: finding("F1", "evidence", `["../main.go","history/old.md"]`),
	}
	f.signOffMigrated = dec("D1", "text", q("Lee signed off specs/keys.md at commit "+spec[:7]+"."), "specs", `["keys"]`, "commits", `["`+spec+`"]`)
	f.readCodeMigrate = finding("F1", "evidence", `["history/old.md"]`, "commits", `["`+spec+`"]`)
	r.write(logPath, f.signOff+f.readCode)
	r.commit()
	r.shareAsMain()
	return f
}

// migrate stages the record at format 9, its log log.
func (f format9) migrate(log string) {
	f.t.Helper()
	f.stage(".ledger.toml", "format = 9\n")
	f.stage(logPath, log)
}

func TestTheMigrationToFormat9MayRewriteCommittedLinesAsItAllows(t *testing.T) {
	f := atFormat8(t)
	f.migrate(f.signOffMigrated + f.readCodeMigrate)
	at8 := strings.TrimSpace(f.git("rev-parse", "HEAD"))

	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := f.problems(s); len(got) != 0 {
			t.Errorf("Check(%+v) of the migration = %+v, want no problems", s, got)
		}
	}
	f.commit()
	for _, s := range []Subject{Commit("HEAD"), Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: at8})} {
		if got := f.problems(s); len(got) != 0 {
			t.Errorf("Check(%+v) of the migration's commit, origin/main before it = %+v, want no problems", s, got)
		}
	}
	if got := f.problems(Commit(at8)); len(got) != 0 {
		t.Errorf("Check(commit %s) at format 8 = %+v, want no problems, read through the migrations", at8, got)
	}
}

func TestTheMigrationToFormat9MayChangeNothingElseOfACommittedLine(t *testing.T) {
	tests := []struct {
		name string
		log  func(f format9) string
		line int
	}{
		{
			"another field changed beside commits",
			func(f format9) string {
				return strings.Replace(f.signOffMigrated, "Lee signed off", "Lee signed it off", 1) + f.readCodeMigrate
			},
			1,
		},
		{
			"a line dropped",
			func(f format9) string { return f.readCodeMigrate },
			1,
		},
		{
			"a path in .ledger/ taken from evidence",
			func(f format9) string {
				return f.signOffMigrated + finding("F1", "commits", `["`+f.spec+`"]`)
			},
			2,
		},
		{
			"evidence gained",
			func(f format9) string {
				return f.signOffMigrated + finding("F1", "evidence", `["history/old.md","../b.go"]`, "commits", `["`+f.spec+`"]`)
			},
			2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := atFormat8(t)
			f.migrate(tt.log(f))

			got := f.problems(Index())

			if want := []Finding{{File: logPath, Line: tt.line, Text: headBroke}}; !reflect.DeepEqual(got, want) {
				t.Errorf("Check(index) = %+v, want %+v", got, want)
			}
		})
	}
}

func TestACommitAfterTheMigrationToFormat9MayNotRewriteALineAgain(t *testing.T) {
	f := atFormat8(t)
	f.migrate(f.signOffMigrated + finding("F1", "evidence", `["../main.go","history/old.md"]`))
	f.commit()
	f.shareAsMain()

	f.stage(logPath, f.signOffMigrated+f.readCodeMigrate)

	if got, want := f.problems(Index()), []Finding{{File: logPath, Line: 2, Text: headBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of a line rewritten after the migration = %+v, want %+v", got, want)
	}
}

// Until the migration is pushed, origin/main holds the record at format 8:
// each commit after the migration keeps it as the migration rewrote it.
func TestACommitAfterTheMigrationKeepsTheDefaultBranchAsTheMigrationRewroteIt(t *testing.T) {
	f := atFormat8(t)
	f.migrate(f.signOffMigrated + f.readCodeMigrate)
	f.commit()
	later := dec("D2", "title", q("later"))

	f.stage(logPath, f.signOffMigrated+f.readCodeMigrate+later)
	if got := f.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of a line added after the migration = %+v, want no problems", got)
	}
	f.commit()
	if got := f.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) after the migration = %+v, want no problems", got)
	}
	f.stage(logPath, f.signOffMigrated+finding("F1", "evidence", `["history/old.md"]`, "commits", `["`+f.spec+`","`+f.spec[:39]+`0"]`)+later)
	if got, want := f.problems(Index()), []Finding{{File: logPath, Line: 2, Text: headBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) rewriting a line again = %+v, want %+v", got, want)
	}
}

// A branch made before the migration merges it in: the lines the migration
// rewrote come in rewritten, and the branch's own stay as they are. Where
// git's union rule kept a line both rewritten and not, as where the
// branch's lines touch those the migration rewrote, the two entries share
// an id, and the merge is refused until the old line is taken out.
func TestABranchFromBeforeFormat9MergesTheMigrationIn(t *testing.T) {
	f := atFormat8(t)
	kept := dec("D3", "title", q("kept"))
	f.write(logPath, f.signOff+f.readCode+kept)
	f.commit()
	f.shareAsMain()
	f.git("checkout", "-q", "-b", "feature")
	branch := dec("D2", "title", q("branch"))
	f.write(logPath, f.signOff+f.readCode+kept+branch)
	f.commit()
	f.git("checkout", "-q", "main")
	f.migrate(f.signOffMigrated + f.readCodeMigrate + kept)
	f.commit()
	f.shareAsMain()
	f.git("checkout", "-q", "feature")

	f.git("merge", "-q", "--no-ff", "--no-commit", "main")

	if log := f.read(logPath); log != f.signOffMigrated+f.readCodeMigrate+kept+branch {
		t.Fatalf("the merge's log reads %q, want the migration's lines, then the branch's", log)
	}
	if got := f.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of the migration merged into a branch from before it = %+v, want no problems", got)
	}
}

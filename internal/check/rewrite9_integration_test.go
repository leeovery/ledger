//go:build integration

package check

import (
	"fmt"
	"reflect"
	"slices"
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

// migrate stages the record moved across format 9, to the format this
// Ledger writes, its log log.
func (f format9) migrate(log string) {
	f.t.Helper()
	f.stage(".ledger.toml", "format = 10\n")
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

// A line written afresh with nothing gained or lost is no rewrite.
func TestTheMigrationToFormat9MayNotRewriteALinesFormAlone(t *testing.T) {
	tests := []struct {
		name string
		line func(f format9) string
	}{
		{"its fields reordered", func(f format9) string {
			return `{"id":"F1",` + strings.Replace(f.readCode, `"id":"F1",`, "", 1)[1:]
		}},
		{"spaced otherwise", func(f format9) string { return strings.Replace(f.readCode, `,"text"`, `, "text"`, 1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := atFormat8(t)
			f.migrate(f.signOffMigrated + tt.line(f))

			got := f.problems(Index())

			if want := []Finding{{File: logPath, Line: 2, Text: headBroke}}; !reflect.DeepEqual(got, want) {
				t.Errorf("Check(index) = %+v, want %+v", got, want)
			}
		})
	}
}

// Once the migration is committed, the same rewrite of a line it left is
// refused in every later commit, however the commit is checked: before or
// after the default branch holds the migration, and pushed to it or not.
func TestACommitAfterTheMigrationToFormat9MayNotRewriteALineAgain(t *testing.T) {
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("the default branch holding the migration, %t", shared), func(t *testing.T) {
			f := atFormat8(t)
			f.migrate(f.signOffMigrated + f.readCode)
			f.commit()
			if shared {
				f.shareAsMain()
			}
			main := strings.TrimSpace(f.git("rev-parse", "origin/main"))

			f.stage(logPath, f.signOffMigrated+f.readCodeMigrate)
			if got, want := f.problems(Index()), []Finding{{File: logPath, Line: 2, Text: headBroke}}; !reflect.DeepEqual(got, want) {
				t.Errorf("Check(index) of a line rewritten after the migration = %+v, want %+v", got, want)
			}
			f.git("commit", "-qm", "later", "--no-verify")
			want := []Finding{{File: logPath, Line: 2, Text: mainBroke}}
			for _, s := range []Subject{Commit("HEAD"), Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: main}), Since("HEAD", main)} {
				if got := f.problems(s); !reflect.DeepEqual(got, want) {
					t.Errorf("Check(%+v) of a commit rewriting a line after the migration = %+v, want %+v", s, got, want)
				}
			}
		})
	}
}

// The move from format 9 to a later one is no migration across format 9: it
// may rewrite no line, not even as format 9's would have.
func TestTheMoveFromFormat9MayRewriteNoLine(t *testing.T) {
	f := atFormat8(t)
	f.stage(".ledger.toml", "format = 9\n")
	f.stage(logPath, f.signOffMigrated+f.readCode)
	f.commit()

	f.migrate(f.signOffMigrated + f.readCode)
	if got := f.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of the format moved on from 9 alone = %+v, want no problems", got)
	}
	f.migrate(f.signOffMigrated + f.readCodeMigrate)
	if got, want := f.problems(Index()), []Finding{{File: logPath, Line: 2, Text: headBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of the format moved on from 9, a line rewritten = %+v, want %+v", got, want)
	}
}

// A commit moving the format back to 8, and the next moving it on again,
// make no second migration: that commit may rewrite no line, and the one
// moving the format back is refused.
func TestOnlyTheFirstCommitToMoveTheRecordAcrossFormat9MayRewriteALine(t *testing.T) {
	f := atFormat8(t)
	f.migrate(f.signOffMigrated + f.readCode)
	f.commit()
	f.write(".ledger.toml", "format = 8\n")
	f.git("commit", "-qam", "back", "--no-verify")
	f.write(".ledger.toml", "format = 10\n")
	f.write(logPath, f.signOffMigrated+f.readCodeMigrate)
	f.git("commit", "-qam", "on again", "--no-verify")

	if got, want := f.problems(Commit("HEAD")), []Finding{{File: logPath, Line: 2, Text: mainBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) moving the format on again = %+v, want %+v", got, want)
	}
	back := []Finding{
		{File: ".ledger.toml", Text: "moves the record's format back, from 10 to 8: a format only ever moves on, as ledger migrate moves it; put format = 10 back"},
		{File: logPath, Line: 1, Text: mainBroke},
	}
	if got := f.problems(Commit("HEAD~1")); !reflect.DeepEqual(got, back) {
		t.Errorf("Check(commit HEAD~1) moving the format back, holding the migration's line at format 8 = %+v, want %+v", got, back)
	}
}

// A migration on another branch, or a tag or a remote's, is none of this
// branch's: it neither stands in for the migration here, nor lets a commit
// after this branch's own migration rewrite a line as it did.
func TestAMigrationOnAnotherBranchIsNoneOfThisOnes(t *testing.T) {
	f := atFormat8(t)
	f.git("checkout", "-q", "-b", "try")
	f.migrate(f.signOffMigrated + f.readCodeMigrate)
	f.commit()
	f.git("checkout", "-q", "main")
	f.migrate(f.signOffMigrated + f.readCode)

	if got := f.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of the migration, another on try = %+v, want no problems", got)
	}
	f.git("commit", "-qm", "migrate", "--no-verify")
	if got := f.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) of the migration, another on try = %+v, want no problems", got)
	}
	f.write(logPath, f.signOffMigrated+f.readCodeMigrate)
	f.git("commit", "-qam", "later", "--no-verify")
	want := []Finding{{File: logPath, Line: 2, Text: mainBroke}}
	if got := f.problems(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) rewriting a line as try's migration did = %+v, want %+v", got, want)
	}
	f.git("branch", "-D", "try")
	if got := f.problems(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) rewriting a line as try's migration did, try deleted = %+v, want %+v", got, want)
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
// rewrote come in rewritten, and the branch's own stay as they are.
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

// The merge is no migration: a line of the branch's own keeps its evidence
// as written, as the migration it merges never rewrote it.
func TestAMergeOfTheMigrationMayNotRewriteTheBranchsOwnLines(t *testing.T) {
	f := atFormat8(t)
	kept := dec("D3", "title", q("kept"))
	f.write(logPath, f.signOff+f.readCode+kept)
	f.commit()
	f.shareAsMain()
	f.git("checkout", "-q", "-b", "feature")
	own := finding("F2", "evidence", `["../b.go"]`)
	f.write(logPath, f.signOff+f.readCode+kept+own)
	f.commit()
	f.git("checkout", "-q", "main")
	f.migrate(f.signOffMigrated + f.readCodeMigrate + kept)
	f.commit()
	f.shareAsMain()
	f.git("checkout", "-q", "feature")
	f.git("merge", "-q", "--no-ff", "--no-commit", "main")

	if got := f.problems(Index()); len(got) != 0 {
		t.Fatalf("Check(index) of the merge as git made it = %+v, want no problems", got)
	}
	f.stage(logPath, f.signOffMigrated+f.readCodeMigrate+kept+finding("F2", "commits", `["`+f.spec+`"]`))
	want := []Finding{{File: logPath, Line: 4, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}
	if got := f.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of the merge rewriting the branch's own line = %+v, want %+v", got, want)
	}
}

// A teammate's worksheet, written while the record waited at format 8, is
// left over once a pull brings the migration in: reported, never refused.
func TestALeftoverWorksheetAtFormat9IsReported(t *testing.T) {
	f := atFormat8(t)
	f.migrate(f.signOffMigrated + f.readCodeMigrate)
	f.commit()
	f.write(".ledger/migrate-9.toml", "# written while the record waited\n")
	f.write(".git/info/exclude", "/.ledger/migrate-9.toml\n")
	leftover := Finding{File: ".ledger/migrate-9.toml", Text: "is left over from format 9's one-off migration, which is done: delete it"}

	r := f.check(WorkingTree())

	if len(r.Problems) != 0 || !slices.Contains(r.Reports, leftover) {
		t.Errorf("Check(working tree) = problems %+v, reports %+v; want none, and %+v reported", r.Problems, r.Reports, leftover)
	}
	if r := f.check(Index()); slices.Contains(r.Reports, leftover) {
		t.Errorf("Check(index) reports %+v, want nothing of a worksheet git doesn't hold", r.Reports)
	}
}

// Where a branch made before the migration added lines right after those
// the migration rewrote, git's union rule keeps each such line twice, as it
// was and as rewritten, whichever way the merge runs: each older one is
// refused, with how to keep the rewritten one where the older stood, and
// nothing else is said; the merge mended so passes.
func TestAMergeKeepingALineAsItWasAndAsRewrittenSaysToKeepTheRewrittenOne(t *testing.T) {
	const twice = "is %s as it was before format 9's one-off migration rewrote it, as line %d holds it: a merge or a rebase across the migration kept both; "
	const move = "move line %d here, in place of this line, so the rewritten line stands where the older stood"
	tests := []struct {
		name, into, from string
		want             []Finding
	}{
		{
			"the migration merged into the branch", "feature", "main",
			[]Finding{
				{File: logPath, Line: 1, Text: fmt.Sprintf(twice+move, "D1", 4, 4)},
				{File: logPath, Line: 2, Text: fmt.Sprintf(twice+move, "F1", 5, 5)},
			},
		},
		{
			"the branch merged into the migration", "main", "feature",
			[]Finding{
				{File: logPath, Line: 3, Text: fmt.Sprintf(twice, "D1", 1) + "delete this line, keeping line 1"},
				{File: logPath, Line: 4, Text: fmt.Sprintf(twice, "F1", 2) + "delete this line, keeping line 2"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := atFormat8(t)
			f.git("checkout", "-q", "-b", "feature")
			own := dec("D2", "title", q("branch"))
			f.write(logPath, f.signOff+f.readCode+own)
			f.commit()
			f.git("checkout", "-q", "main")
			f.migrate(f.signOffMigrated + f.readCodeMigrate)
			f.commit()
			f.shareAsMain()
			f.git("checkout", "-q", tt.into)
			f.git("merge", "-q", "--no-ff", "--no-commit", tt.from)
			if log := f.read(logPath); strings.Count(log, `"id":"D1"`) != 2 {
				t.Fatalf("git's merge reads\n%s\nwant D1 kept twice, as it was and as rewritten", log)
			}

			if got := f.problems(Index()); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check(index) of the merge as git made it = %+v, want %+v", got, tt.want)
			}
			f.stage(logPath, f.signOffMigrated+f.readCodeMigrate+own)
			if got := f.problems(Index()); len(got) != 0 {
				t.Errorf("Check(index) of the merge mended as it says = %+v, want no problems", got)
			}
		})
	}
}

// A note gains commits in the migration as a decision does, and a merge
// keeping it twice, as it was and as rewritten, is named so too, though a
// note's id is its decision's and the log replays: nothing else is said,
// as "put HEAD's text back" would drop the rewritten note.
func TestAMergeKeepingANoteAsItWasAndAsRewrittenSaysToKeepTheRewrittenOne(t *testing.T) {
	const twice = "is the note on D2 as it was before format 9's one-off migration rewrote it, as line %d holds it: a merge or a rebase across the migration kept both; "
	tests := []struct {
		name, into, from string
		want             Finding
	}{
		{
			"the migration merged into the branch", "feature", "main",
			Finding{File: logPath, Line: 2, Text: fmt.Sprintf(twice, 4) + "move line 4 here, in place of this line, so the rewritten line stands where the older stood"},
		},
		{
			"the branch merged into the migration", "main", "feature",
			Finding{File: logPath, Line: 3, Text: fmt.Sprintf(twice, 2) + "delete this line, keeping line 2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, "format = 8\n")
			r.write(".ledger/specs/keys.md", "# Keys\n")
			r.commit()
			built := strings.TrimSpace(r.git("rev-parse", "HEAD"))
			decided := dec("D2", "title", q("built"))
			note := change("note", "id", q("D2"), "text", q("Built in "+built[:7]+"."))
			migrated := change("note", "id", q("D2"), "text", q("Built in "+built[:7]+"."), "commits", `["`+built+`"]`)
			r.write(logPath, decided+note)
			r.commit()
			r.shareAsMain()
			r.git("checkout", "-q", "-b", "feature")
			own := dec("D3", "title", q("branch"))
			r.write(logPath, decided+note+own)
			r.commit()
			r.git("checkout", "-q", "main")
			r.stage(".ledger.toml", "format = 10\n")
			r.stage(logPath, decided+migrated)
			r.commit()
			r.shareAsMain()
			r.git("checkout", "-q", tt.into)
			r.git("merge", "-q", "--no-ff", "--no-commit", tt.from)

			if got := r.problems(Index()); !reflect.DeepEqual(got, []Finding{tt.want}) {
				t.Errorf("Check(index) of the merge as git made it, log\n%s\n= %+v, want it alone: %+v", r.read(logPath), got, tt.want)
			}
			r.stage(logPath, decided+migrated+own)
			if got := r.problems(Index()); len(got) != 0 {
				t.Errorf("Check(index) of the merge mended as it says = %+v, want no problems", got)
			}
		})
	}
}

// A merge of more than one branch at once, as git's octopus merge makes,
// keeps only the first branch's lines in the lineage, so a line only the
// next held could change unseen: it is refused, whatever it holds.
func TestAMergeOfMoreThanOneBranchAtOnceIsRefused(t *testing.T) {
	r := newRepo(t, plainSettings)
	base := dec("D1", "title", q("base"))
	r.write(logPath, base)
	r.commit()
	r.shareAsMain()
	r.git("checkout", "-q", "-b", "two")
	r.write(".ledger/two.md", "two\n")
	r.commit()
	r.git("checkout", "-q", "-b", "three", "main")
	r.write(logPath, base+dec("D3", "title", q("three's own")))
	r.commit()
	r.git("checkout", "-q", "main")
	r.write(".ledger/one.md", "one\n")
	r.commit()
	octopus := []Finding{{Text: "this merge joins 3 commits, and Ledger's check follows a merge's two sides, never more, so a line only another side holds " +
		"could change unseen; undo it with git merge --abort, then merge one branch at a time"}}

	r.git("merge", "-q", "--no-ff", "--no-commit", "two", "three")

	for _, s := range []Subject{Index(), WorkingTree()} {
		if got := r.problems(s); !reflect.DeepEqual(got, octopus) {
			t.Errorf("Check(%+v) of a merge of two branches at once = %+v, want %+v", s, got, octopus)
		}
	}
	r.git("merge", "--abort")
	r.git("merge", "-q", "--no-ff", "--no-commit", "three")
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of a merge of one branch = %+v, want no problems", got)
	}
}

// A merge never makes the migration: a merge under way whose sides are both
// before format 9 may rewrite no line, though the index moves across format 9.
func TestAMigrationMadeInAMergeIsRefused(t *testing.T) {
	f := atFormat8(t)
	f.git("checkout", "-q", "-b", "side")
	f.write(".ledger/side.md", "side\n")
	f.commit()
	f.git("checkout", "-q", "main")
	f.write(".ledger/main.md", "main\n")
	f.commit()
	f.git("merge", "-q", "--no-ff", "--no-commit", "side")
	f.migrate(f.signOffMigrated + f.readCodeMigrate)

	got := f.problems(Index())

	if want := "changes what HEAD holds: " + logKept + "; put HEAD's text back"; len(got) == 0 || got[0].Text != want {
		t.Errorf("Check(index) of a migration made mid-merge = %+v, want the rewrite refused: %q", got, want)
	}
}

// twoMigrations is a repository at format 8 whose note on D2 two branches,
// feature and second, each migrated across format 9, naming a commit of their
// own, main shared at format 8 unless it is second.
func twoMigrations(t *testing.T, second string) *repo {
	t.Helper()
	r := newRepo(t, "format = 8\n")
	r.write(".ledger/specs/keys.md", "# Keys\n")
	r.commit()
	specAt := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.write("main.go", "package main\n")
	r.commit()
	codeAt := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	decided := dec("D2", "title", q("built"))
	r.write(logPath, decided+change("note", "id", q("D2"), "text", q("Built.")))
	r.commit()
	r.shareAsMain()
	for _, migrated := range [][2]string{{"feature", specAt}, {second, codeAt}} {
		r.git("checkout", "-q", "-B", migrated[0], "main")
		r.stage(".ledger.toml", "format = 10\n")
		r.stage(logPath, decided+change("note", "id", q("D2"), "text", q("Built."), "commits", `["`+migrated[1]+`"]`))
		r.commit()
	}
	if second == "main" {
		r.shareAsMain()
	}
	return r
}

// migratedTwice is what a check says of a merge of two branches that each
// ran format 9's migration, undone as undo says.
func migratedTwice(undo string) []Finding {
	return []Finding{{File: logPath, Line: 3, Text: "is the note on D2 rewritten otherwise than line 2 rewrote it: two branches each ran format 9's one-off migration, " +
		"which isn't supported; " + undo + ", then start the branch again from the default branch"}}
}

// Two branches that each ran format 9's migration, answering a note two
// ways, merge keeping both rewrites: that is refused, whichever way the
// merge runs and whether or not one is the default branch, and undoing
// the merge leaves nothing to report.
func TestAMergeOfTwoBranchesThatEachMigratedIsRefused(t *testing.T) {
	tests := []struct {
		name, second, into, from string
	}{
		{"main merged into the branch", "main", "feature", "main"},
		{"the branch merged into main", "main", "main", "feature"},
		{"neither the default branch", "other", "feature", "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := twoMigrations(t, tt.second)
			r.git("checkout", "-q", tt.into)

			r.git("merge", "-q", "--no-ff", "--no-commit", tt.from)

			want := migratedTwice("undo the merge with git merge --abort")
			if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
				t.Errorf("Check(index) of the merge, log\n%s\n= %+v, want %+v", r.read(logPath), got, want)
			}
			r.git("merge", "--abort")
			if got := r.problems(Index()); len(got) != 0 {
				t.Errorf("Check(index) once the merge is undone = %+v, want no problems", got)
			}
		})
	}
}

// The merge's hook runs before git writes MERGE_HEAD, and says the same:
// the merge is staged as git stages it then.
func TestAMergeOfTwoBranchesThatEachMigratedIsRefusedByItsHook(t *testing.T) {
	r := twoMigrations(t, "main")
	r.git("checkout", "-q", "feature")
	r.git("merge", "-q", "--no-ff", "--no-commit", "main")
	merged := r.read(logPath)
	r.git("merge", "--abort")
	r.stage(logPath, merged)

	if got, want := r.problems(Merge()), migratedTwice("undo the merge with git merge --abort"); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(merge) = %+v, want %+v", got, want)
	}
}

// A merge of two branches that each ran the migration, committed unchecked,
// is undone before it's pushed: as a commit, by the commit mend.
func TestACommittedMergeOfTwoBranchesThatEachMigratedIsRefused(t *testing.T) {
	r := twoMigrations(t, "main")
	r.git("checkout", "-q", "feature")
	r.git("merge", "-q", "--no-ff", "-m", "both", "main")
	merge := r.commitID("HEAD")

	if got, want := r.problems(WorkingTree()), migratedTwice("undo the merge that joined them before it's pushed"); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(working tree) = %+v, want %+v", got, want)
	}
	if got, want := r.problems(Commit(merge)), migratedTwice(undoCommit(merge)); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(%s) = %+v, want %+v", merge, got, want)
	}
}

// A default branch that already holds both rewrites, merged before they
// were refused, holds them for good: no mend can change what it holds, so
// they aren't refused.
func TestTwoMigrationsTheDefaultBranchHoldsAreNotRefused(t *testing.T) {
	r := twoMigrations(t, "main")
	r.git("merge", "-q", "--no-ff", "-m", "both", "feature")
	r.shareAsMain()

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of the default branch holding both rewrites = %+v, want no problems", got)
	}
}

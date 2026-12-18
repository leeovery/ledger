package check

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

// The commits the tests' repository holds: signed holds the spec keys, and
// code holds no spec. gone is one it doesn't hold.
const (
	signed = "5f824a1c0ffee0d4e5a6b7c8d9e0f1a2b3c4d5e6"
	code   = "db8cbf3feedface4e5a6b7c8d9e0f1a2b3c4d5e6"
	gone   = "1bfe740deadbeef4e5a6b7c8d9e0f1a2b3c4d5e6"
)

const shallowAsked = "rev-parse --is-shallow-repository"

// holdingCommits is a repository, no shallow clone, holding signed, with
// the spec keys, live, and code, with code alone.
func holdingCommits() *gittest.Runner {
	return gittest.New().Stdout(shallowAsked, "false\n").
		Tree(signed, map[string]string{".ledger/specs/keys.md": "# Keys\n"}).
		Tree(code, map[string]string{"main.go": "package main\n"})
}

// judgeIn is what judge finds of tree, held as a commit, in a repository
// git answers as fake does.
func judgeIn(t *testing.T, tree fstest.MapFS, fake *gittest.Runner) judged {
	t.Helper()
	j, err := judge(t.Context(), inCommitOf(newProject(t, plainSettings), tree, fake))
	if err != nil {
		t.Fatalf("judge() error = %v", err)
	}
	return j
}

// withSpec is a tree holding the log of these lines, and the spec keys.
func withSpec(log ...string) fstest.MapFS {
	return ledgerTree(log, ".ledger/specs/keys.md", "# Keys\n")
}

func TestJudgeReportsACommitTheRepositoryDoesntHoldNeverRefusingIt(t *testing.T) {
	commits := `["` + code + `","` + gone + `"]`
	got := judgeIn(t, withSpec(
		dec("D1", "commits", commits),
		change("note", "id", q("D1"), "text", q("built"), "commits", commits),
		dec("D2", "commits", commits),
		dec("D3", "replaces", `["D2"]`, "reason", q("changed-mind")),
	), holdingCommits())

	unheld := notHeld(gone)
	want := []Finding{{File: logPath, Line: 1, Text: unheld}, {File: logPath, Line: 2, Text: unheld}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v; want no problems, and reports %+v: D1 and its note, in force, alone", got.problems, got.reports, want)
	}
}

// A sign-off's commit must hold its spec, and a scrapping's, replacing a
// sign-off, the spec that sign-off signed off; a decision resting on the
// spec names its code by commits, which may predate it, and is reported
// nothing.
func TestJudgeReportsASignOffsOrAScrappingsCommitHoldingNoneOfItsSpecs(t *testing.T) {
	got := judgeIn(t, withSpec(
		dec("D1", "title", q("Sign off specs/keys.md"), "specs", `["keys"]`, "commits", `["`+signed+`","`+code+`"]`),
		dec("D2", "title", q("Keys at start"), "specs", `["keys"]`, "commits", `["`+code+`"]`),
		dec("D3", "title", q("Sign off specs/keys.md"), "specs", `["keys"]`, "commits", `["`+signed+`"]`),
		dec("D4", "title", q("No keys"), "text", q("Nothing is keyed. specs/keys.md is scrapped."), "replaces", `["D3"]`, "reason", q("changed-mind"),
			"commits", `["`+code+`"]`),
	), holdingCommits())

	holdsNone := " holds none of the specs the decision signs off or scraps: it holds no specs/keys.md or specs/built/keys.md"
	want := []Finding{{File: logPath, Line: 1, Text: "commits " + code + holdsNone}, {File: logPath, Line: 4, Text: "commits " + code + holdsNone}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v; want no problems, and reports %+v: the sign-off's and the scrapping's alone", got.problems, got.reports, want)
	}
}

// In a shallow clone, git is asked nothing of any commit: a commit it lacks
// may be one older than the clone fetched.
// A log that doesn't replay can't say what is in force, so even a replaced
// entry's commits are tested.
func TestJudgeTestsEveryEntrysCommitsWhereTheRecordDoesNotReplay(t *testing.T) {
	got := judgeIn(t, withSpec(
		dec("D1", "commits", `["`+gone+`"]`),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
		change("assign", "ids", `["Q9"]`, "for", q(lee)),
	), holdingCommits())

	want := Finding{File: logPath, Line: 1, Text: notHeld(gone)}
	if !slices.Contains(got.reports, want) {
		t.Errorf("judge() with a log that won't replay = reports %+v, want %+v among them", got.reports, want)
	}
}

func TestJudgeInAShallowCloneReportsOnceThatItCantTestCommits(t *testing.T) {
	fake := gittest.New().Stdout(shallowAsked, "true\n")
	got := judgeIn(t, withSpec(
		dec("D1", "specs", `["keys"]`, "commits", `["`+gone+`"]`),
		finding("F1", "commits", `["`+code+`"]`),
	), fake)

	want := []Finding{{File: logPath, Text: shallowClone}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() in a shallow clone = problems %+v, reports %+v; want only %+v", got.problems, got.reports, want)
	}
}

// Where only entries out of force name commits, none is tested, so a
// shallow clone, which can't test them, says nothing.
func TestJudgeAsksGitNothingWhereNoEntryInForceNamesACommit(t *testing.T) {
	tests := []struct {
		name string
		log  []string
	}{
		{"no entry naming a commit", []string{dec("D1", "specs", `["keys"]`)}},
		{"only a replaced one naming one", []string{dec("D1", "commits", `["`+gone+`"]`), dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind"))}},
		{"only a commit not in its form, which Places refuses", []string{dec("D1", "commits", `["5f824a1"]`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Stdout(shallowAsked, "true\n")

			got := judgeIn(t, withSpec(tt.log...), fake)

			if ran := fake.Ran(); len(ran) != 0 || len(slices.DeleteFunc(got.reports, func(f Finding) bool { return f.Line != 0 })) != 0 {
				t.Errorf("judge() = reports %+v, running git %+v; want neither", got.reports, ran)
			}
		})
	}
}

// However many entries name commits, git is asked of them in one run.
func TestJudgeAsksGitOfEveryCommitInOneRun(t *testing.T) {
	fake := holdingCommits()
	commits := `["` + signed + `","` + code + `"]`

	judgeIn(t, withSpec(dec("D1", "specs", `["keys"]`, "commits", commits), dec("D2", "commits", commits), finding("F1", "commits", commits)), fake)

	var asked []string
	for _, c := range fake.Ran() {
		asked = append(asked, strings.Join(c.Args, " "))
	}
	if want := []string{shallowAsked, "cat-file --batch-check"}; !slices.Equal(asked, want) {
		t.Errorf("judge() ran git %q, want %q", asked, want)
	}
}

// Where git fails to answer, as a partial clone offline fetching a spec
// does, the check reports it once and passes: commits never block.
func TestJudgeReportsOnceThatGitCouldntTestTheCommitsAndPasses(t *testing.T) {
	fake := gittest.New().Stdout(shallowAsked, "false\n").Seed("cat-file --batch-check",
		git.Result{Stderr: []byte("fatal: unable to access 'https://example.com/r.git/': Could not resolve host\n")}, &gittest.ExitError{Code: 128})

	got := judgeIn(t, withSpec(dec("D1", "specs", `["keys"]`, "commits", `["`+signed+`"]`), finding("F1", "commits", `["`+gone+`"]`)), fake)

	want := []Finding{{File: logPath, Text: "the commits the record names couldn't be tested: git cat-file: " +
		"fatal: unable to access 'https://example.com/r.git/': Could not resolve host"}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() as git fails = problems %+v, reports %+v; want no problems, and only %+v", got.problems, got.reports, want)
	}
}

// notHeld is what the check reports of commits c, a commit the repository
// doesn't hold: with the move that maps it to the commit a history rewrite
// put in its place.
func notHeld(c string) string {
	return "commits " + c + " names a commit this repository doesn't hold: if a history rewrite replaced it, record the move to the commit " +
		"that took its place, with said as the heading of today's session file where the rewrite is talked of: " +
		`ledger add {"type":"moved","by":"Claude","said":"<heading>","commit":"` + c + `","to":"<new commit>"}`
}

package check

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git/gittest"
)

// The commits the tests' repository holds: signed holds the spec keys, and
// code holds no spec. gone is one it doesn't hold.
const (
	signed = "5f824a1c0ffee0d4e5a6b7c8d9e0f1a2b3c4d5e6"
	code   = "db8cbf3feedface4e5a6b7c8d9e0f1a2b3c4d5e6"
	gone   = "1bfe740deadbeef4e5a6b7c8d9e0f1a2b3c4d5e6"
)

const (
	shallowAsked = "rev-parse --is-shallow-repository"
	verify       = "rev-parse --verify --quiet --end-of-options "
)

// holdingCommits is a repository, no shallow clone, holding signed and
// code, and of the files in them the spec keys, live, in signed alone.
func holdingCommits() *gittest.Runner {
	fake := gittest.New().Stdout(shallowAsked, "false\n").Exit(verify+gone+"^{commit}", 1)
	for _, c := range []string{signed, code} {
		fake.Stdout(verify+c+"^{commit}", c+"\n").Exit(verify+c+":.ledger/specs/built/keys.md", 1)
	}
	return fake.Stdout(verify+signed+":.ledger/specs/keys.md", "a1b2\n").Exit(verify+code+":.ledger/specs/keys.md", 1)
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

	unheld := "commits " + gone + " names a commit this repository doesn't hold"
	want := []Finding{{File: logPath, Line: 1, Text: unheld}, {File: logPath, Line: 2, Text: unheld}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v; want no problems, and reports %+v: D1 and its note, in force, alone", got.problems, got.reports, want)
	}
}

func TestJudgeReportsADecisionsCommitHoldingNoneOfItsSpecs(t *testing.T) {
	got := judgeIn(t, withSpec(dec("D1", "specs", `["keys"]`, "commits", `["`+signed+`","`+code+`"]`)), holdingCommits())

	want := []Finding{{File: logPath, Line: 1, Text: "commits " + code + " holds none of the decision's specs: it holds no specs/keys.md or specs/built/keys.md"}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v; want no problems, and reports %+v", got.problems, got.reports, want)
	}
}

// In a shallow clone, git is asked nothing of any commit: a commit it lacks
// may be one older than the clone fetched.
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

func TestJudgeAsksGitNothingWhereNoEntryNamesACommit(t *testing.T) {
	fake := gittest.New()

	judgeIn(t, withSpec(dec("D1", "specs", `["keys"]`)), fake)

	if ran := fake.Ran(); len(ran) != 0 {
		t.Errorf("judge() of a record naming no commit ran git %+v, want nothing", ran)
	}
}

package check

import (
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git/gittest"
)

// problems are what judge refuses in tree for a project owned by Lee.
func problems(t *testing.T, tree fstest.MapFS) []Finding {
	t.Helper()
	return judgeAll(t, tree).problems
}

// judgeAll is what judge finds in tree for a project owned by Lee.
func judgeAll(t *testing.T, tree fstest.MapFS) judged {
	t.Helper()
	j, err := judge(t.Context(), inCommit(newProject(t, leeOwns), tree))
	if err != nil {
		t.Fatalf("judge() error = %v", err)
	}
	return j
}

func TestJudgePassesASoundRecord(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "sources", `["R6"]`, "evidence", `["research/06-willow.md","../code/","~/data/x","https://example.com/x"]`),
		question("Q1", "relies_on", `["D1"]`),
		change("answer", "id", q("Q1"), "decision", q("D1")),
	}, "code/main.go", "package main\n")

	if got := judgeAll(t, tree); len(got.problems) != 0 || len(got.reports) != 0 {
		t.Errorf("judge() = problems %+v, reports %+v; want neither", got.problems, got.reports)
	}
}

func TestJudgeHoldsOnlyTheSubjectsOwnLinesToThePeopleNow(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "by", q("Natasha")),
		question("Q1", "for", q("Natasha")),
		dec("D2", "by", q("Claude")),
		dec("D3", "by", q("Natasha")),
		question("Q2", "for", q("Natasha")),
	})
	v := inCommit(newProject(t, leeOwns), tree)
	v.newFrom = 3

	got, err := judge(t.Context(), v)

	want := []Finding{
		{File: logPath, Line: 4, Text: `by must be one of Lee, Claude or Dalia, not "Natasha"`},
		{File: logPath, Line: 5, Text: `for must be one of Lee, Claude or Dalia, not "Natasha"`},
	}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v", got.problems, err, want)
	}
}

func TestJudgeNamesALineThatIsNotAnEntryAndReadsNoFurther(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), "{\"type\":\"decision\"\n", dec("D3", "related", `["D9"]`)})

	got := problems(t, tree)

	want := []Finding{{File: logPath, Line: 2, Text: "not JSON: it ends before the object does"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v,\nwant %+v", got, want)
	}
}

func TestJudgePointsTwoEntriesWithOneIDToRenumber(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2"), dec("D2")})

	got := problems(t, tree)

	want := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2; after a rebase, ledger renumber gives the branch's own entries the next free ids"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v,\nwant %+v", got, want)
	}
}

func TestJudgeSaysRenumberNeedsADefaultBranchWhereGitNamesNone(t *testing.T) {
	v := inCommit(newProject(t, leeOwns), ledgerTree([]string{dec("D1"), dec("D2"), dec("D2")}))
	v.repo.Runner = gittest.New().Stdout("remote", "fork\n").
		Exit("symbolic-ref --quiet --short refs/remotes/fork/HEAD", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/remotes/fork/main^{commit}", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/remotes/fork/master^{commit}", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/master^{commit}", 1).
		Stdout("rev-parse --verify --quiet --end-of-options HEAD^{commit}", "2222222222222222222222222222222222222222\n")

	got, err := judge(t.Context(), v)

	want := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2; after a rebase, ledger renumber gives the branch's own entries the next free ids; " +
		"Ledger can't find the default branch, which renumber needs: it looked for fork's HEAD, main and master, on fork and in this clone, and found none; " +
		"where this clone lacks the branch, fetch it with git fetch fork <branch>:refs/remotes/fork/<branch>, then name it with git remote set-head fork <branch>"}}
	if err != nil || !reflect.DeepEqual(got.problems, want) || len(got.reports) != 0 {
		t.Errorf("judge() = problems %+v, reports %+v, %v;\nwant %+v and no report", got.problems, got.reports, err, want)
	}
}

func TestJudgeReportsTwoEntriesWithOneIDWhileARebaseIsUnderWay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2"), dec("D2", "said", q("nowhere"))})

	got, err := judge(t.Context(), midRebase(inCommit(newProject(t, leeOwns), tree)))

	wantProblems := []Finding{{File: logPath, Line: 3, Text: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "nowhere"`}}
	wantReports := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2: a rebase is under way, and once it has finished, " +
		"ledger renumber gives the branch's own entries the next free ids"}}
	if err != nil || !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() mid-rebase = problems %+v, reports %+v, %v;\nwant %+v and %+v", got.problems, got.reports, err, wantProblems, wantReports)
	}
}

func TestJudgeRefusesAReplayFailureThatIsNoDuplicateWhileARebaseIsUnderWay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2", "replaces", `["D9"]`, "reason", q("new-fact"))})

	got, err := judge(t.Context(), midRebase(inCommit(newProject(t, leeOwns), tree)))

	if err != nil || len(got.problems) != 1 || got.problems[0].Line != 2 || len(got.reports) != 0 {
		t.Errorf("judge() mid-rebase of a replace naming nothing = problems %+v, reports %+v, %v; want it refused on line 2",
			got.problems, got.reports, err)
	}
}

// Mid-rebase, the first duplicate stops the replay, so a failure after it
// goes unseen until the rebase has finished and renumber has run, when the
// tip is judged in full.
func TestJudgeStopsAtTheFirstDuplicateWhileARebaseIsUnderWay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2"), dec("D2"), dec("D3", "replaces", `["D9"]`, "reason", q("new-fact"))})
	p := newProject(t, leeOwns)

	mid, err := judge(t.Context(), midRebase(inCommit(p, tree)))

	wantReports := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2: a rebase is under way, and once it has finished, " +
		"ledger renumber gives the branch's own entries the next free ids"}}
	if err != nil || len(mid.problems) != 0 || !reflect.DeepEqual(mid.reports, wantReports) {
		t.Errorf("judge() mid-rebase = problems %+v, reports %+v, %v; want none, and %+v", mid.problems, mid.reports, err, wantReports)
	}
	renumbered := ledgerTree([]string{dec("D1"), dec("D2"), dec("D3"), dec("D4", "replaces", `["D9"]`, "reason", q("new-fact"))})
	if after, err := judge(t.Context(), inCommit(p, renumbered)); err != nil || len(after.problems) != 1 || after.problems[0].Line != 4 {
		t.Errorf("judge() once renumbered = %+v, %v; want the replace naming nothing refused on line 4", after.problems, err)
	}
}

func TestJudgeReportsWhatEntriesNameThatIsNotThereAndRefusesNone(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "said", q("sessions/2026-12-01.md#nowhere")),
		dec("D2", "cites", `["sessions/2026-12-02.md#gold"]`, "evidence", `["research/99-nothing.md"]`),
		question("Q1", "related", `["D9","R7"]`),
		dec("D3", "cites", `["nowhere"]`, "evidence", `["/etc/hosts","../.git/HEAD"]`),
		dec("D4", "said", q("product.md#product")),
	})

	got := judgeAll(t, tree)

	wantProblems := []Finding{
		{File: logPath, Line: 4, Text: `cites must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "nowhere"`},
		{File: logPath, Line: 5, Text: "said product.md#product, but product.md is not a session file, nor frozen in .ledger.toml"},
		{File: logPath, Line: 3, Text: "related D9, which does not exist"},
	}
	wantReports := []Finding{
		{File: logPath, Line: 1, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`},
		{File: logPath, Line: 2, Text: "cites sessions/2026-12-02.md#gold, but sessions/2026-12-02.md does not exist"},
		{File: logPath, Line: 2, Text: "evidence research/99-nothing.md is not in this commit"},
		{File: logPath, Line: 3, Text: "related R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md"},
		{File: logPath, Line: 4, Text: "evidence /etc/hosts is outside the repository, so no commit can hold it"},
		{File: logPath, Line: 4, Text: "evidence ../.git/HEAD is inside .git/, which no commit holds"},
	}
	if !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() = problems\n%+v\nreports\n%+v\nwant\n%+v\nand\n%+v", got.problems, got.reports, wantProblems, wantReports)
	}
}

// A replaced entry's evidence is history, so the files it names may go
// (D71); its said is still looked for.
func TestJudgeLooksForEvidenceOnlyWhileItsEntryIsInForce(t *testing.T) {
	const gone = `["specs/billing.md"]`
	reported := []Finding{{File: logPath, Line: 1, Text: "evidence specs/billing.md is not in this commit"}}
	tests := []struct {
		name string
		log  []string
		want []Finding
	}{
		{"a decision in force", []string{dec("D1", "evidence", gone)}, reported},
		{"a decision replaced", []string{dec("D1", "evidence", gone), dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind"))}, nil},
		{"a decision only updated", []string{dec("D1", "evidence", gone), dec("D2", "updates", `["D1"]`)}, reported},
		{"a finding replaced", []string{finding("F1", "evidence", gone), finding("F2", "replaces", `["F1"]`, "reason", q("new-fact"))}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := judgeAll(t, ledgerTree(tt.log))

			if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, tt.want) {
				t.Errorf("judge() with %s naming a file that's gone = problems %+v, reports %+v; want reports %+v", tt.name, got.problems, got.reports, tt.want)
			}
		})
	}
}

// A log that doesn't replay can't say what is in force, so even a replaced
// entry's evidence is looked for.
func TestJudgeLooksForEveryEntrysEvidenceWhereTheRecordDoesNotReplay(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "evidence", `["specs/billing.md"]`),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
		change("assign", "ids", `["Q9"]`, "for", q("Lee")),
	})

	got := judgeAll(t, tree)

	want := []Finding{{File: logPath, Line: 1, Text: "evidence specs/billing.md is not in this commit"}}
	if !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() with a log that won't replay = reports %+v, want %+v", got.reports, want)
	}
}

func TestJudgeStillLooksForAReplacedEntrysSaid(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "said", q("sessions/2026-12-01.md#nowhere")),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
	})

	got := judgeAll(t, tree)

	want := []Finding{{File: logPath, Line: 1, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; ` +
		`its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`}}
	if !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() with a replaced entry's said naming no heading = reports %+v, want %+v", got.reports, want)
	}
}

func TestJudgeReportsWhatEntriesNameWhereTheRecordDoesNotReplay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1", "said", q("sessions/2026-12-01.md#nowhere")), change("assign", "ids", `["Q9"]`, "for", q("Lee"))})

	got := judgeAll(t, tree)

	wantProblems := []Finding{{File: logPath, Line: 2, Text: "assigning Q9, which does not exist"}}
	wantReports := []Finding{{File: logPath, Line: 1, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; ` +
		`its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`}}
	if !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() = problems %+v,\nreports %+v;\nwant %+v\nand %+v", got.problems, got.reports, wantProblems, wantReports)
	}
}

func TestJudgeRefusesAHeadingUsedTwiceInASessionFile(t *testing.T) {
	tree := ledgerTree(nil,
		sessionPath, session+"\n## The iPad key\n\nAgain.\n\n```\n## The iPad key\n```\n",
		".ledger/sessions/2026-12-02.md", "# 2 Dec\n\n## The iPad key\n\n## Gold\n\n### Gold\n",
		".ledger/sessions/notes.txt", "# x\n# x\n",
	)

	got := problems(t, tree)

	const why = ": a said names a session file's heading by its slug, so each is used once"
	want := []Finding{
		{File: sessionPath, Line: 7, Text: `heading "the-ipad-key" is used again, first on line 3` + why},
		{File: ".ledger/sessions/2026-12-02.md", Line: 7, Text: `heading "gold" is used again, first on line 5` + why},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
	}
}

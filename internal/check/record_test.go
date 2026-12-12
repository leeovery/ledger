package check

import (
	"reflect"
	"testing"
	"testing/fstest"
)

// problems are what judge finds in tree for a project owned by Lee.
func problems(t *testing.T, tree fstest.MapFS) []Finding {
	t.Helper()
	j, err := judge(subjectView{tree: tree, p: newProject(t, leeOwns)})
	if err != nil {
		t.Fatalf("judge() error = %v", err)
	}
	return j.problems
}

func TestJudgePassesASoundRecord(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "sources", `["R6"]`, "evidence", `["research/06-willow.md","../code/","~/data/x","/abs","https://example.com/x","../../outside"]`),
		question("Q1", "relies_on", `["D1"]`),
		change("answer", "id", q("Q1"), "decision", q("D1")),
	}, "code/main.go", "package main\n")

	if got := problems(t, tree); len(got) != 0 {
		t.Errorf("judge() = %+v, want no problems", got)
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

func TestJudgeReportsTwoEntriesWithOneIDWhileARebaseIsUnderWay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2"), dec("D2", "said", q("sessions/2026-12-01.md#nowhere"))})

	got, err := judge(subjectView{tree: tree, p: newProject(t, leeOwns), rebasing: true})

	wantProblems := []Finding{{File: logPath, Line: 3, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`}}
	wantReports := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2: a rebase is under way, and once it has finished, " +
		"ledger renumber gives the branch's own entries the next free ids"}}
	if err != nil || !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() mid-rebase = problems %+v, reports %+v, %v;\nwant %+v and %+v", got.problems, got.reports, err, wantProblems, wantReports)
	}
}

func TestJudgeRefusesAReplayFailureThatIsNoDuplicateWhileARebaseIsUnderWay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D2", "replaces", `["D9"]`, "reason", q("new-fact"))})

	got, err := judge(subjectView{tree: tree, p: newProject(t, leeOwns), rebasing: true})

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

	mid, err := judge(subjectView{tree: tree, p: p, rebasing: true})

	wantReports := []Finding{{File: logPath, Line: 3, Text: "D2 is already the id of line 2: a rebase is under way, and once it has finished, " +
		"ledger renumber gives the branch's own entries the next free ids"}}
	if err != nil || len(mid.problems) != 0 || !reflect.DeepEqual(mid.reports, wantReports) {
		t.Errorf("judge() mid-rebase = problems %+v, reports %+v, %v; want none, and %+v", mid.problems, mid.reports, err, wantReports)
	}
	renumbered := ledgerTree([]string{dec("D1"), dec("D2"), dec("D3"), dec("D4", "replaces", `["D9"]`, "reason", q("new-fact"))})
	if after, err := judge(subjectView{tree: renumbered, p: p}); err != nil || len(after.problems) != 1 || after.problems[0].Line != 4 {
		t.Errorf("judge() once renumbered = %+v, %v; want the replace naming nothing refused on line 4", after.problems, err)
	}
}

func TestJudgeReportsEveryProblemWithWhatEntriesName(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "said", q("sessions/2026-12-01.md#nowhere")),
		dec("D2", "cites", `["sessions/2026-12-02.md#gold"]`, "evidence", `["research/99-nothing.md"]`),
		question("Q1", "related", `["D9","R7"]`),
	})

	got := problems(t, tree)

	want := []Finding{
		{File: logPath, Line: 1, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`},
		{File: logPath, Line: 2, Text: "cites sessions/2026-12-02.md#gold, but sessions/2026-12-02.md does not exist"},
		{File: logPath, Line: 2, Text: "evidence research/99-nothing.md does not exist"},
		{File: logPath, Line: 3, Text: "related D9, which does not exist"},
		{File: logPath, Line: 3, Text: "related R7, which has no report in research/"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestJudgeChecksWhereEntriesWereSaidEvenWhenTheRecordDoesNotReplay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1", "said", q("sessions/2026-12-01.md#nowhere")), dec("D2", "by", q("Natasha"))})

	got := problems(t, tree)

	want := []Finding{
		{File: logPath, Line: 1, Text: `said sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`},
		{File: logPath, Line: 2, Text: `by must be one of Lee, Claude or Dalia, not "Natasha"`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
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

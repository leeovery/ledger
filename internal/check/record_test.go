package check

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// problems are what judge refuses in tree for a project owned by Lee.
func problems(t *testing.T, tree fstest.MapFS) []Finding {
	t.Helper()
	return judgeAll(t, tree).problems
}

// judgeAll is what judge finds in tree for a project owned by Lee.
func judgeAll(t *testing.T, tree fstest.MapFS) judged {
	t.Helper()
	j, err := judge(t.Context(), inCommit(newProject(t, plainSettings), tree))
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

// A line made while they were on the project, as on a branch merged after
// they leave, stays valid: the check holds every line only to its people
// being listed, and leaves staying to ledger add (D90, D3nyz2).
func TestJudgePassesEveryLineNamingOneWhoHasLeftHeldOrAdded(t *testing.T) {
	natashas := `{"day":"2026-12-01","person":"` + natasha + `","heading":"the-ipad-key"}`
	tree := ledgerTree([]string{
		dec("D1", "by", q(natasha)),
		question("Q1", "for", q(natasha)),
		dec("D2", "by", q("Claude"), "with", q(natasha)),
		dec("D3", "by", q(natasha)),
		question("Q2", "for", q(natasha)),
		dec("D4", "by", q("Claude"), "with", q(natasha), "agreed", "["+q(natasha)+"]"),
		dec("D5", "said", natashas),
		dec("D6", "cites", "["+natashas+"]"),
	}, ".ledger/sessions/2026/12/01-"+natasha+".md", session)
	v := inCommit(newProjectListing(t, plainSettings, withNatashaLeft), tree)
	v.held = map[int]bool{1: true, 2: true, 3: true}

	got, err := judge(t.Context(), v)

	if err != nil || len(got.problems) != 0 {
		t.Errorf("judge() = %+v, %v; want every line passed", got.problems, err)
	}
}

func TestJudgeRefusesEveryLineNamingAPersonsIDThePeopleDontList(t *testing.T) {
	gone := `{"day":"2026-12-01","person":"p9zzzz","heading":"the-ipad-key"}`
	tree := ledgerTree([]string{
		dec("D1", "by", q("p9zzzz")),
		question("Q1", "for", q("p9zzzz")),
		dec("D2", "by", q("Claude"), "with", q("p9zzzz")),
		dec("D3", "by", q("Claude"), "with", q(lee), "agreed", `["p9zzzz"]`),
		dec("D4", "said", gone),
		dec("D5", "cites", "["+gone+"]"),
	}, ".ledger/sessions/2026/12/01-p9zzzz.md", session)
	v := inCommit(newProject(t, plainSettings), tree)
	v.held = map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true}

	got, err := judge(t.Context(), v)

	const unlisted = " names p9zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it; " +
		"put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9zzzz"
	want := []Finding{
		{File: logPath, Line: 1, Text: "by" + unlisted},
		{File: logPath, Line: 2, Text: "for" + unlisted},
		{File: logPath, Line: 3, Text: "with" + unlisted},
		{File: logPath, Line: 4, Text: "agreed" + unlisted},
		{File: logPath, Line: 5, Text: "said" + unlisted},
		{File: logPath, Line: 6, Text: "cites" + unlisted},
		{File: ".ledger/sessions/2026/12/01-p9zzzz.md", Text: "is the session file of p9zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it; " +
			"put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9zzzz"},
	}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v: every line, held or not", got.problems, err, want)
	}
}

func TestJudgeLeavesIDsThePeopleDontListToACommitBeforeFormat7(t *testing.T) {
	v := inCommit(newProject(t, plainSettings), ledgerTree([]string{dec("D1", "by", q("p9zzzz"))}, ".ledger/sessions/2026/12/02-p9zzzz.md", "# 2 Dec\n"))
	v.format = 6
	v.held = map[int]bool{1: true}

	if got, err := judge(t.Context(), v); err != nil || len(got.problems) != 0 {
		t.Errorf("judge() of a commit at format 6 = %+v, %v; want nothing refused: only format 7 commits list every person", got.problems, err)
	}
}

func TestJudgeHoldsOnlyTheSubjectsOwnLinesToWhoSpeaks(t *testing.T) {
	tree := ledgerTree([]string{
		question("Q1", "for", q(dalia)),
		question("Q2", "for", q(dalia)),
		dec("D1", "by", q(dalia)),
		change("answer", "by", q("Claude"), "with", q(lee), "id", q("Q1"), "dropped", q("moot")),
		change("answer", "by", q("Claude"), "with", q(lee), "id", q("Q2"), "dropped", q("moot")),
		change("agree", "by", q("Claude"), "with", q(lee), "ids", `["D1"]`),
	})
	v := inCommit(newProject(t, plainSettings), tree)
	v.held = map[int]bool{4: true}

	got, err := judge(t.Context(), v)

	want := []Finding{
		{File: logPath, Line: 5, Text: "an answer by Claude to Q2, which is for Dalia: Claude answers only a question for Claude, so Dalia answers it, or assigns it to Claude"},
		{File: logPath, Line: 6, Text: "an agree by Claude: Claude agrees nothing, as a person agrees Claude's calls"},
	}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v", got.problems, err, want)
	}
}

func TestJudgeRefusesClaudesKeepOrWithdrawalOfAPersonsEntryOnlyWhereTheSubjectAddsIt(t *testing.T) {
	byClaude := []string{"by", q("Claude"), "with", q(lee)}
	tree := ledgerTree([]string{
		question("Q1"),
		question("Q2"),
		finding("F1"),
		finding("F2"),
		change("keep", append(byClaude, "id", q("Q1"), "relies_on", `["F1"]`)...),
		change("withdraw", append(byClaude, "id", q("Q2"), "why", q("too soon"))...),
		change("keep", append(byClaude, "id", q("Q1"), "relies_on", `["F2"]`)...),
		change("withdraw", append(byClaude, "id", q("Q1"), "why", q("too soon"))...),
	})
	v := inCommit(newProject(t, plainSettings), tree)
	v.held = map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true}

	got, err := judge(t.Context(), v)

	want := []Finding{
		{File: logPath, Line: 7, Text: "a keep by Claude names only an entry of Claude's own that no one agreed, and Q1 is Lee's: someone other than Claude keeps it"},
		{File: logPath, Line: 8, Text: "a withdrawal by Claude names only an entry of Claude's own that no one agreed, and Q1 is Lee's: someone other than Claude withdraws it"},
	}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v: only the lines the commit adds", got.problems, err, want)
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

func TestJudgeRefusesTwoEntriesWithOneIDNamingBothAndHowToMendThem(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D7k2mx"), dec("D7k2mx", "title", q("the branch's"))})

	got := problems(t, tree)

	want := []Finding{{File: logPath, Line: 3, Text: "D7k2mx is already the id of line 2: two entries have one id; " +
		"mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, " +
		"then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, " +
		"leaving each session file's lines as they are"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v,\nwant %+v", got, want)
	}
}

// TestJudgeNamesTheEntryOfTwoWithOneIDTheDefaultBranchDoesntHold merges
// main into a branch, union putting the branch's entry first: the default
// branch's tip holds the later, so the earlier is the one to change.
func TestJudgeNamesTheEntryOfTwoWithOneIDTheDefaultBranchDoesntHold(t *testing.T) {
	shared, branchs, mains := dec("D1"), dec("D7k2mx", "title", q("the branch's")), dec("D7k2mx", "title", q("main's"))
	const fix = "mend the log by hand: give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, " +
		"then four of 23456789abcdefghjkmnpqrstuvwxyz, and change its branch's mentions of it in the log and the pages to match, " +
		"leaving each session file's lines as they are"
	tests := []struct {
		name      string
		tip, want string
		line      int
	}{
		{"the default branch holding the later", shared + mains, "D7k2mx is the id of line 3 too, which the default branch holds: two entries have one id; " + fix, 2},
		{"the default branch holding the earlier", shared + branchs, "D7k2mx is already the id of line 2: two entries have one id; " + fix, 3},
		{"the default branch holding neither", shared, "D7k2mx is already the id of line 2: two entries have one id; " + fix, 3},
		{"the default branch holding both", shared + branchs + mains, "D7k2mx is already the id of line 2: two entries have one id, and the default branch holds both; " +
			"mend the log by hand: give one of the two an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, " +
			"change its mentions in the log and the pages to match, leaving each session file's lines as they are, " +
			"and commit and push the mend with --no-verify, because it changes what the default branch holds", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := inCommit(newProject(t, plainSettings), ledgerTree([]string{shared, branchs, mains}))
			v.lineage = lineage{tips: []string{"main"}, readTip: func(commit string) (fs.FS, error) {
				if commit != "main" {
					return nil, fmt.Errorf("no commit %s", commit)
				}
				return files(logPath, tt.tip), nil
			}}

			got, err := judge(t.Context(), v)

			if want := []Finding{{File: logPath, Line: tt.line, Text: tt.want}}; err != nil || !reflect.DeepEqual(got.problems, want) {
				t.Errorf("judge() = %+v, %v;\nwant %+v", got.problems, err, want)
			}
		})
	}
}

func TestJudgeReadsALineTheLogHoldsTwiceAsOneEntry(t *testing.T) {
	tree := ledgerTree([]string{dec("D1"), dec("D7k2mx"), dec("D7k2mx"), dec("D8abcd", "relies_on", `["D7k2mx"]`)})

	if got := problems(t, tree); len(got) != 0 {
		t.Errorf("judge() of a log holding a line twice, as a replayed commit brings in = %+v, want no problems", got)
	}
}

func TestJudgeReportsWhatEntriesNameThatIsNotThereAndRefusesNone(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "said", nowhere),
		dec("D2", "cites", `[{"day":"2026-12-02","person":"p4tq8n","heading":"gold"}]`, "evidence", `["research/99-nothing.md"]`, "specs", `["billing"]`),
		question("Q1", "related", `["D9","R7"]`),
		dec("D3", "cites", `["nowhere"]`, "evidence", `["/etc/hosts","../.git/HEAD","specs/billing.md"]`),
		dec("D4", "said", q("product.md#product")),
	})

	got := judgeAll(t, tree)

	wantProblems := []Finding{
		{File: logPath, Line: 4, Text: `cites must name its section's day, person and heading, as {"day":"2026-12-16","person":"p4tq8n","heading":"billing"}`},
		{File: logPath, Line: 4, Text: "evidence specs/billing.md names a spec, which Ledger places: name it in specs, as billing"},
		{File: logPath, Line: 5, Text: "said product.md#product, but product.md is not frozen in .ledger.toml"},
		{File: logPath, Line: 3, Text: "related D9, which does not exist"},
	}
	wantReports := []Finding{
		{File: logPath, Line: 1, Text: noHeading},
		{File: logPath, Line: 2, Text: "cites .ledger/sessions/2026/12/02-p4tq8n.md#gold, but .ledger/sessions/2026/12/02-p4tq8n.md does not exist"},
		{File: logPath, Line: 2, Text: "evidence research/99-nothing.md is not in this commit"},
		{File: logPath, Line: 2, Text: "specs billing, but no spec has that name: neither specs/billing.md nor specs/built/billing.md is there"},
		{File: logPath, Line: 3, Text: "related R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md"},
		{File: logPath, Line: 4, Text: "evidence /etc/hosts is outside the repository, so no commit can hold it"},
		{File: logPath, Line: 4, Text: "evidence ../.git/HEAD is inside .git/, which no commit holds"},
		{File: logPath, Line: 4, Text: "evidence specs/billing.md is not in this commit"},
	}
	if !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() = problems\n%+v\nreports\n%+v\nwant\n%+v\nand\n%+v", got.problems, got.reports, wantProblems, wantReports)
	}
}

// nowhere is a said naming a heading Lee's session file of 1 Dec hasn't, and
// noHeading what a check says of it.
const (
	nowhere   = `{"day":"2026-12-01","person":"p4tq8n","heading":"nowhere"}`
	noHeading = `said .ledger/sessions/2026/12/01-p4tq8n.md#nowhere, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "nowhere"; ` +
		`its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`
)

// A replaced entry's evidence and specs are history, so the files they name
// may go (D71), as a scrapped spec does; its said is still looked for.
func TestJudgeLooksForEvidenceOnlyWhileItsEntryIsInForce(t *testing.T) {
	const gone = `["notes/billing.md"]`
	reported := []Finding{{File: logPath, Line: 1, Text: "evidence notes/billing.md is not in this commit"}}
	tests := []struct {
		name string
		log  []string
		want []Finding
	}{
		{"a decision in force", []string{dec("D1", "evidence", gone)}, reported},
		{"a decision replaced", []string{dec("D1", "evidence", gone), dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind"))}, nil},
		{"a decision only updated", []string{dec("D1", "evidence", gone), dec("D2", "updates", `["D1"]`)}, reported},
		{"a finding replaced", []string{finding("F1", "evidence", gone), finding("F2", "replaces", `["F1"]`, "reason", q("new-fact"))}, nil},
		{"a sign-off replaced, its spec scrapped", []string{dec("D1", "specs", `["billing"]`), dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind"))}, nil},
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
		dec("D1", "evidence", `["notes/billing.md"]`),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
		change("assign", "ids", `["Q9"]`, "for", q(lee)),
	})

	got := judgeAll(t, tree)

	want := []Finding{{File: logPath, Line: 1, Text: "evidence notes/billing.md is not in this commit"}}
	if !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() with a log that won't replay = reports %+v, want %+v", got.reports, want)
	}
}

func TestJudgeStillLooksForAReplacedEntrysSaid(t *testing.T) {
	tree := ledgerTree([]string{
		dec("D1", "said", nowhere),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
	})

	got := judgeAll(t, tree)

	want := []Finding{{File: logPath, Line: 1, Text: noHeading}}
	if !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() with a replaced entry's said naming no heading = reports %+v, want %+v", got.reports, want)
	}
}

func TestJudgeReportsWhatEntriesNameWhereTheRecordDoesNotReplay(t *testing.T) {
	tree := ledgerTree([]string{dec("D1", "said", nowhere), change("assign", "ids", `["Q9"]`, "for", q(lee))})

	got := judgeAll(t, tree)

	wantProblems := []Finding{{File: logPath, Line: 2, Text: "assigning Q9, which does not exist"}}
	wantReports := []Finding{{File: logPath, Line: 1, Text: noHeading}}
	if !reflect.DeepEqual(got.problems, wantProblems) || !reflect.DeepEqual(got.reports, wantReports) {
		t.Errorf("judge() = problems %+v,\nreports %+v;\nwant %+v\nand %+v", got.problems, got.reports, wantProblems, wantReports)
	}
}

func TestJudgeRefusesAHeadingUsedTwiceInASessionFile(t *testing.T) {
	tree := ledgerTree(nil,
		sessionPath, session+"\n## The iPad key\n\nAgain.\n\n```\n## The iPad key\n```\n",
		".ledger/sessions/2026/12/02-p7dxw2.md", "# 2 Dec\n\n## The iPad key\n\n## Gold\n\n### Gold\n",
	)

	got := problems(t, tree)

	const why = ": a said names a session file's heading by its slug, so each is used once; " +
		"where union or a replayed commit repeated the section, delete this later copy, from line 7 to the next heading; " +
		"delete several from the bottom up, or check again after each, because deleting one moves the lines below it"
	want := []Finding{
		{File: sessionPath, Line: 7, Text: `heading "the-ipad-key" is used again, first on line 3` + why},
		{File: ".ledger/sessions/2026/12/02-p7dxw2.md", Line: 7, Text: `heading "gold" is used again, first on line 5` + why},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestJudgeRefusesAFileUnderSessionsOutsideTheLayout(t *testing.T) {
	tree := ledgerTree(nil,
		".ledger/sessions/2026-12-02.md", "# 2 Dec\n",
		".ledger/sessions/2026/12/notes.txt", "x\n",
		".ledger/sessions/2026/12/02-lee.md", "# 2 Dec\n",
		".ledger/sessions/.DS_Store", "x",
		".ledger/sessions/2026/12/.02-p4tq8n.md.swp", "x",
		".ledger/sessions/2026/12/03-c7hw2d.md", "# A contact's\n",
		".ledger/sessions/2026/12/03-p1abcd.md", "# No id's shape\n",
	)

	got := problems(t, tree)

	const why = "is no session file: a file under sessions/ is one person's talk on one day, at " +
		"sessions/<year>/<month>/<day>-<person id>.md, as sessions/2026/12/16-p4tq8n.md; move it there with git mv, named for its day and its person's id, or out of sessions/ where it holds no talk"
	want := []Finding{
		{File: ".ledger/sessions/2026-12-02.md", Text: why},
		{File: ".ledger/sessions/2026/12/02-lee.md", Text: why},
		{File: ".ledger/sessions/2026/12/03-c7hw2d.md", Text: why},
		{File: ".ledger/sessions/2026/12/03-p1abcd.md", Text: why},
		{File: ".ledger/sessions/2026/12/notes.txt", Text: why},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestJudgeRefusesALiveSpecNamedAsABuiltSpecIs(t *testing.T) {
	tree := ledgerTree(nil,
		".ledger/specs/billing.md", "# Billing, again\n",
		".ledger/specs/built/billing.md", "# Billing\n",
		".ledger/specs/keys.md", "# Keys\n",
		".ledger/specs/built/first.md", "# First\n",
	)

	got := problems(t, tree)

	want := []Finding{{File: ".ledger/specs/billing.md",
		Text: "is named billing, as the built spec specs/built/billing.md is: the record names a spec by its name, live or built, so rename this one with git mv, to a name no spec has"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestJudgeTakesTheSessionFileOfOneWhoHasLeft(t *testing.T) {
	v := inCommit(newProjectListing(t, plainSettings, withNatashaLeft), ledgerTree(nil, ".ledger/sessions/2026/12/02-"+natasha+".md", "# 2 Dec\n"))

	if got, err := judge(t.Context(), v); err != nil || len(got.problems) != 0 {
		t.Errorf("judge() of the session file of Natasha, who has left = %+v, %v; want no problems: it stays hers", got.problems, err)
	}
}

func TestJudgeCountsALineACommitBeforeTheFormatHeldAsHeldByEveryRule(t *testing.T) {
	before := []string{
		question("Q1", "for", q(lee)),
		change("answer", "by", q("Claude"), "with", q(lee), "id", q("Q1"), "dropped", q("moot")),
		question("Q3", "ask", q("c9zzzz")),
	}
	tree := ledgerTree(append(slices.Clone(before),
		question("Q2", "for", q(lee)),
		change("answer", "by", q("Claude"), "with", q(lee), "id", q("Q2"), "dropped", q("moot")),
		question("Q4", "ask", q("c9zzzz")),
	))
	v := inCommit(newProject(t, plainSettings), tree)
	asked := 0
	v.lineage.earlier = func() (map[string]bool, error) {
		asked++
		earlier := make(map[string]bool)
		for _, line := range before {
			earlier[strings.TrimSuffix(line, "\n")] = true
		}
		return earlier, nil
	}

	got, err := judge(t.Context(), v)

	want := []Finding{
		{File: logPath, Line: 6, Text: "ask names c9zzzz, who isn't one of the contacts"},
		{File: logPath, Line: 5, Text: "an answer by Claude to Q2, which is for Lee: Claude answers only a question for Claude, so Lee answers it, or assigns it to Claude"},
	}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v: only the lines no commit before the format held", got.problems, err, want)
	}
	if asked == 0 {
		t.Error("judge() never asked what the commits before the format held")
	}
}

func TestJudgeAsksWhatCommitsBeforeTheFormatHeldOnlyOfALineARuleRefuses(t *testing.T) {
	v := inCommit(newProject(t, plainSettings), ledgerTree([]string{dec("D1"), question("Q1", "for", q(lee))}))
	v.lineage.earlier = func() (map[string]bool, error) {
		t.Error("judge() asked what the commits before the format held, though no rule refuses a line")
		return nil, nil
	}

	if got, err := judge(t.Context(), v); err != nil || len(got.problems) != 0 {
		t.Errorf("judge() = %+v, %v; want nothing refused", got.problems, err)
	}
}

func TestJudgeSaysWhereWhatCommitsBeforeTheFormatHeldCantBeRead(t *testing.T) {
	v := inCommit(newProject(t, plainSettings), ledgerTree([]string{question("Q1", "ask", q("c9zzzz"))}))
	v.lineage.earlier = func() (map[string]bool, error) { return nil, errors.New("git log failed") }

	if _, err := judge(t.Context(), v); err == nil || err.Error() != "git log failed" {
		t.Errorf("judge() error = %v, want git's", err)
	}
}

func TestJudgeRefusesTwoResearchReportsWithOneNumberNamingBoth(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []Finding
	}{
		{"one number each", []string{".ledger/research/07-survey.md", "report\n"}, nil},
		{"two with one number", []string{".ledger/research/06-alder.md", "report\n"}, []Finding{
			{File: ".ledger/research/06-willow.md", Text: reportShared("R6", ".ledger/research/06-alder.md")},
		}},
		{"three with one number, a zero more", []string{".ledger/research/006-alder.md", "report\n", ".ledger/research/06-birch.md", "report\n"}, []Finding{
			{File: ".ledger/research/06-birch.md", Text: reportShared("R6", ".ledger/research/006-alder.md")},
			{File: ".ledger/research/06-willow.md", Text: reportShared("R6", ".ledger/research/006-alder.md")},
		}},
		{"a file beyond the research folder", []string{".ledger/research/old/06-alder.md", "report\n", "docs/06-alder.md", "report\n"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := problems(t, ledgerTree([]string{dec("D1", "sources", `["R6"]`)}, tt.files...))

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("judge() = %+v;\nwant %+v", got, tt.want)
			}
		})
	}
}

// reportShared is how the check refuses a research report that is id, as
// first is.
func reportShared(id, first string) string {
	return "is research report " + id + ", as " + first + " is: the record names a report by its number, so each number is one file's; " +
		"rename all but one of them with git mv, each to a number no report has"
}

func TestJudgeHoldsACommitBeforeFormat7ToTheFileRulesOfItsOwnFormat(t *testing.T) {
	v := inCommit(newProject(t, plainSettings), ledgerTree(nil,
		".ledger/sessions/notes.txt", "x\n",
		".ledger/research/06-alder.md", "report\n",
		".ledger/specs/billing.md", "# Billing, again\n",
		".ledger/specs/built/billing.md", "# Billing\n",
		".ledger/sessions/2026/12/02-p7dxw2.md", "# 2 Dec\n\n## Gold\n\n## Gold\n",
	))
	v.format = 6

	got, err := judge(t.Context(), v)

	// Format 6 let a file other than a session file lie under sessions/, two
	// reports share a number, and a live spec share a built one's name; a
	// heading used twice it refused already.
	want := []Finding{{File: ".ledger/sessions/2026/12/02-p7dxw2.md", Line: 5, Text: `heading "gold" is used again, first on line 3` +
		": a said names a session file's heading by its slug, so each is used once; " +
		"where union or a replayed commit repeated the section, delete this later copy, from line 5 to the next heading; " +
		"delete several from the bottom up, or check again after each, because deleting one moves the lines below it"}}
	if err != nil || !reflect.DeepEqual(got.problems, want) {
		t.Errorf("judge() of a format 6 commit, read as format 7 = %+v, %v;\nwant only %+v", got.problems, err, want)
	}
}

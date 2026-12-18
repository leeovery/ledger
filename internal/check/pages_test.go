package check

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const product = ".ledger/product.md"

// cited is a record in which each id stands somewhere different: D1
// replaced by D2, then D3; D4 Claude's call; D5 Claude's, agreed; Q1
// answered by D2; Q2 dropped; Q3 open; F1 replaced by F2; E1 planned; E3
// running; E4 done; E5 dropped; and D6, Claude's call, Q4, F3 and E2
// withdrawn.
func cited() []string {
	return []string{
		dec("D1"),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
		dec("D3", "replaces", `["D2"]`, "reason", q("new-fact")),
		dec("D4", "by", q("Claude"), "with", q(lee)),
		dec("D5", "by", q("Claude"), "with", q(lee), "agreed", `["p4tq8n"]`),
		question("Q1"),
		change("answer", "id", q("Q1"), "decisions", `["D3","D5"]`),
		question("Q2"),
		change("answer", "id", q("Q2"), "dropped", q("no one asked")),
		question("Q3"),
		finding("F1"),
		finding("F2", "replaces", `["F1"]`, "reason", q("new-fact")),
		exp("E1"),
		dec("D6", "by", q("Claude"), "with", q(lee)),
		question("Q4"),
		finding("F3"),
		exp("E2"),
		change("withdraw", "by", q("Claude"), "with", q(lee), "id", q("D6"), "why", q("never said")),
		change("withdraw", "id", q("Q4"), "why", q("never asked")),
		change("withdraw", "id", q("F3"), "why", q("never found")),
		change("withdraw", "id", q("E2"), "why", q("never planned")),
		exp("E3", "prediction", q("p"), "rule", q("r"), "status", q("running")),
		exp("E4", "prediction", q("p"), "rule", q("r")),
		change("progress", "by", q("Claude"), "with", q(lee), "id", q("E4"), "status", q("done"), "results", q("heard")),
		exp("E5"),
		change("progress", "by", q("Claude"), "with", q(lee), "id", q("E5"), "status", q("dropped"), "why", q("no time")),
	}
}

// pageProblems are what judge finds on the product page, holding text.
func pageProblems(t *testing.T, text string) []string {
	t.Helper()
	var got []string
	for _, f := range problems(t, ledgerTree(cited(), product, text)) {
		got = append(got, f.Text)
	}
	return got
}

func TestPagesCiteOnlyWhatIsInForceOrOpen(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"what is in force, open or recorded", "- (D3, D4 (Claude's call), D5, Q3, F2, E1, E3, R6)", nil},
		{"an id that doesn't exist", "- (D9)", []string{"cites D9, which does not exist; a word that only looks like an id, such as a quarter " +
			"or a product's name, goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one"}},
		{"a decision replaced, twice over", "- (D1)", []string{"cites D1, which is out of force: cite D3, which stands in its place"}},
		{"a finding replaced", "- (F1)", []string{"cites F1, which is out of force: cite F2, which stands in its place"}},
		{"a question answered", "- (Q1)", []string{"cites Q1, which is answered by D3, D5"}},
		{"a question dropped", "- (Q2)", []string{"cites Q2, which was dropped"}},
		{"an experiment done", "- (E4)", []string{"cites E4, which is done: cite the finding of what it measured, or the decision it led to"}},
		{"an experiment dropped", "- (E5)", []string{"cites E5, which was dropped: a dropped experiment leads to nothing a page cites"}},
		{"a decision withdrawn", "- (D6)", []string{"cites D6, which is withdrawn, with nothing in its place"}},
		{"a Claude's call withdrawn, marked", "- (D6 (Claude's call))", []string{"cites D6, which is withdrawn, with nothing in its place"}},
		{"a question withdrawn", "- (Q4)", []string{"cites Q4, which is withdrawn, with nothing in its place"}},
		{"a finding withdrawn", "- (F3)", []string{"cites F3, which is withdrawn, with nothing in its place"}},
		{"an experiment withdrawn", "- (E2)", []string{"cites E2, which is withdrawn, with nothing in its place"}},
		{"a model's size, which is no id", "- A 2B and a 27B model.", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageProblems(t, tt.line+"\n"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("a page saying %q has problems %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

func TestAPageCitingAReportThatDoesNotExistIsReportedNeverRefused(t *testing.T) {
	got := judgeAll(t, ledgerTree(cited(), product, "- (D3)\n- (R7)\n"))

	want := []Finding{{File: product, Line: 2, Text: "cites R7, which has no report in research/: a report's file is named for its number, " +
		"two digits or more, then a hyphen, as 07-survey.md"}}
	if len(got.problems) != 0 || !reflect.DeepEqual(got.reports, want) {
		t.Errorf("judge() of a page citing R7 = problems %+v, reports %+v; want no problems, and reports %+v", got.problems, got.reports, want)
	}
}

func TestPagesMarkClaudesCallsAndNoOtherID(t *testing.T) {
	const unmarked = `cites D4, Claude's call, without " (Claude's call)" right after it`
	tests := []struct {
		name string
		line string
		want []string
	}{
		{"marked right after its id", "- (D4 (Claude's call))", nil},
		{"marked after a code span holding the id alone", "- `D4` (Claude's call)", nil},
		{"marked inside the code span", "- `D4 (Claude's call)`", nil},
		{"marked with a curly apostrophe", "- (D4 (Claude’s call))", nil},
		{"each mention marked", "- D4 (Claude's call), then D4 (Claude's call) again", nil},
		{"not marked", "- (D4)", []string{unmarked}},
		{"marked once of twice", "- D4 (Claude's call), then D4 again", []string{unmarked}},
		{"marked after the bracket", "- (D4) (Claude's call)", []string{unmarked}},
		{"in a code span holding more, so no citation", "- `ledger show D4` (Claude's call)", nil},
		{"the owner's decision marked", "- (D3 (Claude's call))", []string{"marks D3 as Claude's call, but it isn't one"}},
		{"a call agreed, marked", "- (D5 (Claude's call))", []string{"marks D5 as Claude's call, but it isn't one"}},
		{"a question marked", "- (Q3 (Claude's call))", []string{"marks Q3 as Claude's call, but it isn't one"}},
		{"the marker quoted in prose", "- Every page that cites a call puts \" (Claude's call)\" after its id.", nil},
		{"the marker after a word", "- A call stays (Claude's call) until agreed.", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageProblems(t, tt.line+"\n"); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("a page saying %q has problems %q, want %q", tt.line, got, tt.want)
			}
		})
	}
}

func TestPagesNameNoRangeOfIDs(t *testing.T) {
	got := pageProblems(t, "- Points (D3 to D5).\n- And (E1–3).\n")

	want := []string{
		`names the range "D3 to D5": name each id, so the check sees it`,
		`names the range "E1–3": name each id, so the check sees it`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a page naming ranges has problems %q, want %q", got, want)
	}
}

func TestThePageOfWhatIsInFlightIsTheFormats(t *testing.T) {
	tests := []struct {
		format int
		page   string
	}{
		{1, ".ledger/plan.md"},
		{2, ".ledger/now.md"},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			p := newProject(t, fmt.Sprintf("format = %d\nowner = \"Lee\"\n", tt.format))
			tree := files(logPath, "", ".ledger/plan.md", "- see D9\n", ".ledger/now.md", "- see D9\n")

			j, err := judge(t.Context(), inCommit(p, tree))

			if err != nil || len(j.problems) != 1 || j.problems[0].File != tt.page {
				t.Errorf("judge() at format %d = %+v, %v; want one problem, in %s", tt.format, j.problems, err, tt.page)
			}
		})
	}
}

func TestEachPageIsCheckedAndEachProblemNamesItsLine(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\"CLAUDE.md\", \"docs/*.md\"]\n"))
	tree := ledgerTree(cited(),
		".ledger/product.md", "# Product\n\n- (D3)\n- (D1)\n",
		".ledger/now.md", "- (Q1)\n",
		".ledger/glossary.md", "- (F1)\n",
		"CLAUDE.md", "# Map\n- See D2.\n",
		"docs/other.md", "- (D1)\n",
		"docs/other.txt", "- (D1)\n",
	)

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{
		{File: product, Line: 4, Text: "cites D1, which is out of force: cite D3, which stands in its place"},
		{File: ".ledger/now.md", Line: 1, Text: "cites Q1, which is answered by D3, D5"},
		{File: ".ledger/glossary.md", Line: 1, Text: "cites F1, which is out of force: cite F2, which stands in its place"},
		{File: "CLAUDE.md", Line: 2, Text: "cites D2, which is out of force: cite D3, which stands in its place"},
		{File: "docs/other.md", Line: 1, Text: "cites D1, which is out of force: cite D3, which stands in its place"},
	}
	if err != nil || !reflect.DeepEqual(j.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v", j.problems, err, want)
	}
}

func TestTheRoadmapAreasPagesAndLiveSpecsAreCheckedByDefaultAndBuiltSpecsAreNot(t *testing.T) {
	tree := ledgerTree(cited(),
		".ledger/roadmap.md", "## Next\n- (D3)\n## Later\n- (D1)\n",
		".ledger/product/keys.md", "- (D1)\n",
		".ledger/specs/billing.md", "- (Q2)\n",
		".ledger/specs/built/first.md", "- (D1)\n",
	)

	got := problems(t, tree)

	want := []Finding{
		{File: ".ledger/roadmap.md", Line: 4, Text: "cites D1, which is out of force: cite D3, which stands in its place"},
		{File: ".ledger/product/keys.md", Line: 1, Text: "cites D1, which is out of force: cite D3, which stands in its place"},
		{File: ".ledger/specs/billing.md", Line: 1, Text: "cites Q2, which was dropped"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v;\nwant %+v", got, want)
	}
}

func TestSettingsNamingTheDefaultsCheckEachFileOnce(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\".ledger/specs/*.md\"]\nfrozen = [\".ledger/specs/built/\"]\n"))
	tree := ledgerTree(cited(), ".ledger/specs/billing.md", "- (D1)\n")

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{{File: ".ledger/specs/billing.md", Line: 1, Text: "cites D1, which is out of force: cite D3, which stands in its place"}}
	if err != nil || !reflect.DeepEqual(j.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v", j.problems, err, want)
	}
}

func TestSettingsNamingADefaultPatternAreNotRefusedOnceItMatchesNothing(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\".ledger/specs/*.md\"]\n"))
	tree := ledgerTree(cited(), ".ledger/specs/built/first.md", "- (D1)\n")

	j, err := judge(t.Context(), inCommit(p, tree))

	if err != nil || len(j.problems) != 0 {
		t.Errorf("judge() with every spec built = %+v, %v; want no problems", j.problems, err)
	}
}

func TestADefaultPatternMatchingNoFileIsFine(t *testing.T) {
	if got := problems(t, ledgerTree(cited())); len(got) != 0 {
		t.Errorf("judge() with no roadmap, areas' pages or specs = %+v, want no problems", got)
	}
}

func TestAPagesEntryMatchingNoFileIsReportedNeverRefused(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\"CLAUDE.md\", \"docs/missing.md\", \"notes/*.md\", \".ledger/spec.md\"]\n"))
	tree := ledgerTree(cited(), "CLAUDE.md", "# Map\n", ".ledger/spec.md", "- (D3)\n", "notes/a.txt", "text\n")

	j, err := judge(t.Context(), inCommit(p, tree))

	const why = " matches no file, so it checks nothing: name a file there is, or take the entry out"
	want := []Finding{
		{File: ".ledger.toml", Text: `pages entry "docs/missing.md"` + why},
		{File: ".ledger.toml", Text: `pages entry "notes/*.md"` + why},
	}
	if err != nil || len(j.problems) != 0 || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v, %v;\nwant no problems, and reports %+v", j.problems, j.reports, err, want)
	}
}

func TestPagesReadNoCitationInFencedCodeOrACodeSpanHoldingMore(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"a fenced block", "```\nledger show D1 Q1 D9\n```\n", nil},
		{"a code span holding a word beside an id-like word", "- Ship by `Q9 2027` on the `F9 car`.\n", nil},
		{"a range in a code span", "- `D1-3`, `D1 to D3`\n", nil},
		{"a code span holding the id alone", "- `D1` and `` D9 ``\n", []string{
			"cites D1, which is out of force: cite D3, which stands in its place",
			"cites D9, which does not exist; a word that only looks like an id, such as a quarter or a product's name, " +
				"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one",
		}},
		{"a code span holding Claude's call alone, unmarked", "- `D4`\n", []string{`cites D4, Claude's call, without " (Claude's call)" right after it`}},
		{"after a fence closes", "```\nD9\n```\n- (D1)\n", []string{"cites D1, which is out of force: cite D3, which stands in its place"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pageProblems(t, tt.text); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("a page saying %q has problems %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestAClaudesCallOutOfForceNeedsNoMarker(t *testing.T) {
	log := []string{
		dec("D1", "by", q("Claude"), "with", q(lee)),
		dec("D2", "by", q("Claude"), "with", q(lee)),
		finding("F1"),
		finding("F2", "replaces", `["F1"]`, "reason", q("new-fact")),
		dec("D3", "replaces", `["D1","D2"]`, "reason", q("new-fact")),
	}
	tree := ledgerTree(log, product, "- (D1)\n- (D2 (Claude's call))\n")

	var got []string
	for _, f := range problems(t, tree) {
		got = append(got, f.Text)
	}

	want := []string{
		"cites D1, which is out of force: cite D3, which stands in its place",
		"cites D2, which is out of force: cite D3, which stands in its place",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a page citing Claude's calls since replaced has problems %q, want %q", got, want)
	}
}

func TestPagesAreNotCheckedWhenTheRecordDoesNotReplay(t *testing.T) {
	got := problems(t, ledgerTree([]string{change("assign", "ids", `["Q9"]`, "for", q(lee))}, product, "- (D9)\n"))

	want := []Finding{{File: logPath, Line: 1, Text: "assigning Q9, which does not exist"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v, want %+v", got, want)
	}
}

func TestAPagePastItsLimitIsReportedNotRefused(t *testing.T) {
	p := newProject(t, settingsWith("page_limits = { \".ledger/product.md\" = 3 }\n"))
	tree := ledgerTree(nil, product, strings.Repeat("- A point.\n", 4), ".ledger/now.md", "1\n2\n3\n4")

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{{File: product, Text: "4 lines, past its limit of 3"}}
	if err != nil || len(j.problems) != 0 || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v, %v; want none, and %+v", j.problems, j.reports, err, want)
	}
}

func TestEachPageIsHeldToItsOwnDefaultLimit(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\".ledger/now.md\", \".ledger/specs/*.md\"]\n"))
	tree := ledgerTree(nil,
		product, strings.Repeat("- A point.\n", 301),
		".ledger/glossary.md", strings.Repeat("- A word.\n", 301),
		".ledger/now.md", strings.Repeat("- A thread.\n", 41),
		".ledger/roadmap.md", strings.Repeat("- An item.\n", 301),
		".ledger/specs/billing.md", strings.Repeat("- A step.\n", 1000),
	)

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{
		{File: product, Text: "301 lines, past its limit of 300"},
		{File: ".ledger/now.md", Text: "41 lines, past its limit of 40"},
		{File: ".ledger/glossary.md", Text: "301 lines, past its limit of 300"},
		{File: ".ledger/roadmap.md", Text: "301 lines, past its limit of 300"},
	}
	if err != nil || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() reports %+v, %v; want %+v", j.reports, err, want)
	}
}

func TestALimitInPageLimitsLiftsTheRoadmaps(t *testing.T) {
	p := newProject(t, settingsWith("page_limits = { \".ledger/roadmap.md\" = 400 }\n"))
	tree := ledgerTree(nil, ".ledger/roadmap.md", strings.Repeat("- An item.\n", 301))

	j, err := judge(t.Context(), inCommit(p, tree))

	if err != nil || len(j.problems) != 0 || len(j.reports) != 0 {
		t.Errorf("judge() = problems %+v, reports %+v, %v; want none", j.problems, j.reports, err)
	}
}

func TestADocPagesRegistersHasNoLimitWhileLedgersOwnPagesKeepTheirs(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\"docs/*.md\", \".ledger/*.md\"]\n"))
	tree := ledgerTree(nil,
		"docs/build.md", strings.Repeat("- A change.\n", 1000),
		product, strings.Repeat("- A point.\n", 301),
	)

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{{File: product, Text: "301 lines, past its limit of 300"}}
	if err != nil || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() reports %+v, %v; want %+v", j.reports, err, want)
	}
}

func TestADocPagesRegistersIsHeldToTheLimitPageLimitsSets(t *testing.T) {
	p := newProject(t, settingsWith("pages = [\"docs/*.md\"]\npage_limits = { \"docs/build.md\" = 500 }\n"))
	tree := ledgerTree(nil, "docs/build.md", strings.Repeat("- A change.\n", 501))

	j, err := judge(t.Context(), inCommit(p, tree))

	want := []Finding{{File: "docs/build.md", Text: "501 lines, past its limit of 500"}}
	if err != nil || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() reports %+v, %v; want %+v", j.reports, err, want)
	}
}

func TestALimitOnAFileThatIsNoPageDoesNothing(t *testing.T) {
	p := newProject(t, settingsWith("page_limits = { \"docs/notes.md\" = 1 }\n"))
	tree := ledgerTree(nil, "docs/notes.md", "1\n2\n3\n")

	j, err := judge(t.Context(), inCommit(p, tree))

	if err != nil || len(j.problems) != 0 || len(j.reports) != 0 {
		t.Errorf("judge() = problems %+v, reports %+v, %v; want none", j.problems, j.reports, err)
	}
}

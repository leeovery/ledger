package check

import (
	"reflect"
	"strings"
	"testing"
)

const product = ".ledger/product.md"

// cited is a record in which each id stands somewhere different: D1
// replaced by D2, then D3; D4 Claude's call; D5 Claude's, agreed; Q1
// answered by D2; Q2 dropped; Q3 open; F1 replaced by F2; E1 planned.
func cited() []string {
	return []string{
		dec("D1"),
		dec("D2", "replaces", `["D1"]`, "reason", q("changed-mind")),
		dec("D3", "replaces", `["D2"]`, "reason", q("new-fact")),
		dec("D4", "by", q("Claude")),
		dec("D5", "by", q("Claude"), "agreed", `["Lee"]`),
		question("Q1"),
		change("answer", "id", q("Q1"), "decisions", `["D3","D5"]`),
		question("Q2"),
		change("answer", "id", q("Q2"), "dropped", q("no one asked")),
		question("Q3"),
		finding("F1"),
		finding("F2", "replaces", `["F1"]`, "reason", q("new-fact")),
		exp("E1"),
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
		{"what is in force, open or recorded", "- (D3, D4 (Claude's call), D5, Q3, F2, E1, R6)", nil},
		{"an id that doesn't exist", "- (D9)", []string{"cites D9, which does not exist"}},
		{"a report that doesn't exist", "- (R7)", []string{"cites R7, which has no report in research/"}},
		{"a decision replaced, twice over", "- (D1)", []string{"cites D1, which is out of force: cite D3, which stands in its place"}},
		{"a finding replaced", "- (F1)", []string{"cites F1, which is out of force: cite F2, which stands in its place"}},
		{"a question answered", "- (Q1)", []string{"cites Q1, which is answered by D3, D5"}},
		{"a question dropped", "- (Q2)", []string{"cites Q2, which was dropped"}},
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
		{"marked after a code span holding more", "- `ledger show D4` (Claude's call)", []string{unmarked}},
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

func TestEachPageIsCheckedAndEachProblemNamesItsLine(t *testing.T) {
	p := newProject(t, leeOwns+"pages = [\"CLAUDE.md\", \"docs/missing.md\"]\n")
	tree := ledgerTree(cited(),
		".ledger/product.md", "# Product\n\n- (D3)\n- (D1)\n",
		".ledger/plan.md", "- (Q1)\n",
		".ledger/glossary.md", "- (F1)\n",
		"CLAUDE.md", "# Map\n`ledger show D2`\n",
		"docs/other.md", "- (D1)\n",
	)

	j, err := judge(subjectView{tree: tree, p: p})

	want := []Finding{
		{File: product, Line: 4, Text: "cites D1, which is out of force: cite D3, which stands in its place"},
		{File: ".ledger/plan.md", Line: 1, Text: "cites Q1, which is answered by D3, D5"},
		{File: ".ledger/glossary.md", Line: 1, Text: "cites F1, which is out of force: cite F2, which stands in its place"},
		{File: "CLAUDE.md", Line: 2, Text: "cites D2, which is out of force: cite D3, which stands in its place"},
	}
	if err != nil || !reflect.DeepEqual(j.problems, want) {
		t.Errorf("judge() = %+v, %v;\nwant %+v", j.problems, err, want)
	}
}

func TestPagesAreNotCheckedWhenTheRecordDoesNotReplay(t *testing.T) {
	got := problems(t, ledgerTree([]string{dec("D1", "by", q("Natasha"))}, product, "- (D9)\n"))

	want := []Finding{{File: logPath, Line: 1, Text: `by must be one of Lee, Claude or Dalia, not "Natasha"`}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("judge() = %+v, want %+v", got, want)
	}
}

func TestAPagePastThePageLimitIsReportedNotRefused(t *testing.T) {
	p := newProject(t, leeOwns+"page_limit = 3\n")
	tree := ledgerTree(nil, product, strings.Repeat("- A point.\n", 4), ".ledger/plan.md", "1\n2\n3")

	j, err := judge(subjectView{tree: tree, p: p})

	want := []Finding{{File: product, Text: "4 lines, past the page_limit of 3"}}
	if err != nil || len(j.problems) != 0 || !reflect.DeepEqual(j.reports, want) {
		t.Errorf("judge() = problems %+v, reports %+v, %v; want none, and %+v", j.problems, j.reports, err, want)
	}
}

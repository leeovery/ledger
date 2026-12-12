package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// history is a frozen file, its headings nested and repeated, some in code.
const history = "# Space homing\n\n## Placement route\n\n### Decision\n\nFirst.\n\n## Other route\n\n### Decision\n\n" +
	"   ### Indented note\n\n#### 2026-10-25 — revised\n\n````\n```md\n## Fenced inner\n```\n````\n\n" +
	"#### 2026-10-25 — revised\n\n    ## Indented four is code\n#hashtag\n\n### Ελληνικά ٣\n\n### हिन्दी भाषा\n"

const frozenLog = "history/space-homing/log.md#"

func TestASaidOrCitesNamesAHeadingThatIsThere(t *testing.T) {
	tests := []struct {
		name string
		said string
	}{
		{"a session file's heading", said},
		{"a frozen file's heading named alone", frozenLog + "placement-route"},
		{"a heading under its parent", frozenLog + "placement-route/decision"},
		{"a heading under all its ancestors", frozenLog + "space-homing/other-route/decision"},
		{"the first of a heading repeated", frozenLog + "decision"},
		{"the second of a heading repeated", frozenLog + "decision~2"},
		{"an indented heading, nested by its level", frozenLog + "other-route/indented-note"},
		{"a heading with a dash, slugged", frozenLog + "2026-10-25--revised~2"},
		{"the second under its parent", frozenLog + "indented-note/2026-10-25--revised~2"},
		{"a session heading with an underscore", "sessions/2026-12-01.md#relies_on-rule"},
		{"a heading in another script", frozenLog + "other-route/ελληνικά-٣"},
		{"a heading whose letters carry marks", frozenLog + "other-route/हिन्दी-भाषा"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := placesWorld(t)

			if problems := Missing(t.Context(), Line{Entry: Entry{Said: tt.said}}, w.files, w.files.reports); len(problems) > 0 {
				t.Errorf("Missing(said %s) = %v, want none", tt.said, problems)
			}
		})
	}
}

func TestASaidOrCitesIsRefused(t *testing.T) {
	tests := []struct {
		name string
		said string
		want string
	}{
		{
			name: "without its section",
			said: "sessions/2026-12-01.md",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "sessions/2026-12-01.md"`,
		},
		{
			name: "in a session file not named by its day",
			said: "sessions/1-Dec.md#the-ipad-key",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "sessions/1-Dec.md#the-ipad-key"`,
		},
		{
			name: "a heading path in a session file",
			said: "sessions/2026-12-01.md#1-dec-2026/the-ipad-key",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "sessions/2026-12-01.md#1-dec-2026/the-ipad-key"`,
		},
		{
			name: "a session file that doesn't exist",
			said: "sessions/2026-12-02.md#the-ipad-key",
			want: "said sessions/2026-12-02.md#the-ipad-key, but sessions/2026-12-02.md does not exist",
		},
		{
			name: "a heading a session file doesn't have",
			said: "sessions/2026-12-01.md#nothing-here",
			want: `said sessions/2026-12-01.md#nothing-here, but sessions/2026-12-01.md has no heading "nothing-here"` + sessionHeadings,
		},
		{
			name: "a heading only in fenced code",
			said: "sessions/2026-12-01.md#comment",
			want: `said sessions/2026-12-01.md#comment, but sessions/2026-12-01.md has no heading "comment"` + sessionHeadings,
		},
		{
			name: "a file neither a session nor frozen",
			said: "plan.md#where-we-are",
			want: "said plan.md#where-we-are, but plan.md is not a session file, nor frozen in .ledger.toml",
		},
		{
			name: "a path that climbs out of .ledger",
			said: "history/../sessions/2026-12-01.md#the-ipad-key",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "history/../sessions/2026-12-01.md#the-ipad-key"`,
		},
		{
			name: "a path that isn't plain",
			said: "history/space-homing/../space-homing/log.md#decision",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "history/space-homing/../space-homing/log.md#decision"`,
		},
		{
			name: "a zeroth match",
			said: frozenLog + "decision~0",
			want: `said must be sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>, not "history/space-homing/log.md#decision~0"`,
		},
		{
			name: "a frozen file that doesn't exist",
			said: "history/nowhere.md#decision",
			want: "said history/nowhere.md#decision, but history/nowhere.md does not exist",
		},
		{
			name: "a heading under a parent it isn't under",
			said: frozenLog + "placement-route/indented-note",
			want: `said history/space-homing/log.md#placement-route/indented-note, but history/space-homing/log.md has no heading "placement-route/indented-note"` + frozenHeadings,
		},
		{
			name: "a path in the wrong order",
			said: frozenLog + "decision/other-route",
			want: `said history/space-homing/log.md#decision/other-route, but history/space-homing/log.md has no heading "decision/other-route"` + frozenHeadings,
		},
		{
			name: "an indented heading as the child of its sibling",
			said: frozenLog + "other-route/decision/indented-note",
			want: `said history/space-homing/log.md#other-route/decision/indented-note, but history/space-homing/log.md has no heading "other-route/decision/indented-note"` + frozenHeadings,
		},
		{
			name: "a match past the last",
			said: frozenLog + "decision~3",
			want: `said history/space-homing/log.md#decision~3, but history/space-homing/log.md has the heading "decision" only twice`,
		},
		{
			name: "a second match of a path found once",
			said: frozenLog + "placement-route/decision~2",
			want: `said history/space-homing/log.md#placement-route/decision~2, but history/space-homing/log.md has the heading "placement-route/decision" only once`,
		},
		{
			name: "a heading inside fenced code in a frozen file",
			said: frozenLog + "fenced-inner",
			want: `said history/space-homing/log.md#fenced-inner, but history/space-homing/log.md has no heading "fenced-inner"` + frozenHeadings,
		},
		{
			name: "a heading indented four spaces, which is code",
			said: frozenLog + "indented-four-is-code",
			want: `said history/space-homing/log.md#indented-four-is-code, but history/space-homing/log.md has no heading "indented-four-is-code"` + frozenHeadings,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := placesWorld(t)

			l := Line{Num: 4, Entry: Entry{Said: tt.said}}

			problems := append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)...)

			want := ".ledger/record.jsonl:4: " + tt.want
			if len(problems) != 1 || problems[0].Error() != want {
				t.Errorf("Places and Missing(said %s) = %v,\nwant [%s]", tt.said, problems, want)
			}
		})
	}
}

// sessionHeadings and frozenHeadings close a refusal of a heading the
// places world's session file or frozen log hasn't, listing those it has,
// each by what a said names it.
const (
	sessionHeadings = `; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key), "relies_on rule" (relies_on-rule)`
	frozenHeadings  = `; its headings are "Space homing" (space-homing), "Placement route" (space-homing/placement-route), ` +
		`"Decision" (space-homing/placement-route/decision), "Other route" (space-homing/other-route), ` +
		`"Decision" (space-homing/other-route/decision), "Indented note" (space-homing/other-route/indented-note), ` +
		`"2026-10-25 — revised" (space-homing/other-route/indented-note/2026-10-25--revised), ` +
		`"2026-10-25 — revised" (space-homing/other-route/indented-note/2026-10-25--revised), ` +
		`"Ελληνικά ٣" (space-homing/other-route/ελληνικά-٣), "हिन्दी भाषा" (space-homing/other-route/हिन्दी-भाषा)`
)

func TestEachCitesIsCheckedAsASaidIs(t *testing.T) {
	w := placesWorld(t)
	l := Line{Entry: Entry{Said: said, Cites: []string{frozenLog + "other-route/decision", "sessions/2026-12-01.md#nothing", "elsewhere#x"}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)...))

	want := []string{
		"new entry: cites elsewhere#x, but elsewhere is not a session file, nor frozen in .ledger.toml",
		`new entry: cites sessions/2026-12-01.md#nothing, but sessions/2026-12-01.md has no heading "nothing"` + sessionHeadings,
	}
	if !slices.Equal(got, want) {
		t.Errorf("Places and Missing() = %q,\nwant %q", got, want)
	}
}

func TestMissingNamesEvidenceAndReportsThatAreNotThere(t *testing.T) {
	w := placesWorld(t)
	w.files.ignored = []string{"data/big.csv"}
	e := Entry{
		Evidence: []string{
			"sessions/2026-12-01.md", "history", "src/main.go", "../src/main.go", "~/notes.md", "/etc/hosts", "https://example.com/x",
			"../../outside.md", "../.git/HEAD", "../data/big.csv",
		},
		Sources: []ID{"R6", "R7"},
		Related: []ID{"D1", "R12"},
	}

	got := errorTexts(Missing(t.Context(), Line{Num: 3, Entry: e}, w.files, w.files.reports))

	const at = ".ledger/record.jsonl:3: "
	want := []string{
		at + "evidence src/main.go is not in the working tree",
		at + "evidence ../src/main.go is not in the working tree",
		at + "evidence /etc/hosts is outside the repository, so no commit can hold it",
		at + "evidence ../../outside.md is outside the repository, so no commit can hold it",
		at + "evidence ../.git/HEAD is inside .git/, which no commit holds",
		at + "evidence ../data/big.csv is ignored by git, so no commit holds it",
		at + "sources R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md",
		at + "related R12, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 12-survey.md",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Missing() = %q,\nwant %q", got, want)
	}
}

func TestMissingEvidenceNamesThePathFromLedgerToWhatTheRootHolds(t *testing.T) {
	w := placesWorld(t)
	w.files.beyond = []string{"notes/b2.txt"}
	w.files.text["sessions/2026-12-12.md"] = "# 12 Dec\n"
	l := Line{Num: 3, Entry: Entry{Evidence: []string{"notes/b2.txt", ".ledger/sessions/2026-12-12.md", "notes/b3.txt"}}}

	got := errorTexts(Missing(t.Context(), l, w.files, w.files.reports))

	const at = ".ledger/record.jsonl:3: "
	want := []string{
		at + "evidence notes/b2.txt is not in the working tree: a path in the record is read from .ledger/, so this names .ledger/notes/b2.txt; " +
			"the repository's notes/b2.txt is ../notes/b2.txt from there",
		at + "evidence .ledger/sessions/2026-12-12.md is not in the working tree: a path in the record is read from .ledger/, " +
			"so this names .ledger/.ledger/sessions/2026-12-12.md; the repository's .ledger/sessions/2026-12-12.md is sessions/2026-12-12.md from there",
		at + "evidence notes/b3.txt is not in the working tree",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Missing() = %q,\nwant %q", got, want)
	}
}

func TestMissingSaysWhereAReportTheSubjectLacksIs(t *testing.T) {
	w := placesWorld(t)
	w.files.unreported = map[int]string{7: "research/07-survey.md"}

	got := errorTexts(Missing(t.Context(), Line{Entry: Entry{Sources: []ID{"R7"}}}, w.files, w.files.reports))

	want := []string{"new entry: sources R7, whose report research/07-survey.md is not in the index: git add .ledger/research/07-survey.md"}
	if !slices.Equal(got, want) {
		t.Errorf("Missing() = %q, want %q", got, want)
	}
}

func TestAPlacesFormAndFileArePlaces(t *testing.T) {
	w := placesWorld(t)
	l := Line{Num: 2, Entry: Entry{Said: "sessions/2026-12-01.md", Cites: []string{"sessions/2026-12-01.md#nowhere", "nowhere", "product.md#product"}}}

	places, missing := Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports)

	form := func(field, s string) string {
		return fmt.Sprintf(".ledger/record.jsonl:2: %s must be %s, not %q", field, placeForm, s)
	}
	want := []string{
		form("said", l.Entry.Said), form("cites", "nowhere"),
		".ledger/record.jsonl:2: cites product.md#product, but product.md is not a session file, nor frozen in .ledger.toml",
	}
	if !slices.Equal(errorTexts(places), want) {
		t.Errorf("Places() = %q, want %q", errorTexts(places), want)
	}
	if len(missing) != 1 || !strings.Contains(missing[0].Error(), `has no heading "nowhere"`) {
		t.Errorf("Missing() = %v, want only the cites naming no heading", missing)
	}
}

func errorTexts(errs []error) []string {
	texts := make([]string, len(errs))
	for i, err := range errs {
		texts[i] = err.Error()
	}
	return texts
}

func TestAddRefusesEvidenceThatIsNotThere(t *testing.T) {
	w := newWorld(t)

	_, err := w.add(finding("evidence", ids("src/main.go")))

	want := "new entry: evidence src/main.go is not in the working tree"
	if err == nil || err.Error() != want {
		t.Errorf("add(evidence from the root) error = %v, want %q", err, want)
	}
	if len(w.log.text) != 0 {
		t.Errorf("a refused add wrote %q", w.log.text)
	}
}

func TestAddTakesASaidInAFrozenFile(t *testing.T) {
	w := placesWorld(t)

	_, err := w.add(dec("said", frozenLog+"other-route/decision", "cites", ids(frozenLog+"decision~2")))

	if err != nil {
		t.Errorf("add(said in a frozen file) error = %v", err)
	}
}

func placesWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.files.text["sessions/2026-12-01.md"] = session + "\n## relies_on rule\n\n```\n## The iPad key\n# comment\n```\n"
	w.files.text["history/space-homing/log.md"] = history
	w.files.frozen = []string{"history/"}
	return w
}

func TestAMissingHeadingListsAtMostThirtyOfTheFilesHeadings(t *testing.T) {
	w := newWorld(t)
	var text strings.Builder
	for i := range 32 {
		fmt.Fprintf(&text, "## Part %d\n", i+1)
	}
	w.files.text["sessions/2026-12-01.md"] = text.String()

	problems := Missing(t.Context(), Line{Entry: Entry{Said: "sessions/2026-12-01.md#nowhere"}}, w.files, w.files.reports)

	if len(problems) != 1 || !strings.HasSuffix(problems[0].Error(), `"Part 30" (part-30), and 2 more`) {
		t.Errorf("Missing(said a heading a file of 32 hasn't) = %v, want thirty listed, and 2 more", problems)
	}
}

func TestAMissingHeadingInAFileWithNoneSaysSo(t *testing.T) {
	w := newWorld(t)
	w.files.text["sessions/2026-12-01.md"] = "No headings.\n"

	problems := Missing(t.Context(), Line{Entry: Entry{Said: "sessions/2026-12-01.md#nowhere"}}, w.files, w.files.reports)

	if len(problems) != 1 || !strings.HasSuffix(problems[0].Error(), `has no heading "nowhere"; it has no headings`) {
		t.Errorf("Missing(said a heading of a file with none) = %v", problems)
	}
}

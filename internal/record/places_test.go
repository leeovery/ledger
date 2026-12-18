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

// frozen is the place of a heading path in a frozen file.
func frozen(p string) Place { return Place{Frozen: p} }

// section is the place of a heading in the session file of who on day.
func section(day Date, who Person, heading string) Place {
	return SectionAt(Session{Day: day, Person: who}, heading)
}

func TestASaidOrCitesNamesAHeadingThatIsThere(t *testing.T) {
	tests := []struct {
		name string
		said Place
	}{
		{"a session file's section", said},
		{"a session file's section with an underscore", section("2026-12-01", lee, "relies_on-rule")},
		{"a frozen file's heading named alone", frozen(frozenLog + "placement-route")},
		{"a heading under its parent", frozen(frozenLog + "placement-route/decision")},
		{"a heading under all its ancestors", frozen(frozenLog + "space-homing/other-route/decision")},
		{"the first of a heading repeated", frozen(frozenLog + "decision")},
		{"the second of a heading repeated", frozen(frozenLog + "decision~2")},
		{"an indented heading, nested by its level", frozen(frozenLog + "other-route/indented-note")},
		{"a heading with a dash, slugged", frozen(frozenLog + "2026-10-25--revised~2")},
		{"the second under its parent", frozen(frozenLog + "indented-note/2026-10-25--revised~2")},
		{"a heading in another script", frozen(frozenLog + "other-route/ελληνικά-٣")},
		{"a heading whose letters carry marks", frozen(frozenLog + "other-route/हिन्दी-भाषा")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := placesWorld(t)
			l := Line{Entry: Entry{Said: tt.said}}

			if problems := append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...); len(problems) > 0 {
				t.Errorf("Places and Missing(said %s) = %v, want none", tt.said, problems)
			}
		})
	}
}

func TestASaidOrCitesIsRefused(t *testing.T) {
	// A line of the log holds a section whole, never a heading alone.
	const notAPlace = "said must be a session file's section, as " + wholeSection + "; or a frozen file's <path>#<slug>/<slug>, not "
	tests := []struct {
		name string
		said Place
		want string
	}{
		{
			name: "a session file named by its path",
			said: frozen("sessions/2026/12/01-p4tq8n.md#the-ipad-key"),
			want: `said sessions/2026/12/01-p4tq8n.md#the-ipad-key names a session file by its path: name its section by its heading, as "the-ipad-key", ` +
				`with its day where it is another day's, as {"day":"2026-12-16","heading":"the-ipad-key"}`,
		},
		{
			name: "a session file named by the path it had before format 7",
			said: frozen("sessions/2026-12-01.md#the-ipad-key"),
			want: `said sessions/2026-12-01.md#the-ipad-key names a session file by its path: name its section by its heading, as "the-ipad-key", ` +
				`with its day where it is another day's, as {"day":"2026-12-16","heading":"the-ipad-key"}`,
		},
		{
			name: "a section without its day, as a line of the log may not be",
			said: Place{Section: Section{Session: Session{Person: lee}, Heading: "the-ipad-key"}},
			want: "said must name its section's day, person and heading, as " + wholeSection,
		},
		{
			name: "a section without its person",
			said: section("2026-12-01", "", "the-ipad-key"),
			want: "said must name its section's day, person and heading, as " + wholeSection,
		},
		{
			name: "a heading that isn't a slug",
			said: section("2026-12-01", lee, "The iPad key"),
			want: `said's heading must be a heading's slug: lower-cased, its punctuation dropped and its spaces turned to hyphens, as billing, not "The iPad key"`,
		},
		{
			name: "a heading path, as a session file's section is named by its heading alone",
			said: section("2026-12-01", lee, "1-dec-2026/the-ipad-key"),
			want: `said's heading must be a heading's slug: lower-cased, its punctuation dropped and its spaces turned to hyphens, as billing, not "1-dec-2026/the-ipad-key"`,
		},
		{
			name: "a person by name, as a line of the log never names one",
			said: section("2026-12-01", "Lee", "the-ipad-key"),
			want: `said's person must be a person's id, such as p4tq8n, not "Lee"`,
		},
		{
			name: "Claude's session file",
			said: section("2026-12-01", Claude, "the-ipad-key"),
			want: "said names a section of Claude's session file, but Claude keeps none: a session file is a person's",
		},
		{
			name: "a session file that doesn't exist",
			said: section("2026-12-02", lee, "the-ipad-key"),
			want: "said .ledger/sessions/2026/12/02-p4tq8n.md#the-ipad-key, but .ledger/sessions/2026/12/02-p4tq8n.md does not exist",
		},
		{
			name: "another person's session file of the day, which doesn't exist",
			said: section("2026-12-01", dalia, "the-ipad-key"),
			want: "said .ledger/sessions/2026/12/01-p7dxw2.md#the-ipad-key, but .ledger/sessions/2026/12/01-p7dxw2.md does not exist",
		},
		{
			name: "a heading a session file doesn't have",
			said: section("2026-12-01", lee, "nothing-here"),
			want: `said .ledger/sessions/2026/12/01-p4tq8n.md#nothing-here, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "nothing-here"` + sessionHeadings,
		},
		{
			name: "a heading only in fenced code",
			said: section("2026-12-01", lee, "comment"),
			want: `said .ledger/sessions/2026/12/01-p4tq8n.md#comment, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "comment"` + sessionHeadings,
		},
		{
			name: "a file that isn't frozen",
			said: frozen("plan.md#where-we-are"),
			want: "said plan.md#where-we-are, but plan.md is not frozen in .ledger.toml",
		},
		{
			name: "a path that climbs out of .ledger",
			said: frozen("history/../sessions/2026-12-01.md#the-ipad-key"),
			want: notAPlace + `"history/../sessions/2026-12-01.md#the-ipad-key"`,
		},
		{
			name: "a path that isn't plain",
			said: frozen("history/space-homing/../space-homing/log.md#decision"),
			want: notAPlace + `"history/space-homing/../space-homing/log.md#decision"`,
		},
		{
			name: "a zeroth match",
			said: frozen(frozenLog + "decision~0"),
			want: notAPlace + `"history/space-homing/log.md#decision~0"`,
		},
		{
			name: "a frozen file that doesn't exist",
			said: frozen("history/nowhere.md#decision"),
			want: "said history/nowhere.md#decision, but history/nowhere.md does not exist",
		},
		{
			name: "a heading under a parent it isn't under",
			said: frozen(frozenLog + "placement-route/indented-note"),
			want: `said history/space-homing/log.md#placement-route/indented-note, but history/space-homing/log.md has no heading "placement-route/indented-note"` + frozenHeadings,
		},
		{
			name: "a path in the wrong order",
			said: frozen(frozenLog + "decision/other-route"),
			want: `said history/space-homing/log.md#decision/other-route, but history/space-homing/log.md has no heading "decision/other-route"` + frozenHeadings,
		},
		{
			name: "an indented heading as the child of its sibling",
			said: frozen(frozenLog + "other-route/decision/indented-note"),
			want: `said history/space-homing/log.md#other-route/decision/indented-note, but history/space-homing/log.md has no heading "other-route/decision/indented-note"` + frozenHeadings,
		},
		{
			name: "a match past the last",
			said: frozen(frozenLog + "decision~3"),
			want: `said history/space-homing/log.md#decision~3, but history/space-homing/log.md has the heading "decision" only twice`,
		},
		{
			name: "a second match of a path found once",
			said: frozen(frozenLog + "placement-route/decision~2"),
			want: `said history/space-homing/log.md#placement-route/decision~2, but history/space-homing/log.md has the heading "placement-route/decision" only once`,
		},
		{
			name: "a heading inside fenced code in a frozen file",
			said: frozen(frozenLog + "fenced-inner"),
			want: `said history/space-homing/log.md#fenced-inner, but history/space-homing/log.md has no heading "fenced-inner"` + frozenHeadings,
		},
		{
			name: "a heading indented four spaces, which is code",
			said: frozen(frozenLog + "indented-four-is-code"),
			want: `said history/space-homing/log.md#indented-four-is-code, but history/space-homing/log.md has no heading "indented-four-is-code"` + frozenHeadings,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := placesWorld(t)

			l := Line{Num: 4, Entry: Entry{Said: tt.said}}

			problems := append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...)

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
	l := Line{Entry: Entry{Said: said, Cites: []Place{frozen(frozenLog + "other-route/decision"), section("2026-12-01", lee, "nothing"), frozen("elsewhere#x")}}}

	got := errorTexts(append(Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})...))

	want := []string{
		"new entry: cites elsewhere#x, but elsewhere is not frozen in .ledger.toml",
		`new entry: cites .ledger/sessions/2026/12/01-p4tq8n.md#nothing, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "nothing"` + sessionHeadings,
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
			"sessions/2026/12/01-p4tq8n.md", "history", "src/main.go", "../src/main.go", "~/notes.md", "/etc/hosts", "https://example.com/x",
			"../../outside.md", "../.git/HEAD", "../data/big.csv",
		},
		Sources: []ID{"R6", "R7"},
		Related: []ID{"D1", "R12"},
	}

	got := errorTexts(Missing(t.Context(), Line{Num: 3, Entry: e}, w.files, w.files.reports, Moves{}))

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
	w.files.text["product/keys.md"] = "# Keys\n"
	l := Line{Num: 3, Entry: Entry{Evidence: []string{"notes/b2.txt", ".ledger/product/keys.md", "notes/b3.txt"}}}

	got := errorTexts(Missing(t.Context(), l, w.files, w.files.reports, Moves{}))

	const at = ".ledger/record.jsonl:3: "
	want := []string{
		at + "evidence notes/b2.txt is not in the working tree: a path in the record is read from .ledger/, so this names .ledger/notes/b2.txt; " +
			"the repository's notes/b2.txt is ../notes/b2.txt from there",
		at + "evidence .ledger/product/keys.md is not in the working tree: a path in the record is read from .ledger/, " +
			"so this names .ledger/.ledger/product/keys.md; the repository's .ledger/product/keys.md is product/keys.md from there",
		at + "evidence notes/b3.txt is not in the working tree",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Missing() = %q,\nwant %q", got, want)
	}
}

func TestMissingSaysWhereAReportTheSubjectLacksIs(t *testing.T) {
	w := placesWorld(t)
	w.files.unreported = map[int]string{7: "research/07-survey.md"}

	got := errorTexts(Missing(t.Context(), Line{Entry: Entry{Sources: []ID{"R7"}}}, w.files, w.files.reports, Moves{}))

	want := []string{"new entry: sources R7, whose report research/07-survey.md is not in the index: git add .ledger/research/07-survey.md"}
	if !slices.Equal(got, want) {
		t.Errorf("Missing() = %q, want %q", got, want)
	}
}

func TestAPlacesFormAndFileArePlaces(t *testing.T) {
	w := placesWorld(t)
	l := Line{Num: 2, Entry: Entry{
		Said:  section("2026-12-01", lee, "The iPad key"),
		Cites: []Place{section("2026-12-01", lee, "nowhere"), {Section: Section{Heading: "nowhere"}}, frozen("product.md#product")},
	}}

	places, missing := Places(l, w.files.Frozen), Missing(t.Context(), l, w.files, w.files.reports, Moves{})

	want := []string{
		`.ledger/record.jsonl:2: said's heading must be a heading's slug: lower-cased, its punctuation dropped and its spaces turned to hyphens, as billing, not "The iPad key"`,
		".ledger/record.jsonl:2: cites must name its section's day, person and heading, as " + wholeSection,
		".ledger/record.jsonl:2: cites product.md#product, but product.md is not frozen in .ledger.toml",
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

	want := `"said":"history/space-homing/log.md#other-route/decision",`
	if err != nil || !strings.Contains(string(w.log.text), want) {
		t.Errorf("add(said in a frozen file) = %v, writing %q; want its path kept, %s", err, w.log.text, want)
	}
}

func placesWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.files.text[leesFirst.Path()] = session + "\n## relies_on rule\n\n```\n## The iPad key\n# comment\n```\n"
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
	w.files.text[leesFirst.Path()] = text.String()

	problems := Missing(t.Context(), Line{Entry: Entry{Said: section("2026-12-01", lee, "nowhere")}}, w.files, w.files.reports, Moves{})

	if len(problems) != 1 || !strings.HasSuffix(problems[0].Error(), `"Part 30" (part-30), and 2 more`) {
		t.Errorf("Missing(said a heading a file of 32 hasn't) = %v, want thirty listed, and 2 more", problems)
	}
}

func TestAMissingHeadingInAFileWithNoneSaysSo(t *testing.T) {
	w := newWorld(t)
	w.files.text[leesFirst.Path()] = "No headings.\n"

	problems := Missing(t.Context(), Line{Entry: Entry{Said: section("2026-12-01", lee, "nowhere")}}, w.files, w.files.reports, Moves{})

	if len(problems) != 1 || !strings.HasSuffix(problems[0].Error(), `has no heading "nowhere"; it has no headings`) {
		t.Errorf("Missing(said a heading of a file with none) = %v", problems)
	}
}

func TestAddFillsInTheSectionASaidLeavesOut(t *testing.T) {
	tests := []struct {
		name     string
		keyboard Person
		said     any
		want     string
	}{
		{"the heading alone, in today's file of the person at the keyboard", lee, "billing", `{"day":"2026-12-11","person":"p4tq8n","heading":"billing"}`},
		{"the heading alone, at another person's keyboard", dalia, "billing", `{"day":"2026-12-11","person":"p7dxw2","heading":"billing"}`},
		{"the day and heading, in that day's file of the person at the keyboard", lee, obj{"day": "2026-12-01", "heading": "the-ipad-key"},
			`{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`},
		{"another person's file, by their name", dalia, obj{"day": "2026-12-01", "person": "Lee", "heading": "the-ipad-key"},
			`{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`},
		{"the whole section", dalia, saidJSON, `{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`},
		{"the file of one of the people who has left, by their id", lee, obj{"day": "2026-12-11", "person": "p9gxne", "heading": "billing"},
			`{"day":"2026-12-11","person":"p9gxne","heading":"billing"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.keyboard = tt.keyboard
			w.rules.People = people().With(Named[Person]{ID: "p9gxne", Name: "Natasha", Left: "2026-12-05"})
			for _, who := range []Person{lee, dalia, "p9gxne"} {
				w.files.text[Session{Day: "2026-12-11", Person: who}.Path()] = "# 11 Dec 2026\n\n## Billing\n"
			}

			_, err := w.add(dec("said", tt.said, "cites", []any{tt.said}))

			want := `"said":` + tt.want + `,"area":"ipad","title":"t","text":"x","cites":[` + tt.want + `]}`
			if err != nil || !strings.HasSuffix(string(w.log.text), want+"\n") {
				t.Errorf("add(said and cites %v) = %v, writing %q;\nwant it ending %s", tt.said, err, w.log.text, want)
			}
		})
	}
}

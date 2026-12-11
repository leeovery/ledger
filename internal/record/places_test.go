package record

import (
	"slices"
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

			if problems := Locations(Line{Entry: Entry{Said: tt.said}}, w.files); len(problems) > 0 {
				t.Errorf("Locations(said %s) = %v, want none", tt.said, problems)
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
			want: `said sessions/2026-12-01.md#nothing-here, but sessions/2026-12-01.md has no heading "nothing-here"`,
		},
		{
			name: "a heading only in fenced code",
			said: "sessions/2026-12-01.md#comment",
			want: `said sessions/2026-12-01.md#comment, but sessions/2026-12-01.md has no heading "comment"`,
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
			want: `said history/space-homing/log.md#placement-route/indented-note, but history/space-homing/log.md has no heading "placement-route/indented-note"`,
		},
		{
			name: "a path in the wrong order",
			said: frozenLog + "decision/other-route",
			want: `said history/space-homing/log.md#decision/other-route, but history/space-homing/log.md has no heading "decision/other-route"`,
		},
		{
			name: "an indented heading as the child of its sibling",
			said: frozenLog + "other-route/decision/indented-note",
			want: `said history/space-homing/log.md#other-route/decision/indented-note, but history/space-homing/log.md has no heading "other-route/decision/indented-note"`,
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
			want: `said history/space-homing/log.md#fenced-inner, but history/space-homing/log.md has no heading "fenced-inner"`,
		},
		{
			name: "a heading indented four spaces, which is code",
			said: frozenLog + "indented-four-is-code",
			want: `said history/space-homing/log.md#indented-four-is-code, but history/space-homing/log.md has no heading "indented-four-is-code"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := placesWorld(t)

			problems := Locations(Line{Num: 4, Entry: Entry{Said: tt.said}}, w.files)

			want := "record.jsonl:4: " + tt.want
			if len(problems) != 1 || problems[0].Error() != want {
				t.Errorf("Locations(said %s) = %v,\nwant [%s]", tt.said, problems, want)
			}
		})
	}
}

func TestEachCitesIsCheckedAsASaidIs(t *testing.T) {
	w := placesWorld(t)
	e := Entry{Said: said, Cites: []string{frozenLog + "other-route/decision", "sessions/2026-12-01.md#nothing", "elsewhere#x"}}

	var got []string
	for _, err := range Locations(Line{Entry: e}, w.files) {
		got = append(got, err.Error())
	}

	want := []string{
		`new entry: cites sessions/2026-12-01.md#nothing, but sessions/2026-12-01.md has no heading "nothing"`,
		"new entry: cites elsewhere#x, but elsewhere is not a session file, nor frozen in .ledger.toml",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Locations() = %q,\nwant %q", got, want)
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

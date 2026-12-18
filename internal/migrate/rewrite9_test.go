package migrate_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/record"
)

const (
	signedAt = "1111111111111111111111111111111111111111"
	builtIn  = "2222222222222222222222222222222222222222"
)

// finding is a finding on a line of the log, read at commits, naming
// evidence, each as its line holds it, as a JSON list's items, "" for none.
func finding(text, evidence, commits string) string {
	line := `{"type":"finding","id":"F1","date":"2026-12-01","by":"` + lee + `","said":{"day":"2026-12-01","person":"` + lee +
		`","heading":"the-ipad-key"},"area":"ipad","text":"` + text + `","known":"read"`
	if evidence != "" {
		line += `,"evidence":[` + evidence + `]`
	}
	if commits != "" {
		line += `,"commits":[` + commits + `]`
	}
	return line + "}"
}

func TestRewritesAllowsCommitsGainedAndCodeLeavingEvidenceAlone(t *testing.T) {
	old := finding("x", `"../main.go","../docs/a.md","specs/keys.md"`, "")
	tests := []struct {
		name string
		now  string
		want bool
	}{
		{"commits gained", finding("x", `"../main.go","../docs/a.md","specs/keys.md"`, `"`+signedAt+`"`), true},
		{"code moved from evidence into commits", finding("x", `"../docs/a.md","specs/keys.md"`, `"`+signedAt+`"`), true},
		{"code left evidence alone", finding("x", `"../docs/a.md","specs/keys.md"`, ""), true},
		{"the line unchanged", old, false},
		{"its text changed", finding("y", `"../main.go","../docs/a.md","specs/keys.md"`, `"`+signedAt+`"`), false},
		{"a path in .ledger/ left evidence", finding("x", `"../main.go","../docs/a.md"`, `"`+signedAt+`"`), false},
		{"evidence gained", finding("x", `"../main.go","../docs/a.md","specs/keys.md","../b.go"`, `"`+signedAt+`"`), false},
		{"evidence reordered", finding("x", `"../docs/a.md","../main.go","specs/keys.md"`, ""), false},
		{"its fields reordered alone", `{"id":"F1",` + strings.Replace(old, `"id":"F1",`, "", 1)[1:], false},
		{"spaced otherwise alone", strings.Replace(old, `,"text"`, `, "text"`, 1), false},
		{"not an entry", `{"type":"finding"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := migrate.Rewrites(old, tt.now, record.DefaultKinds()); got != tt.want {
				t.Errorf("Rewrites(%s, %s) = %t, want %t", old, tt.now, got, tt.want)
			}
		})
	}
}

func TestRewritesKeepsTheCommitsALineHeld(t *testing.T) {
	old := finding("x", "", `"`+signedAt+`"`)
	tests := []struct {
		name string
		now  string
		want bool
	}{
		{"one gained after them", finding("x", "", `"`+signedAt+`","`+builtIn+`"`), true},
		{"one gained before them", finding("x", "", `"`+builtIn+`","`+signedAt+`"`), false},
		{"one lost", finding("x", "", `"`+builtIn+`"`), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := migrate.Rewrites(old, tt.now, record.DefaultKinds()); got != tt.want {
				t.Errorf("Rewrites(%s, %s) = %t, want %t", old, tt.now, got, tt.want)
			}
		})
	}
}

// A line dropped, or changed beyond what the migration may, maps to
// nothing, so a check reading the commit before keeps it as it was.
// Two branches that each ran the migration leave one entry rewritten two
// ways: every other field the same, the commits or the evidence apart.
func TestRewrittenApartIsOneEntryRewrittenTwoWays(t *testing.T) {
	old := finding("x", `"../main.go","../docs/a.md"`, "")
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"commits apart", finding("x", `"../docs/a.md"`, `"`+signedAt+`"`), finding("x", `"../docs/a.md"`, `"`+builtIn+`"`), true},
		{"evidence apart", finding("x", `"../docs/a.md"`, `"`+signedAt+`"`), finding("x", `"../docs/b.md"`, `"`+signedAt+`"`), true},
		{"one a rewrite of the other", old, finding("x", `"../docs/a.md"`, `"`+signedAt+`"`), false},
		{"another field apart", finding("x", "", `"`+signedAt+`"`), finding("y", "", `"`+builtIn+`"`), false},
		{"the same line", old, old, false},
		{"its fields reordered alone", finding("x", "", `"`+signedAt+`"`), `{"id":"F1","type":"finding","date":"2026-12-01","by":"` + lee +
			`","said":{"day":"2026-12-01","person":"` + lee + `","heading":"the-ipad-key"},"area":"ipad","text":"x","known":"read","commits":["` + signedAt + `"]}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := migrate.RewrittenApart(tt.a, tt.b, record.DefaultKinds()); got != tt.want {
				t.Errorf("RewrittenApart(\n%s,\n%s) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestApartFromMapsEachLineToTheLinesHoldingItsEntryRewrittenOtherwise(t *testing.T) {
	ours := finding("x", "", `"`+signedAt+`"`)
	theirs := finding("x", "", `"`+builtIn+`"`)
	unrelated := finding("y", "", `"`+builtIn+`"`)
	old := finding("x", `"../main.go"`, "")

	got := migrate.ApartFrom([]string{ours, unrelated}, []string{ours, theirs, unrelated, old}, record.DefaultKinds())

	want := map[string][]string{ours: {theirs}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("ApartFrom = %v, want %v", got, want)
	}
}

func TestRewrittenMapsEachLineTheMigrationRewroteToWhatItBecame(t *testing.T) {
	kept := decided("D1", "kept", "")
	code := finding("x", `"../main.go"`, "")
	codeNow := finding("x", "", `"`+signedAt+`"`)
	signOff := decided("D2", "signed", `,"specs":["keys"]`)
	signOffChanged := decided("D2", "signed, and more", `,"specs":["keys"],"commits":["`+signedAt+`"]`)
	dropped := decided("D3", "dropped", "")
	old := strings.Join([]string{kept, code, signOff, dropped}, "\n") + "\n"
	now := strings.Join([]string{kept, codeNow, signOffChanged}, "\n") + "\n"

	got := migrate.Rewritten([]byte(old), []byte(now), record.DefaultKinds())

	if want := map[string]string{code: codeNow}; !maps.Equal(got, want) {
		t.Errorf("Rewritten() = %q, want %q", got, want)
	}
}

func TestBecameReplacesEveryCopyOfALineKeepingItsLineBreak(t *testing.T) {
	log := "a\r\nb\na\n"

	got := string(migrate.Became([]byte(log), map[string]string{"a": "A"}))

	if want := "A\r\nb\nA\n"; got != want {
		t.Errorf("Became(%q, a to A) = %q, want %q", log, got, want)
	}
}

func TestCrossesRewriteIsAMoveFromBeforeFormat9ToItOrLater(t *testing.T) {
	tests := []struct {
		name     string
		from, to int
		want     bool
	}{
		{"8 to 9", 8, 9, true},
		{"2 to 9", 2, 9, true},
		{"8 to 10", 8, 10, true},
		{"9 to 9", 9, 9, false},
		{"9 to 10", 9, 10, false},
		{"7 to 8", 7, 8, false},
		{"no settings to 9", 0, 9, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := migrate.CrossesRewrite(tt.from, tt.to); got != tt.want {
				t.Errorf("CrossesRewrite(%d, %d) = %t, want %t", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

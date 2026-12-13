package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentOnAnEmptyRecord(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger agent = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "agent-empty", stdout)
}

func TestAgentWithWorkWaiting(t *testing.T) {
	l := newLedger(t)
	history(l)
	for i := range 10 {
		l.add(entry("question", "by", q("Claude"), "said", q(said), "area", q("keys"), "text", q(fmt.Sprintf("Key %d?", i+1))))
	}
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026-12-11.md"), "# 11 Dec 2026\n")

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger agent = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "agent-waiting", stdout)
}

func TestAgentListsEveryOpenQuestionWhenTenOrFewer(t *testing.T) {
	l := newLedger(t)
	history(l)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	want := "open questions for Lee: 1, all below\n- Q2: And on a keyboard without one?\nClaude's calls not agreed: D2\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("ledger agent with one open question:\n%s\nwant it to hold %q", stdout, want)
	}
}

func TestAgentSaysTheGitHooksAreOffInGithooksWords(t *testing.T) {
	l := newLedger(t)
	l.removeHooks()

	_, stdout, _ := l.run(t.Context(), "", "agent")

	want := "\ngit hooks are off, so nothing checks the record before a commit or a push: .git/hooks/pre-commit isn't there, .git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push isn't there; run ledger init\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("ledger agent in a fresh clone:\n%s\nwant the line %q", stdout, want)
	}
}

func TestAgentSaysNothingOfGitHooksThatAreOn(t *testing.T) {
	l := newLedger(t)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(stdout, "git hooks are off") {
		t.Errorf("ledger agent with the hooks on:\n%s\nwant nothing said of them", stdout)
	}
}

func TestAgentWordsThePracticeForTheProjectsOwner(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Sam\"\n")

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(stdout, "Lee") || !strings.Contains(stdout, "Sam is the owner") {
		t.Errorf("ledger agent for Sam's project:\n%s\nwant Sam named the owner, and Lee nowhere", stdout)
	}
}

// Each example the practice gives is one ledger add takes, so Claude can
// copy any of them.
func TestThePracticesExamplesAreEntriesAddAccepts(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026-12-11.md"), "# 11 Dec 2026\n\n## Billing\n")
	l.add(
		dec(), // D1, Lee's
		dec("by", q("Claude"), "title", q("Hold")), // D2, Claude's call
		entry("question", "by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q("Which key?")),
		entry("question", "by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q("A pedal?")),
		entry("finding", "by", q("Claude"), "said", q(said), "area", q("ipad"), "text", q("Keys arrive."), "known", q("measured")),
		entry("experiment", "by", q("Claude"), "said", q(said), "area", q("ipad"), "title", q("Media keys"),
			"question", q("Do they arrive?"), "method", q("Log them."), "status", q("planned"),
			"prediction", q("They do."), "rule", q("Ship if they do.")),
	)
	_, practice, _ := l.run(t.Context(), "", "agent")

	var examples []string
	for line := range strings.Lines(practice) {
		if strings.HasPrefix(line, `{"type":`) {
			examples = append(examples, line)
		}
	}
	if len(examples) != 10 {
		t.Fatalf("the practice gives %d examples, want one for each of the 10 entry types", len(examples))
	}
	for _, e := range examples {
		if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
			t.Errorf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

func TestAgentOutsideAProjectSaysItIsNotSetUp(t *testing.T) {
	l := newLedger(t)
	l.root = t.TempDir()

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	want := "ledger: this project isn't set up for Ledger: there's no .ledger.toml at " + l.root + "\nfix: ledger setup\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger agent outside a project = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}

func TestAgentClose(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{golden: "agent-close", args: []string{"agent", "close"}},
		{golden: "agent-close-since", args: []string{"agent", "close", "--since", "2026-12-03"}},
		{golden: "agent-close-area", args: []string{"agent", "close", "--area", "keys"}},
		{golden: "agent-close-nothing", args: []string{"agent", "close", "--since", "2026-12-12"}},
	}
	l := newLedger(t)
	for _, day := range []string{"2026-12-02", "2026-12-03", "2026-12-05"} {
		write(t, filepath.Join(l.root, ".ledger", "sessions", day+".md"), "# A day\n\n## The keys\n")
	}
	l.add(
		dec(),
		dec("area", q("keys"), "said", q("sessions/2026-12-05.md#the-keys"), "cites", `["sessions/2026-12-02.md#the-keys"]`),
	)
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %s = %d, stderr %q", strings.Join(tt.args, " "), code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestAgentSpec(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "agent", "spec")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger agent spec = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "agent-spec", stdout)
}

// Each example the spec practice gives is one ledger add takes, so Claude
// can copy any of them.
func TestTheSpecPracticesExamplesAreEntriesAddAccepts(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026-12-11.md"), "# 11 Dec 2026\n\n## Billing\n")
	write(t, filepath.Join(l.root, ".ledger", "specs", "billing.md"), "# Billing\n")
	l.add(
		dec(),                      // D1, the billing work's
		dec(),                      // D2, the billing work's
		dec("area", q("accounts")), // D3, another area's
		entry("question", "by", q("Lee"), "said", q(said), "area", q("ipad"), "text", q("Which key?")),
	)
	_, practice, _ := l.run(t.Context(), "", "agent", "spec")

	var examples []string
	for line := range strings.Lines(practice) {
		if strings.HasPrefix(line, `{"type":`) {
			examples = append(examples, line)
		}
	}
	if len(examples) != 4 {
		t.Fatalf("the spec practice gives %d examples, want 4: a sign-off, a note on a decision built, a scrapping and a question dropped", len(examples))
	}
	for _, e := range examples {
		if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
			t.Errorf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

func TestAgentCloseRefuses(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		want     string
	}{
		{"both scopes", []string{"agent", "close", "--area", "ipad", "--since", "2026-12-01"}, 2,
			"ledger: agent close takes --area or --since, not both\n"},
		{"an area with no name", []string{"agent", "close", "--area", ""}, 2,
			"ledger: --area takes an area's name\n"},
		{"a date that isn't a day", []string{"agent", "close", "--since", "2026-12-32"}, 2,
			"ledger: --since: date must be a day, such as 2026-12-11, not \"2026-12-32\"\n"},
		{"an area no entry is in", []string{"agent", "close", "--area", "pedals"}, 1,
			"ledger: no entry is in area \"pedals\": the record has no entries\n"},
	}
	l := newLedger(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != tt.wantCode || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %s = %d, stdout %q, stderr %q; want %d and %q", strings.Join(tt.args, " "), code, stdout, stderr, tt.wantCode, tt.want)
			}
		})
	}
}

func TestCheckAndAgentEachSayTheyCantConfirmTheProjectsOwnHooks(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(l.root, ".husky")+"\n")
	for _, name := range []string{"pre-commit", "pre-merge-commit", "pre-push"} {
		write(t, filepath.Join(l.root, ".husky", name), "npx lint-staged\nledger hook "+name+"\n")
	}

	_, checkOut, _ := l.run(t.Context(), "", "check")
	_, agentOut, _ := l.run(t.Context(), "", "agent")

	const report = "Ledger can't confirm git's hooks check the record: core.hooksPath is .husky; ledger init says what each must run\n"
	if !strings.Contains(checkOut, report) {
		t.Errorf("ledger check with husky's hooks = %q, want it to say %q", checkOut, report)
	}
	if !strings.Contains(agentOut, "\n"+report) {
		t.Errorf("ledger agent with husky's hooks:\n%s\nwant it to say %q", agentOut, report)
	}
}

func TestAgentNamesEachPagePastItsOwnLimitInOneLineAfterTheLiveSpecs(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "product.md"), strings.Repeat("- A point.\n", 301))
	write(t, filepath.Join(l.root, ".ledger", "now.md"), strings.Repeat("- A thread.\n", 41))
	write(t, filepath.Join(l.root, ".ledger", "glossary.md"), strings.Repeat("- A word.\n", 300))

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	want := "live specs: none\npages past their limit: .ledger/product.md (301 lines, limit 300), .ledger/now.md (41 lines, limit 40)\n\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
		t.Errorf("ledger agent = %d, stderr %q, with two pages past their limits:\n%s\nwant it to hold %q", code, stderr, stdout, want)
	}
}

func TestAgentLeavesThePagesPastTheirLimitOutWithNone(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 2\nowner = \"Lee\"\npage_limits = { \".ledger/now.md\" = 50 }\n")
	write(t, filepath.Join(l.root, ".ledger", "now.md"), strings.Repeat("- A thread.\n", 45))

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "\nlive specs: ") || strings.Contains(stdout, "past their limit") {
		t.Errorf("ledger agent = %d, stderr %q, with now.md under the limit page_limits gives it:\n%s\nwant the live specs and no line of pages past their limit", code, stderr, stdout)
	}
}

func TestAgentNamesThePageOfWhatIsInFlightAtTheRecordsFormat(t *testing.T) {
	tests := []struct {
		format int
		page   string
	}{
		{1, ".ledger/plan.md"},
		{2, ".ledger/now.md"},
	}
	for _, tt := range tests {
		t.Run(tt.page, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger.toml"), fmt.Sprintf("format = %d\nowner = \"Lee\"\n", tt.format))

			_, stdout, _ := l.run(t.Context(), "", "agent")

			want := "\nread first: " + tt.page + ", then .ledger/sessions/2026-12-01.md, the latest session file\n"
			if !strings.Contains(stdout, want) {
				t.Errorf("ledger agent at format %d:\n%s\nwant it to hold %q", tt.format, stdout, want)
			}
		})
	}
}

func TestAgentSaysAPageItCantReadAndStillPrintsThePractice(t *testing.T) {
	l := newLedger(t)
	glossary := filepath.Join(l.root, ".ledger", "glossary.md")
	write(t, glossary, "# Glossary\n")
	if err := os.Chmod(glossary, 0); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "Ledger can't read the record or one of its pages") ||
		!strings.Contains(stdout, ".ledger/glossary.md") || !strings.Contains(stdout, "\n# How to keep the record\n") {
		t.Errorf("ledger agent = %d, stderr %q, with the glossary unreadable:\n%s\nwant it to say it can't read the glossary, then the practice", code, stderr, stdout)
	}
}

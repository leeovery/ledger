package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/record/recordtest"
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
		l.add(entry("question", "by", q("Claude"), "said", said, "area", q("keys"), "text", q(fmt.Sprintf("Key %d?", i+1))))
	}
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n")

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

	want := "open questions for Lee: 1, all below\n- Q2: And on a keyboard without one?\nClaude's calls from their sessions, not agreed: D2\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("ledger agent with one open question:\n%s\nwant it to hold %q", stdout, want)
	}
}

// claudesCallsOnD1 is D1, then n of Claude's calls relying on it, then D1
// replaced, so each call is affected too.
func claudesCallsOnD1(l *ledger, n int) {
	l.add(dec("title", q("One key")))
	for i := range n {
		l.add(dec("by", q("Claude"), "title", q(fmt.Sprintf("Call %d", i+1)), "relies_on", `["D1"]`))
	}
	l.add(dec("title", q("Either key"), "replaces", `["D1"]`, "reason", q("new-fact")))
}

func TestTheSummaryAndOverviewListTheFirstTenCallsAndAffected(t *testing.T) {
	tests := []struct {
		name  string
		calls int
		want  string
	}{
		{
			name:  "ten",
			calls: 10,
			want: "Claude's calls from their sessions, not agreed: D2, D3, D4, D5, D6, D7, D8, D9, D10, D11\n" +
				"affected: D2, D3, D4, D5, D6, D7, D8, D9, D10, D11\n",
		},
		{
			name:  "eleven",
			calls: 11,
			want: "Claude's calls from their sessions, not agreed: 11, the first 10: D2, D3, D4, D5, D6, D7, D8, D9, D10, D11; ledger list --unagreed lists them all\n" +
				"affected: 11, the first 10: D2, D3, D4, D5, D6, D7, D8, D9, D10, D11; ledger affected lists them all\n",
		},
	}
	for _, tt := range tests {
		for _, command := range []string{"agent", "overview"} {
			t.Run(tt.name+"/"+command, func(t *testing.T) {
				l := newLedger(t)
				claudesCallsOnD1(l, tt.calls)

				_, stdout, _ := l.run(t.Context(), "", command)

				if !strings.Contains(stdout, tt.want) {
					t.Errorf("ledger %s with %d calls:\n%s\nwant it to hold %q", command, tt.calls, stdout, tt.want)
				}
			})
		}
	}
}

func TestAgentSaysTheGitHooksAreOffInGithooksWords(t *testing.T) {
	l := newLedger(t)
	l.removeHooks()

	_, stdout, _ := l.run(t.Context(), "", "agent")

	want := "\ngit hooks are off, so nothing checks the record before a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config and hook.ledger-pre-push isn't in git's config; run ledger init\n"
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

func TestAgentSaysWhatIsMissingOfLedgersClaudeCodeSetup(t *testing.T) {
	l := newLedger(t)
	l.removeClaudeSetup()

	_, stdout, _ := l.run(t.Context(), "", "agent")

	checkGolden(t, "agent-claude-setup-missing", stdout)
}

// summaryOf is the summary ledger agent printed as stdout, the practice
// after it cut away.
func summaryOf(stdout string) string {
	summary, _, _ := strings.Cut(stdout, "\n# How to keep the record\n")
	return summary
}

func TestAgentWordsThePracticeForThePersonAtTheKeyboard(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), "people = [\n  { id = \"p8nbdy\", name = \"Sam\" },\n]\n")
	l.git.Stdout(personRead, "global\tp8nbdy\n")

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(stdout, "Lee") || !strings.Contains(stdout, "at the keyboard: Sam\n") || !strings.Contains(stdout, "You're talking with Sam, the person at the keyboard: speak to Sam by name.") {
		t.Errorf("ledger agent at Sam's keyboard:\n%s\nwant Sam at the keyboard, the practice spoken to Sam, and Lee nowhere", stdout)
	}
}

func TestTheSummaryNamesEachPersonTheSessionFilesToReadAcrossAMonthsEnd(t *testing.T) {
	sessionOf := func(day, who string) string { return ".ledger/sessions/2026/" + day + "-" + who + ".md" }
	tests := []struct {
		name  string
		me    string
		read  string
		today string
	}{
		{
			name: "Lee, whose latest is last month's, and Dalia's since it",
			me:   lee,
			read: "read first: .ledger/now.md, then " + sessionOf("11/28", lee) + ", Lee's latest session file, then those others wrote since: " +
				sessionOf("11/30", dalia) + " (Dalia), " + sessionOf("12/02", dalia) + " (Dalia)",
			today: "today's session file: " + sessionOf("12/11", lee) + ", not started",
		},
		{
			name:  "Dalia, whose latest is the newest",
			me:    dalia,
			read:  "read first: .ledger/now.md, then " + sessionOf("12/02", dalia) + ", Dalia's latest session file",
			today: "today's session file: " + sessionOf("12/11", dalia) + ", not started",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			if err := os.Remove(filepath.Join(l.root, filepath.FromSlash(sessionPath))); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{sessionOf("11/20", lee), sessionOf("11/28", lee), sessionOf("11/27", dalia), sessionOf("11/30", dalia), sessionOf("12/02", dalia)} {
				write(t, filepath.Join(l.root, filepath.FromSlash(f)), session)
			}
			l.git.Stdout(personRead, "global\t"+tt.me+"\n")

			_, stdout, _ := l.run(t.Context(), "", "agent")

			if want := "\n" + tt.read + "\n" + tt.today + "\n"; !strings.Contains(stdout, want) {
				t.Errorf("ledger agent:\n%s\nwant it to hold %q", stdout, want)
			}
		})
	}
}

// Each example the practice and the entries topic give is one ledger add
// takes, so Claude can copy any of them.
func TestThePracticesAndEntriesExamplesAreEntriesAddAccepts(t *testing.T) {
	l := newLedger(t)
	// The ids the examples name, then those they draw.
	l.ids = recordtest.Drawn(t, "D7k2mx", "D4hq9r", "Q3vb8n", "Q9fz2c", "F5tw7p", "E8mj3d", "D9pq5s", "Q7hk4w", "F3xc6v", "E2gd8z")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n\n## Billing\n")
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), "people = [\n  { id = \""+lee+"\", name = \"Lee\" },\n  { id = \""+dana+"\", name = \"Dana\" },\n]\n\ncontacts = [\n  { id = \""+counsel+"\", name = \"counsel\" },\n]\n")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+dana+".md"), "# 11 Dec 2026\n\n## Billing\n")
	// The doc its decision cites, and where its move takes it.
	for _, f := range []string{"docs/billing.md", ".ledger/history/billing.md"} {
		write(t, filepath.Join(l.root, filepath.FromSlash(f)), "# Billing\n")
	}
	l.add(
		dec(), // D7k2mx, Lee's
		dec("by", q("Claude"), "title", q("Hold")), // D4hq9r, Claude's call
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")),
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("A pedal?")),
		entry("finding", "by", q("Claude"), "said", said, "area", q("ipad"), "text", q("Keys arrive."), "known", q("measured")),
		entry("experiment", "by", q("Claude"), "said", said, "area", q("ipad"), "title", q("Media keys"),
			"question", q("Do they arrive?"), "method", q("Log them."), "status", q("planned"),
			"prediction", q("They do."), "rule", q("Ship if they do.")),
	)
	_, practice, _ := l.run(t.Context(), "", "agent")
	_, entries, _ := l.run(t.Context(), "", "agent", "entries")
	holdingTheCommitsIn(l, practice+entries)

	inPractice, inEntries := examplesIn(practice), examplesIn(entries)
	if len(inPractice) != 1 || len(inEntries) != 14 {
		t.Fatalf("the practice gives %d examples and ledger agent entries %d, want a note on a decision built, then one for each of the 14 entry types", len(inPractice), len(inEntries))
	}
	examples := slices.Concat(inPractice, inEntries)
	for _, e := range examples {
		if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
			t.Errorf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

// examplesIn are the entries text gives as examples, a line each.
func examplesIn(text string) []string {
	var out []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, `{"type":`) {
			out = append(out, line)
		}
	}
	return out
}

// dana is the person the entries topic's examples name a place in the session
// file of, beside Lee at the keyboard.
const dana = "p3dnav"

// Where the record knows no one at the keyboard, the texts' examples
// name them by a placeholder that ledger add takes for no one, so Claude
// never records an example as someone else.
func TestExamplesToNoOneTheRecordKnowsAreRefusedByAdd(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"the entries topic", agent.Entries("", record.DefaultKinds())},
		{"the spec practice", agent.Spec("")},
		{"the people topic", agent.People("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n\n## Billing\n")

			var named int
			for line := range strings.Lines(tt.text) {
				if !strings.HasPrefix(line, `{"type":`) || !strings.Contains(line, agent.Placeholder) {
					continue
				}
				named++
				if code, _, stderr := l.run(t.Context(), line, "add"); code != 1 || !strings.Contains(stderr, agent.Placeholder) {
					t.Errorf("ledger add %s = %d, stderr %q; want it refused, naming %s", line, code, stderr, agent.Placeholder)
				}
			}
			if named == 0 || strings.Contains(tt.text, `"by":"`+agent.AtKeyboard+`"`) {
				t.Errorf("%s names no one by %s, or names %q in an example", tt.name, agent.Placeholder, agent.AtKeyboard)
			}
		})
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
	for _, day := range []string{"02", "03", "05"} {
		write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", day+"-"+lee+".md"), "# A day\n\n## The keys\n")
	}
	l.add(
		dec(),
		dec("area", q("keys"), "said", `{"day":"2026-12-05","heading":"the-keys"}`, "cites", `[{"day":"2026-12-02","heading":"the-keys"}]`),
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
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n\n## Billing\n")
	write(t, filepath.Join(l.root, ".ledger", "specs", "billing.md"), "# Billing\n")
	// The ids the spec practice names, the sign-off its first example draws
	// among them, then the scrapping's.
	l.ids = recordtest.Drawn(t, "D7k2mx", "D4hq9r", "Q3vb8n", "D6wn3t", "D9pq5s")
	l.add(
		dec(), // D7k2mx
		dec(), // D4hq9r
		entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?")),
	)
	_, practice, _ := l.run(t.Context(), "", "agent", "spec")
	holdingTheCommitsIn(l, practice)

	examples := examplesIn(practice)
	if len(examples) != 3 {
		t.Fatalf("the spec practice gives %d examples, want 3: a sign-off, a scrapping and a question dropped", len(examples))
	}
	for _, e := range examples {
		if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
			t.Errorf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

func TestAgentTopics(t *testing.T) {
	for _, topic := range []string{"entries", "merge", "people", "encryption", "tidy"} {
		t.Run(topic, func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", "agent", topic)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger agent %s = %d, stderr %q", topic, code, stderr)
			}
			checkGolden(t, "agent-"+topic, stdout)
		})
	}
}

// Each example a topic gives is one ledger add takes, so Claude can copy
// any of them. The encryption topic records nothing, so gives none.
func TestTheTopicsExamplesAreEntriesAddAccepts(t *testing.T) {
	tests := []struct {
		topic string
		want  int
	}{
		{"people", 3},
		{"encryption", 0},
	}
	for _, tt := range tests {
		t.Run(tt.topic, func(t *testing.T) {
			l := newLedger(t)
			// The question the people topic hands on, then the ids its
			// examples draw.
			l.ids = recordtest.Drawn(t, "Q9fz2c", "Q7hk4w", "D9pq5s")
			write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n\n## Billing\n")
			l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "for", q("Dalia"), "text", q("Which key?")))
			_, text, _ := l.run(t.Context(), "", "agent", tt.topic)

			examples := examplesIn(text)
			if len(examples) != tt.want {
				t.Fatalf("ledger agent %s gives %d examples, want %d", tt.topic, len(examples), tt.want)
			}
			for _, e := range examples {
				if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
					t.Errorf("ledger add %s = %d: %s", e, code, stderr)
				}
			}
		})
	}
}

// Each example the tidy guide gives is one ledger add takes, on a record
// whose entries cite what its moves move.
func TestTheTidyGuidesExamplesAreEntriesAddAccepts(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "11-"+lee+".md"), "# 11 Dec 2026\n\n## Tidying\n")
	for _, f := range []string{
		"access-design.md", "plans/phases.md", "notes/survey.md",
		"docs/access.md", ".ledger/history/plans/phases.md", ".ledger/research/03-survey.md",
	} {
		write(t, filepath.Join(l.root, filepath.FromSlash(f)), "# Notes\n")
	}
	_, guide, _ := l.run(t.Context(), "", "agent", "tidy")
	holdingTheCommitsIn(l, guide)
	rewritten := regexp.MustCompile(`"commit":"([0-9a-f]{40})"`).FindStringSubmatch(guide)
	if rewritten == nil {
		t.Fatal("the tidy guide moves no commit")
	}
	l.add(dec("evidence", `["../access-design.md","../plans/phases.md","../notes/survey.md"]`, "commits", `["`+rewritten[1]+`"]`))

	examples := examplesIn(guide)
	if len(examples) != 4 {
		t.Fatalf("the tidy guide gives %d examples, want a move of a file, a folder, a file to a report, and a commit", len(examples))
	}
	for _, e := range examples {
		if code, _, stderr := l.run(t.Context(), e, "add"); code != 0 {
			t.Errorf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

// holdingTheCommitsIn is l's repository holding each commit text names, in
// full, as its examples give them.
func holdingTheCommitsIn(l *ledger, text string) {
	for _, c := range regexp.MustCompile(`\b[0-9a-f]{40}\b`).FindAllString(text, -1) {
		l.git.Stdout("rev-parse --verify --quiet --end-of-options "+c+"^{commit}", c+"\n")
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

// hooksFaults are git hooks that don't check the record, each arranged in
// a project, with the report githooks words for it.
var hooksFaults = []struct {
	name    string
	arrange func(l *ledger)
	report  string
}{
	{
		name: "an entry disabled",
		arrange: func(l *ledger) {
			l.git.Stdout(githookstest.Entries, githookstest.Ledgers(l.binary, githooks.Names()...)+githookstest.Setting("hook.ledger-pre-push.enabled", "false"))
		},
		report: "git hooks are off, so nothing checks the record before a push: hook.ledger-pre-push.enabled is false; " +
			"unset it with git config --unset hook.ledger-pre-push.enabled\n",
	},
	{
		name:    "a git that runs no config hooks",
		arrange: func(l *ledger) { l.git.Exit(githookstest.Probe, 129) },
		report:  "git hooks are off, so nothing checks the record before a commit or a push: the git on the PATH runs no config hooks; upgrade git, then run ledger init\n",
	},
}

func TestCheckAndAgentEachSayWhyTheGitHooksAreOffInTheSameWords(t *testing.T) {
	for _, tt := range hooksFaults {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			tt.arrange(l)

			_, checkOut, _ := l.run(t.Context(), "", "check")
			_, agentOut, _ := l.run(t.Context(), "", "agent")

			if want := "report: " + tt.report; checkOut != want {
				t.Errorf("ledger check with %s = %q, want %q", tt.name, checkOut, want)
			}
			if !strings.Contains(agentOut, "\n"+tt.report) {
				t.Errorf("ledger agent with %s:\n%s\nwant it to say %q", tt.name, agentOut, tt.report)
			}
		})
	}
}

func TestGitHooksSayWhyTheGitHooksAreOffInTheSameWordsAndPass(t *testing.T) {
	runs := []struct {
		stdin bool
		args  []string
	}{
		{false, []string{"hook", "pre-commit"}},
		{false, []string{"hook", "pre-merge-commit"}},
		{true, []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}},
	}
	for _, tt := range hooksFaults {
		for _, run := range runs {
			t.Run(tt.name+", "+run.args[1], func(t *testing.T) {
				l, push := passing(t)
				tt.arrange(l)
				stdin := ""
				if run.stdin {
					stdin = push
				}

				code, stdout, stderr := l.run(t.Context(), stdin, run.args...)

				if want := "report: " + tt.report; code != 0 || stdout != "" || stderr != want {
					t.Errorf("ledger %s with %s = %d, stdout %q, stderr %q; want 0, nothing and %q", strings.Join(run.args, " "), tt.name, code, stdout, stderr, want)
				}
			})
		}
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
	write(t, filepath.Join(l.root, ".ledger.toml"), settingsWith("page_limits = { \".ledger/now.md\" = 50 }\n"))
	write(t, filepath.Join(l.root, ".ledger", "now.md"), strings.Repeat("- A thread.\n", 45))

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "\nlive specs: ") || strings.Contains(stdout, "past their limit") {
		t.Errorf("ledger agent = %d, stderr %q, with now.md under the limit page_limits gives it:\n%s\nwant the live specs and no line of pages past their limit", code, stderr, stdout)
	}
}

func TestAgentNamesNoDocPagesRegistersPastTheDefaultLimit(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), settingsWith("pages = [\"docs/*.md\"]\n"))
	write(t, filepath.Join(l.root, "docs", "build.md"), strings.Repeat("- A change.\n", 1000))
	write(t, filepath.Join(l.root, ".ledger", "product.md"), strings.Repeat("- A point.\n", 301))

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	want := "pages past their limit: .ledger/product.md (301 lines, limit 300)\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
		t.Errorf("ledger agent = %d, stderr %q, with a doc pages registers past 300 lines:\n%s\nwant it to hold %q", code, stderr, stdout, want)
	}
}

// loggedDecisions are n of Lee's decisions of 1 Dec, as lines of the log,
// numbered from first.
func loggedDecisions(first, n int) string {
	var log strings.Builder
	for i := range n {
		fmt.Fprintf(&log, `{"type":"decision","id":"D%d","date":"2026-12-01","by":"%s","said":%s,"area":"ipad","title":"t","text":"x"}`+"\n", first+i, lee, saidLine)
	}
	return log.String()
}

// firstReadDue is the summary's line on a record of 100 of loggedDecisions.
const firstReadDue = "closing read due: 100 decisions and no closing read yet; ledger agent close --since 2026-12-01 prints its brief\n"

func TestAgentSaysAClosingReadIsDueOnlyWhileOneIs(t *testing.T) {
	const readOn4Dec = `{"type":"read","date":"2026-12-04","by":"Claude","with":"` + lee + `","said":` + saidLine + `,"since":"2026-12-01"}` + "\n"
	tests := []struct {
		name, log, want string
	}{
		{"99 decisions", loggedDecisions(1, 99), ""},
		{"100 decisions", loggedDecisions(1, 100), firstReadDue},
		{"99 decisions since a read", loggedDecisions(1, 100) + readOn4Dec + loggedDecisions(101, 99), ""},
		{
			"104 decisions since a read", loggedDecisions(1, 100) + readOn4Dec + loggedDecisions(101, 104),
			"closing read due: 104 decisions since the last, on 2026-12-04; ledger agent close --since 2026-12-04 prints its brief\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), tt.log)
			write(t, filepath.Join(l.root, ".ledger", "product.md"), strings.Repeat("- A point.\n", 301))

			for _, args := range [][]string{{"agent"}, {"hook", "session-start"}} {
				code, stdout, stderr := l.run(t.Context(), "", args...)

				want := "\npages past their limit: .ledger/product.md (301 lines, limit 300)\n" + tt.want + "\n# How to keep the record\n"
				if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
					t.Errorf("ledger %q of %s = %d, stderr %q:\n%s\nwant it to hold %q", args, tt.name, code, stderr, stdout, want)
				}
			}
			if code, stdout, stderr := l.run(t.Context(), "", "check"); code != 0 || strings.Contains(stdout+stderr, "closing read") {
				t.Errorf("ledger check of %s = %d, stdout %q, stderr %q; want 0, and nothing said of a closing read", tt.name, code, stdout, stderr)
			}
		})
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
			l.writes = tt.format

			_, stdout, _ := l.run(t.Context(), "", "agent")

			want := "\nread first: " + tt.page + ","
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

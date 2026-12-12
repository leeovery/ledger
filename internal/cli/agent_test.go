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

func TestAgentSaysWhenTheGitHooksAreOff(t *testing.T) {
	const calls = "#!/bin/sh\nledger check --staged\n"
	tests := []struct {
		name      string
		hooksPath string            // "" for unset
		hooks     map[string]string // executable hooks, by their paths from the root
		wantOff   bool
	}{
		{name: "unset, as in a fresh clone", wantOff: true},
		{name: "set elsewhere", hooksPath: ".husky\n", wantOff: true},
		{name: "set to .githooks", hooksPath: ".githooks\n"},
		{name: "set elsewhere, its hooks calling ledger check", hooksPath: ".husky\n", hooks: map[string]string{".husky/pre-commit": calls, ".husky/pre-push": calls}},
		{name: "unset, git's own hooks calling ledger check", hooks: map[string]string{".git/hooks/pre-commit": calls, ".git/hooks/pre-push": calls}},
		{name: "unset, git's own pre-push not calling it", hooks: map[string]string{".git/hooks/pre-commit": calls, ".git/hooks/pre-push": "#!/bin/sh\n"}, wantOff: true},
	}
	const off = "git hooks: off, so nothing checks the record before a commit or a push; ledger init turns them on, or says what to do\n"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			if tt.hooksPath == "" {
				l.git.Exit(hooksPath, 1)
			} else {
				l.git.Stdout(hooksPath, tt.hooksPath).Stdout(hooksDir, filepath.Join(l.root, strings.TrimSpace(tt.hooksPath))+"\n")
			}
			for name, script := range tt.hooks {
				write(t, filepath.Join(l.root, name), script)
				if err := os.Chmod(filepath.Join(l.root, name), 0o755); err != nil {
					t.Fatal(err)
				}
			}

			_, stdout, _ := l.run(t.Context(), "", "agent")

			if got := strings.Contains(stdout, off); got != tt.wantOff {
				t.Errorf("ledger agent with core.hooksPath %q says the hooks are off: %v, want %v\n%s", tt.hooksPath, got, tt.wantOff, stdout)
			}
		})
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

	want := "ledger: this project isn't set up for Ledger: there's no .ledger.toml at " + l.root + "\nfix: ledger init\n"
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

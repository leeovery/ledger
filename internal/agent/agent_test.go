package agent_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/record"
)

func TestPracticeNamesTheOwnerGiven(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if strings.Contains(got, "Lee") || !strings.Contains(got, "Sam is the owner") {
		t.Errorf("Practice(Sam) names Lee, or not Sam the owner:\n%s", got)
	}
}

func TestPracticeTakesTheRecordsWordsFromItsTables(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if left := regexp.MustCompile(`\{[a-z]+\}`).FindAllString(got, -1); len(left) > 0 {
		t.Errorf("Practice() leaves the placeholders %q", left)
	}
	var want []string
	for _, k := range record.DefaultKinds().All() {
		want = append(want, string(k.Prefix)+" "+k.Name+"s")
	}
	for _, r := range record.Reasons() {
		want = append(want, string(r))
	}
	for _, k := range record.Knowns() {
		want = append(want, string(k))
	}
	for _, st := range record.Statuses() {
		want = append(want, string(st))
	}
	want = append(want, `" `+record.ClaudesCall+`" right after its id`)
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("Practice() never says %q", w)
		}
	}
}

func TestPracticeNamesSourcesAndEvidence(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{`draws on by naming it in "sources"`, `"evidence" names files, each a path from .ledger/`} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestBriefListsEachSessionFileToRead(t *testing.T) {
	got := agent.Brief(agent.Close{Owner: "Sam", Files: []string{".ledger/sessions/2026-12-01.md", ".ledger/sessions/2026-12-02.md"}})

	want := "Each session file, whole:\n- .ledger/sessions/2026-12-01.md\n- .ledger/sessions/2026-12-02.md\n"
	if !strings.Contains(got, want) || strings.Contains(got, "{") {
		t.Errorf("Brief(two files) =\n%s\nwant it to hold %q, and no placeholder", got, want)
	}
}

func TestBriefWithNoSessionFileSaysThereIsNothingToRead(t *testing.T) {
	tests := []struct {
		name string
		c    agent.Close
		want string
	}{
		{"every file", agent.Close{}, "no session files: there is nothing to read\n"},
		{"since a day", agent.Close{Since: "2026-12-12"}, "no session files dated 2026-12-12 or later: there is nothing to read\n"},
		{"of an area", agent.Close{Area: "keys"}, "no session files where an entry of the area keys was said, or that one cites: there is nothing to read\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := agent.Brief(tt.c); got != tt.want {
				t.Errorf("Brief(%+v) = %q, want %q", tt.c, got, tt.want)
			}
		})
	}
}

func TestSetupGivesNineStepsInOrderThenWhatCanGoWrong(t *testing.T) {
	steps, cases, found := strings.Cut(agent.Setup, "## What can go wrong\n")
	if !found {
		t.Fatalf("Setup never says what can go wrong:\n%s", agent.Setup)
	}

	numbered := regexp.MustCompile(`(?m)^(\d+)\. `).FindAllStringSubmatch(steps, -1)
	var got []string
	for _, m := range numbered {
		got = append(got, m[1])
	}
	if want := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("Setup numbers its steps %q, want %q", got, want)
	}
	if n := strings.Count(cases, "\n- "); n != 13 {
		t.Errorf("Setup gives %d cases of what can go wrong, want 13", n)
	}
}

func TestSetupNamesLedgersInstallAndSendsClaudeToTheCommandsItNeeds(t *testing.T) {
	for _, want := range []string{
		"`brew install leeovery/tools/ledger`",
		"`ledger init --owner NAME`",
		"`ledger check`",
		"`ledger agent`",
		"`git init`",
		"`brew upgrade leeovery/tools/ledger`",
		"`git status`",
		"`brew uninstall ledger`",
		"`go install github.com/leeovery/ledger/cmd/ledger@latest`",
	} {
		t.Run(want, func(t *testing.T) {
			if !strings.Contains(agent.Setup, want) {
				t.Errorf("Setup never says %q", want)
			}
		})
	}
}

func TestSetupSendsClaudeOnToLedgerAgentLast(t *testing.T) {
	steps, _, _ := strings.Cut(agent.Setup, "## What can go wrong\n")
	lines := strings.Split(strings.TrimSpace(steps), "\n")
	last := lines[len(lines)-1]

	if !strings.HasPrefix(last, "9. Run `ledger agent` and follow it") {
		t.Errorf("Setup's last step = %q, want it to send Claude to ledger agent", last)
	}
}

func TestSetupSaysWhichStepsApplyAndHowToCheckHooksOfTheProjectsOwn(t *testing.T) {
	for _, want := range []string{
		"only steps 4, 5, 6, 8 and 9 apply, step 8 is a line, and everything happens here, a linked worktree included",
		"Where it isn't set up and this is a linked worktree, steps 4 to 7 happen in the main checkout",
		"A bare repository has no main checkout: there, steps 4 to 7 happen in the linked worktree on the default branch",
		"Where the repository isn't set up and the checkout init runs in isn't on the default branch, or git names no default branch, as above says, ask the owner first",
		"Check instead that each of the project's hooks runs its line first, that a failure of the line stops the hook, and that each hook file is executable",
		"and any of the project's own hook files you changed",
		"Where init advised protecting the default branch against force pushes on the remote, pass that on",
		"Where git gives no owner, ask for their name",
		"but run `ledger setup` again where it says to run `ledger init`",
		"bring this branch up to date with the branch setup names, or, on the default branch, merge that branch once it's ready",
	} {
		t.Run(want, func(t *testing.T) {
			if !strings.Contains(agent.Setup, want) {
				t.Errorf("Setup never says %q", want)
			}
		})
	}
}

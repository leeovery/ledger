package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/guidance"
)

// readGuidance is the line that tells a conversation behind the guidance to
// read it, pinned here whole.
const readGuidance = "This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` and read all it prints, " +
	"then again any of its topics you had read. It replaces what you read before. A subagent leaves this to the conversation that sent it.\n"

// inConversation is a ledger holding D1, run in a Claude Code conversation
// yet to read the guidance.
func inConversation(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	l.add(dec())
	l.conversation = guidance.Conversation{
		ID: "0b7e1c52-6f0d-4c1e-9a53-2f7d8e4b6a10", Folder: filepath.Join(t.TempDir(), "conversations"), Now: time.Now,
	}
	return l
}

func (l *ledger) marker() string { return filepath.Join(l.conversation.Folder, l.conversation.ID) }

// readsGuidance runs ledger agent, failing the test where it fails or says
// anything on stderr.
func (l *ledger) readsGuidance() {
	l.t.Helper()
	if code, _, stderr := l.run(l.t.Context(), "", "agent"); code != 0 || stderr != "" {
		l.t.Fatalf("ledger agent = %d, stderr %q; want 0 and nothing", code, stderr)
	}
}

func TestACommandTellsAConversationToReadTheGuidanceUntilItHas(t *testing.T) {
	l := inConversation(t)
	show := func(when, want string) {
		t.Helper()
		code, stdout, stderr := l.run(t.Context(), "", "show", "D1")
		if code != 0 || !strings.HasPrefix(stdout, "D1 decision, ") || strings.Contains(stdout, readGuidance) || stderr != want {
			t.Errorf("ledger show D1 %s = %d, stdout %q, stderr %q; want 0, D1 alone and %q", when, code, stdout, stderr, want)
		}
	}

	show("with no marker", readGuidance)
	l.readsGuidance()
	show("once the guidance is read", "")
	write(t, l.marker(), "another guidance")
	show("with a marker of another guidance", readGuidance)
	l.readsGuidance()
	show("once it is read again", "")
}

func TestAFailureIsShownThenTheGuidanceLineItsExitCodeUnchanged(t *testing.T) {
	tests := []struct {
		name string
		args []string
		log  string
	}{
		{name: "an error", args: []string{"show", "D9"}},
		{name: "problems a check found", args: []string{"check"}, log: "{not json\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := inConversation(t)
			if tt.log != "" {
				write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), tt.log)
			}
			outside := *l
			outside.conversation = guidance.Conversation{}
			wantCode, wantStdout, failure := outside.run(t.Context(), "", tt.args...)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if wantCode != 1 || code != wantCode || stdout != wantStdout || stderr != failure+readGuidance {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 1, as outside a conversation %d, %q, and %q then the line",
					tt.args, code, stdout, stderr, wantCode, wantStdout, failure)
			}
		})
	}
}

func TestTheGuidanceLineIsNeverSaid(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"by agent", []string{"agent"}},
		{"by an agent topic", []string{"agent", "entries"}},
		{"by agent close", []string{"agent", "close"}},
		{"by setup", []string{"setup"}},
		{"by init", []string{"init"}},
		{"by migrate", []string{"migrate"}},
		{"by the session-start hook", []string{"hook", "session-start"}},
		{"by the guard", []string{"hook", "guard"}},
		{"by git's filter", []string{"filter"}},
		{"with --json", []string{"show", "--json", "D1"}},
		{"with --json, on a failure", []string{"show", "--json", "D9"}},
		{"by --help", []string{"show", "--help"}},
		{"by the help command", []string{"help", "show"}},
		{"by a command that only holds others", []string{"hook"}},
		{"by --version", []string{"--version"}},
		{"on a line that doesn't parse", []string{"show"}},
		{"on a usage error found after it parsed", []string{"check", "--staged", "--commit", "HEAD"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := inConversation(t)

			_, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if strings.Contains(stdout+stderr, "This conversation hasn't read") {
				t.Errorf("ledger %q: stdout %q, stderr %q; want nothing of the guidance line", tt.args, stdout, stderr)
			}
		})
	}
}

func TestOnlyThePracticePrintedMarksTheGuidanceRead(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		args     []string
	}{
		{"not by a topic", "", []string{"agent", "entries"}},
		{"not by agent close", "", []string{"agent", "close"}},
		{"not by the session-start hook, which prints only its opening", "", []string{"hook", "session-start"}},
		{"not by agent where the settings can't be read, so no practice prints", "not toml", []string{"agent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := inConversation(t)
			if tt.settings != "" {
				write(t, filepath.Join(l.root, ".ledger.toml"), tt.settings)
			}

			l.run(t.Context(), "", tt.args...)

			if _, err := os.Stat(l.marker()); !os.IsNotExist(err) {
				t.Errorf("ledger %q left a marker: Stat error = %v, want none there", tt.args, err)
			}
		})
	}
}

func TestAMarkerThatCannotBeKeptTroublesNoCommand(t *testing.T) {
	l := inConversation(t)
	write(t, l.conversation.Folder, "a file where the folder would be")

	l.readsGuidance()
	code, _, stderr := l.run(t.Context(), "", "show", "D1")

	if code != 0 || stderr != "" {
		t.Errorf("ledger show D1 = %d, stderr %q; want 0 and nothing", code, stderr)
	}
}

// A topic the guidance leaves out could change without a conversation being
// told, so each that ledger agent prints is held to be in it.
func TestTheGuidanceHoldsAllLedgerAgentTeaches(t *testing.T) {
	all := agent.Guidance()
	l := newLedger(t)
	l.git.Stdout(personRead, "global\tp8nbdy\n") // no one the record knows
	_, printed, _ := l.run(t.Context(), "", "agent")
	_, practice, found := strings.Cut(printed, "\n# How to keep the record\n")
	if !found || !strings.Contains(all, practice) {
		t.Error("Guidance() lacks the practice ledger agent prints")
	}
	if !strings.Contains(all, agent.Opening("")) {
		t.Error("Guidance() lacks the opening the session-start hook prints")
	}
	_, help, _ := l.run(t.Context(), "", "agent", "--help")
	_, listed, _ := strings.Cut(help, "Available Commands:\n")
	listed, _, _ = strings.Cut(listed, "\n\n")
	topics := 0
	for line := range strings.Lines(listed) {
		topic := strings.Fields(line)[0]
		if topic == "close" {
			continue // a brief for a fresh agent, read at each closing read
		}
		topics++
		if code, stdout, stderr := l.run(t.Context(), "", "agent", topic); code != 0 || !strings.Contains(all, stdout) {
			t.Errorf("Guidance() lacks what ledger agent %s prints, which = %d, stderr %q", topic, code, stderr)
		}
	}
	if topics < 6 {
		t.Errorf("ledger agent --help listed %d topics, want the 6 or more there are:\n%s", topics, help)
	}
}

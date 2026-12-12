package cli_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHookSessionStartPrintsWhatAgentPrints(t *testing.T) {
	l := newLedger(t)
	history(l)
	_, agent, _ := l.run(t.Context(), "", "agent")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stdout != agent || stderr != "" {
		t.Errorf("ledger hook session-start = %d, stderr %q, stdout as agent's %v; want 0 and agent's text", code, stderr, stdout == agent)
	}
}

func TestHookSessionStartOnARecordThatWontReadSaysSoThenGivesThePractice(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), "{not json\n")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger hook session-start on a broken record = %d, stderr %q; want 0", code, stderr)
	}
	checkGolden(t, "session-start-broken", stdout)
}

func TestAgentOnARecordThatWontReadPrintsWhatTheHookPrints(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), "{not json\n")
	_, hook, _ := l.run(t.Context(), "", "hook", "session-start")

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stdout != hook || stderr != "" {
		t.Errorf("ledger agent on a broken record = %d, stderr %q, stdout as the hook's %v; want 0 and the hook's text\n%s", code, stderr, stdout == hook, stdout)
	}
}

func TestABrokenRecordMidRebasePointsToBranches(t *testing.T) {
	const rebasing = "a rebase is under way: mend the log as Branches, in the practice below, says, then go on with the rebase\n"
	tests := []struct {
		name string
		log  string
		want bool
	}{
		{"a log in conflict", "<<<<<<< HEAD\n", true},
		{"a log that loads", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), tt.log)
			write(t, filepath.Join(l.root, ".git", "rebase-merge", "head-name"), "refs/heads/feature\n")

			code, stdout, _ := l.run(t.Context(), "", "agent")

			if got := strings.Contains(stdout, rebasing); code != 0 || got != tt.want {
				t.Errorf("ledger agent mid-rebase on %s = %d, says the rebase is under way: %v; want 0 and %v\n%s", tt.name, code, got, tt.want, stdout)
			}
		})
	}
}

func TestHookSessionStartOnSettingsThatWontReadSaysSo(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\n")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	want := "# Where the record stands\n" +
		"Ledger can't read the record, so mend it before anything else; ledger check names each problem:\n" +
		".ledger.toml: owner is missing: whose agreement Claude's calls wait on\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger hook session-start on settings without an owner = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestHookSessionStartOutsideAProjectPrintsNothing(t *testing.T) {
	l := newLedger(t)
	l.root = t.TempDir()

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger hook session-start outside a project = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

func TestHookGuard(t *testing.T) {
	tests := []struct {
		name       string
		stdin      string
		wantCode   int
		wantStderr string
	}{
		{
			name:       "refuses a write to the log, saying to use ledger add",
			stdin:      `{"cwd":"ROOT","tool_name":"Write","tool_input":{"file_path":".ledger/record.jsonl","content":""}}`,
			wantCode:   2,
			wantStderr: "ledger: the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit .ledger/record.jsonl\n",
		},
		{
			name:     "lets any other file through, silently",
			stdin:    `{"cwd":"/work/shop","tool_name":"Edit","tool_input":{"file_path":".ledger/product.md"}}`,
			wantCode: 0,
		},
		{
			name:     "lets a tool through on input it can't read",
			stdin:    `not json`,
			wantCode: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.git.Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", l.root+"\n"+filepath.Join(l.root, ".git")+"\n").
				Stdout("rev-parse --git-path rebase-merge --git-path rebase-apply", ".git/rebase-merge\n.git/rebase-apply\n").
				Exit("rev-parse --verify --quiet --end-of-options MERGE_HEAD^{commit}", 1).
				Exit("rev-parse --verify --quiet --end-of-options CHERRY_PICK_HEAD^{commit}", 1).
				Exit("rev-parse --verify --quiet --end-of-options REVERT_HEAD^{commit}", 1)

			code, stdout, stderr := l.run(t.Context(), strings.ReplaceAll(tt.stdin, "ROOT", l.root), "hook", "guard")

			if code != tt.wantCode || stdout != "" || stderr != tt.wantStderr {
				t.Errorf("ledger hook guard <<< %s = %d, stdout %q, stderr %q; want %d and %q", tt.stdin, code, stdout, stderr, tt.wantCode, tt.wantStderr)
			}
		})
	}
}

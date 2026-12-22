//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const readGuidance = "This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` "

func TestGitsHooksTellAConversationToReadTheGuidanceUntilItHas(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.commit("Set up")
	f.git("checkout", "-q", "-b", "side")
	f.git("commit", "-q", "--allow-empty", "-m", "On side")
	f.git("checkout", "-q", "main")
	f.setenv("CLAUDE_CODE_SESSION_ID", "has-read")
	f.mustLedger("agent")
	tests := []struct {
		hook string
		args []string
	}{
		{"pre-commit", []string{"commit", "-q", "--allow-empty", "-m", "Talk"}},
		{"pre-merge-commit", []string{"merge", "-q", "--no-ff", "-m", "Merge", "side"}},
		{"pre-push", []string{"push", "-q", "origin", "main"}},
	}
	for _, tt := range tests {
		t.Run(tt.hook, func(t *testing.T) {
			before := f.commitID("main")
			for _, c := range []struct {
				conversation string
				want         int
			}{{"has-read", 0}, {"before-" + tt.hook, 1}, {"before-" + tt.hook, 0}} {
				// Each act starts where the first did, so each runs the hook.
				f.setenv("CLAUDE_CODE_SESSION_ID", "")
				f.git("reset", "-q", "--hard", before)
				f.git("push", "-q", "--no-verify", "--force", "origin", before+":refs/heads/main")
				if tt.hook == "pre-push" {
					f.git("commit", "-q", "--allow-empty", "-m", "To push")
				}
				f.setenv("CLAUDE_CODE_SESSION_ID", c.conversation)

				out, err := f.gitMay(tt.args...)

				if err != nil || strings.Count(out, readGuidance) != c.want {
					t.Errorf("git %q in conversation %s = %v, output %q; want it to pass, saying the line %d times", tt.args, c.conversation, err, out, c.want)
				}
			}
		})
	}
}

func TestACommitOnABranchFromBeforeLedgerSaysNothingOfTheGuidance(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.commit("Set up")
	f.git("checkout", "-q", "--orphan", "old")
	f.git("rm", "-r", "-q", "--force", ".")
	f.setenv("CLAUDE_CODE_SESSION_ID", "old-branch")

	out, err := f.gitMay("commit", "-q", "--allow-empty", "-m", "Code")

	if err != nil || out != "" {
		t.Errorf("git commit on a branch from before Ledger = %v, output %q; want it to pass, saying nothing", err, out)
	}
}

// deafened is cmd with its stderr a pipe no one reads any more, as after
// 2>&1 | head -1.
func deafened(t *testing.T, cmd *exec.Cmd) *exec.Cmd {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	cmd.Stderr = w
	return cmd
}

func TestTheGuidanceLineToAClosedPipeLeavesTheExitCodeAlone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		log  string
		want int
	}{
		{"a check that passes", "", 0},
		{"a check that fails, its problems on stdout", "{not json\n", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFlow(t)
			write(t, filepath.Join(f.root, logFile), tt.log)
			f.setenv("CLAUDE_CODE_SESSION_ID", "deaf")
			cmd := deafened(t, f.command(f.root, f.ledgerAt, "check"))

			err := cmd.Run()

			if got := cmd.ProcessState.ExitCode(); got != tt.want {
				t.Errorf("ledger check, stderr a closed pipe = %d (%v), want %d", got, err, tt.want)
			}
			f.saidTheLine("deaf")
		})
	}
}

func TestACommitWhoseStderrIsAClosedPipeStillLands(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.commit("Set up")
	before := f.commitID("HEAD")
	f.setenv("CLAUDE_CODE_SESSION_ID", "deaf")

	err := deafened(t, f.command(f.root, "git", "commit", "-q", "--allow-empty", "-m", "Talk")).Run()

	if err != nil || f.commitID("HEAD") == before {
		t.Errorf("git commit, stderr a closed pipe = %v, HEAD still %s: %v; want it to land", err, before, f.commitID("HEAD") == before)
	}
	f.saidTheLine("deaf")
}

// saidTheLine fails the test where the conversation was never told to read
// the guidance, as where its stderr couldn't show it.
func (f *flow) saidTheLine(conversation string) {
	f.t.Helper()
	told := conversation + ".told.*"
	for _, cache := range []string{f.getenv("XDG_CACHE_HOME"), filepath.Join(f.getenv("HOME"), "Library", "Caches")} {
		if files, err := filepath.Glob(filepath.Join(cache, "ledger", "conversations", told)); err == nil && len(files) == 1 {
			return
		}
	}
	f.t.Errorf("no file %s in the cache folder, want one: the line was never written", told)
}

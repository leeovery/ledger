//go:build integration

package main

import (
	"strings"
	"testing"
)

const readGuidance = "This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` "

func TestGitsHooksTellAConversationToReadTheGuidanceUntilItHas(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.commit("Set up")
	f.setenv("CLAUDE_CODE_SESSION_ID", "0b7e1c52-6f0d-4c1e-9a53-2f7d8e4b6a10")
	// says runs git where the hook runs, and wants the line said so many times.
	says := func(times int, hook string, args ...string) {
		t.Helper()
		out, err := f.gitMay(args...)
		if err != nil || strings.Count(out, readGuidance) != times {
			t.Errorf("git %q, which runs %s = %v, output %q; want it to pass, saying the line %d times", args, hook, err, out, times)
		}
	}
	// eachHook commits, merges a branch and pushes, each running its hook.
	eachHook := func(times int, branch string) {
		t.Helper()
		f.git("checkout", "-q", "-b", branch)
		f.git("commit", "-q", "--no-verify", "--allow-empty", "-m", "On "+branch)
		f.git("checkout", "-q", "main")
		says(times, "pre-commit", "commit", "-q", "--allow-empty", "-m", "Talk")
		says(times, "pre-merge-commit", "merge", "-q", "--no-ff", "-m", "Merge", branch)
		says(times, "pre-push", "push", "-q", "origin", "main")
	}

	eachHook(1, "before")
	if code, _, stderr := f.ledger("", "agent"); code != 0 || stderr != "" {
		t.Fatalf("ledger agent = %d, stderr %q; want 0 and nothing", code, stderr)
	}
	eachHook(0, "after")
}

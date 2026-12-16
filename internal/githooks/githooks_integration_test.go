//go:build integration

package githooks_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

// These run the real git, in folders of their own with no config but their
// own: go test -tags integration ./internal/githooks/

func TestReadOfEntriesWrittenWithARealGitIsOn(t *testing.T) {
	repo, ledger := entriesRepo(t)

	got, err := githooks.Read(t.Context(), git.Repo{Runner: git.Exec{}, Dir: repo})

	if err != nil || !got.On() {
		t.Errorf("Read() of Ledger's entries, calling %s = on %v, %q, %v; want on", ledger, got.On(), got.Reports(), err)
	}
}

func TestARealCommitRunsLedgersEntry(t *testing.T) {
	repo, _ := entriesRepo(t)

	out, err := realCommit(t, repo)

	if err != nil || !strings.Contains(out, "ran: hook pre-commit\n") {
		t.Errorf("a commit with Ledger's entries = %v, output %q; want it to run ledger hook pre-commit", err, out)
	}
}

func TestARealCommitPassesWithAWarningWhereTheLedgerIsGone(t *testing.T) {
	repo, ledger := entriesRepo(t)
	if err := os.Remove(ledger); err != nil {
		t.Fatal(err)
	}

	out, err := realCommit(t, repo)

	want := "ledger: not installed at " + ledger + ", so the record isn't checked\n"
	if err != nil || !strings.Contains(out, want) {
		t.Errorf("a commit with the ledger gone = %v, output %q; want it to pass, saying %q", err, out, want)
	}
}

// entriesRepo is a repository holding Ledger's three entries in its own
// config, written with git config, each calling a fake ledger at a path
// that needs quoting, which says how it was run.
func entriesRepo(t *testing.T) (repo, ledger string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo = t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main")
	ledger = filepath.Join(t.TempDir(), "it's here", "ledger")
	writeScript(t, ledger, "#!/bin/sh\necho \"ran: $*\" >&2\n")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	for _, hook := range githooks.Names() {
		for key, value := range map[string]string{".event": hook, ".command": githooks.Command(ledger, hook)} {
			if err := r.SetLocal(t.Context(), githooks.Entry(hook)+key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	return repo, ledger
}

// realCommit makes an empty commit in repo with the real git, giving what
// it printed.
func realCommit(t *testing.T, repo string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if res, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: dir, Args: args}); err != nil {
		t.Fatalf("git %q in %s: %v: %s", args, dir, err, res.Stderr)
	}
}

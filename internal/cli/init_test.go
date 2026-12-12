package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git/gittest"
)

// newRepo is a repository's main checkout that isn't set up for Ledger, in
// a folder of its own. Its git is faked: user.name Lee Overy, core.hooksPath
// unset.
func newRepo(t *testing.T) *ledger {
	t.Helper()
	root := t.TempDir()
	gitDir := filepath.Join(root, ".git")
	if err := os.Mkdir(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+gitDir+"\n").
		Stdout("rev-parse --path-format=absolute --git-dir --git-common-dir", gitDir+"\n"+gitDir+"\n").
		Stdout("config --get user.name", "Lee Overy\n").
		Exit(hooksPath, 1).
		Stdout("config --local core.hooksPath .githooks", "")
	return &ledger{t: t, root: root, git: fake}
}

func TestInitReportsWhatItWrote(t *testing.T) {
	l := newRepo(t)

	code, stdout, stderr := l.run(t.Context(), "", "init")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "init", stdout)
}

func TestInitReportsWhatItLeft(t *testing.T) {
	l := newRepo(t)
	write(t, filepath.Join(l.root, ".githooks", "pre-commit"), "#!/bin/sh\nmake lint\n")
	write(t, filepath.Join(l.root, ".claude", "settings.json"), `{"hooks": {}}`)
	write(t, filepath.Join(l.root, "CLAUDE.md"), "# Shop\n")
	l.git.Stdout(hooksPath, ".husky\n")

	code, stdout, stderr := l.run(t.Context(), "", "init", "--owner", "Dalia")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger init --owner Dalia = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "init-beside", stdout)
}

func TestInitSaysWhyItLeftGitsOwnHooksRunning(t *testing.T) {
	l := newRepo(t)
	for _, hook := range []string{"pre-commit", "pre-push"} {
		write(t, filepath.Join(l.root, ".git", "hooks", hook), "#!/bin/sh\n")
		if err := os.Chmod(filepath.Join(l.root, ".git", "hooks", hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "report: core.hooksPath is unset, and .git/hooks/ holds pre-commit, pre-push, which setting it would stop, so init left it: " +
		"call ledger check from the hooks in .git/hooks/ as Ledger's own in .githooks/ do: ledger check --staged from pre-commit and pre-merge-commit, " +
		"and ledger check --commit on each pushed tip from pre-push\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
		t.Errorf("ledger init beside git's own hooks = %d, stderr %q:\n%s\nwant it to hold %q", code, stderr, stdout, want)
	}
}

func TestInitInARepositoryAlreadySetUp(t *testing.T) {
	l := newRepo(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init wrote no file\nset core.hooksPath to .githooks\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger init, set up already = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestInitRefusalSaysWhatToDo(t *testing.T) {
	l := newRepo(t)
	write(t, filepath.Join(l.root, ".ledger", "notes.md"), "mine\n")

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "ledger: .ledger/ is already at " + l.root + ", with no .ledger.toml beside it, so it isn't Ledger's, and init writes nothing over it\n" +
		"fix: move .ledger/ aside, then ledger init\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init beside another .ledger/ = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}

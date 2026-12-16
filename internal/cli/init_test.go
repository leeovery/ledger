package cli_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/record"
)

// newRepo is a repository's main checkout that isn't set up for Ledger, in
// a folder of its own, with a ledger on the PATH. Its git is faked:
// user.name Lee Overy, core.hooksPath unset, so git runs hooks from
// .git/hooks, and no default branch.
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
		Stdout(hooksDir, filepath.Join(gitDir, "hooks")+"\n").
		Exit(folderIgnored, 1).Exit(filesIgnored, 1).Stdout(ignoredUnder, "")
	fake.Exit("rev-parse --verify --quiet --end-of-options HEAD:.ledger.toml", 1).Stdout(branchTips, "")
	return &ledger{t: t, root: root, git: noDefaultBranch(fake), binary: fakeLedger(t), writes: record.Format}
}

// hooksOn is what init says where git's hooks are Ledger's, on.
const hooksOn = "git hooks: on, so ledger hook checks the record before each commit, merge and push\n"

// branchTips is how git is asked for each branch's tip, to find one
// holding settings.
const branchTips = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"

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
	write(t, filepath.Join(l.root, ".git", "hooks", "pre-push"), "#!/bin/sh\ngit lfs pre-push \"$@\"\n")
	if err := os.Chmod(filepath.Join(l.root, ".git", "hooks", "pre-push"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".claude", "settings.json"), `{"hooks": {}}`)
	write(t, filepath.Join(l.root, "CLAUDE.md"), "# Shop\n")

	code, stdout, stderr := l.run(t.Context(), "", "init", "--owner", "Dalia")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger init --owner Dalia = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "init-beside", strings.ReplaceAll(stdout, l.binary, "/opt/homebrew/bin/ledger")) // the ledger on the PATH, wherever the test put it
}

func TestInitWritesNoGitHooksWhereCoreHooksPathIsSet(t *testing.T) {
	l := newRepo(t)
	l.git.Stdout(hooksPath, ".husky/_\n").Stdout(hooksDir, filepath.Join(l.root, ".husky", "_")+"\n")
	for _, name := range []string{"pre-commit", "pre-merge-commit", "pre-push"} {
		write(t, filepath.Join(l.root, ".husky", "_", name), "#!/usr/bin/env sh\n. \"$(dirname \"$0\")/h\"")
	}

	code, stdout, stderr := l.run(t.Context(), "", "init")

	ledger := "`'" + l.binary + "' hook "
	want := "wrote no git hooks: core.hooksPath is .husky/_, where git runs the project's own\n" +
		"report: Ledger can't confirm git's hooks check the record: .husky/_/pre-commit isn't Ledger's, .husky/_/pre-merge-commit isn't Ledger's " +
		"and .husky/_/pre-push isn't Ledger's; make .husky/pre-commit run " + ledger + "pre-commit`, .husky/pre-merge-commit run " + ledger + "pre-merge-commit` " +
		"and .husky/pre-push run " + ledger + "pre-push \"$@\"`, each before anything else, pre-push given git's stdin, saved first where another command " +
		"reads it too, such as Git LFS; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against " +
		"force pushes on the remote\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, want) {
		t.Errorf("ledger init with core.hooksPath set = %d, stderr %q:\n%s\nwant it to hold %q", code, stderr, stdout, want)
	}
}

func TestInitWritesItsHooksWhereCoreHooksPathNamesGitsOwnFolder(t *testing.T) {
	l := newRepo(t)
	l.git.Stdout(hooksPath, filepath.Join(l.root, ".git", "hooks")+"\n")

	code, stdout, stderr := l.run(t.Context(), "", "init")

	written := "created .git/hooks/pre-commit\ncreated .git/hooks/pre-merge-commit\ncreated .git/hooks/pre-push\n"
	if code != 0 || stderr != "" || !strings.Contains(stdout, written) || !strings.Contains(stdout, hooksOn) {
		t.Errorf("ledger init with core.hooksPath naming .git/hooks = %d, stderr %q:\n%s\nwant it to hold %q and %q", code, stderr, stdout, written, hooksOn)
	}
}

func TestInitStopsWhereGitIgnoresTheRecord(t *testing.T) {
	l := newRepo(t)
	ignoresTheFolder(l)

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "ledger: git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:3, so no commit holds a file added there\n" +
		"fix: remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml, then ledger init\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init where git ignores .ledger/ = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(l.root, ".ledger.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ledger init where git ignores .ledger/ wrote .ledger.toml: %v", err)
	}
}

func TestInitInARepositoryAlreadySetUp(t *testing.T) {
	l := newRepo(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: its git hooks where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty\n" +
		"created .ledger/sessions/\ncreated .ledger/research/\n" +
		"created .git/hooks/pre-commit\ncreated .git/hooks/pre-merge-commit\ncreated .git/hooks/pre-push\n" +
		"created .claude/settings.json\ncreated CLAUDE.md\n" + hooksOn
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

func TestInitSaysWhatItDidWithGitLFSsPrePushAndAHookCallingAnotherLedger(t *testing.T) {
	l := newRepo(t)
	l.git.Stdout("lfs version", "git-lfs/3.8.1\n")
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	for _, dir := range []string{"sessions", "research"} {
		if err := os.MkdirAll(filepath.Join(l.root, ".ledger", dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeClaudeSetup(t, l.root)
	hooks := map[string]string{
		"pre-commit":       githooks.Call{Binary: "/usr/local/Cellar/ledger/0.1.0/bin/ledger"}.Script(githooks.PreCommit),
		"pre-merge-commit": githooks.Call{Binary: l.binary}.Script(githooks.PreMergeCommit),
		"pre-push": "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { printf >&2 \"\\n%s\\n\\n\" \"This repository is configured for Git LFS but 'git-lfs' was not found on your path.\"; exit 2; }\n" +
			"git lfs pre-push \"$@\"\n",
	}
	for name, script := range hooks {
		at := filepath.Join(l.root, ".git", "hooks", name)
		write(t, at, script)
		if err := os.Chmod(at, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: its git hooks where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty\n" +
		"rewrote .git/hooks/pre-commit: Ledger's, to call " + l.binary + "\n" +
		"skipped .git/hooks/pre-merge-commit: Ledger's hook is already there\n" +
		"replaced .git/hooks/pre-push: Git LFS's, with Ledger's, which runs Git LFS's once its check passes; " +
		"git lfs install will now say the pre-push hook already exists, which is expected\n" +
		"skipped .claude/settings.json: Ledger's hooks are already there\n" +
		"skipped CLAUDE.md: its section on the design record is already there\n" + hooksOn
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger init = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestInitRefusesOnABranchFromBeforeLedger(t *testing.T) {
	l := newRepo(t)
	const main = "1111111111111111111111111111111111111111"
	l.git.Stdout(branchTips, main+" refs/heads/main \n").Stdout("cat-file --batch-check", "2222222222222222222222222222222222222222 blob 20\n").
		Stdout(verify("refs/heads/main"), main+"\n").Stdout("symbolic-ref --quiet HEAD", "refs/heads/old\n")

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "ledger: this branch is from before Ledger was set up: main holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto main, or merge it, rather than start a second record\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}

func TestEveryCommandButInitOnABranchFromBeforeLedgerSaysSo(t *testing.T) {
	const want = "ledger: this branch is from before Ledger was set up: origin/main holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto origin/main, or merge it, rather than start a second record\n"
	for _, args := range [][]string{{"overview"}, {"list"}, {"check"}, {"add"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := newLedger(t)
			if err := os.Remove(filepath.Join(l.root, ".ledger.toml")); err != nil {
				t.Fatal(err)
			}
			l.held = "origin/main"

			code, stdout, stderr := l.run(t.Context(), dec(), args...)

			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger %s on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", args, code, stdout, stderr, want)
			}
		})
	}
}

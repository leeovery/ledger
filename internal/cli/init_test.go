package cli_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
	"github.com/leeovery/ledger/internal/record"
)

// newRepo is a repository's main checkout that isn't set up for Ledger, in
// a folder of its own, with a ledger on the PATH. Its git is faked:
// user.name Lee Overy, a git that runs config hooks, nothing in the
// repository's own config, no machine's person, which init seats as the
// first person drawn, and no default branch.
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
		Stdout(githookstest.Probe, "ledger-probe\n").
		Local(nil).
		Exit(personRead, 1).Exit(globalPersonRead, 1).Stdout(seat, "").
		Exit(folderIgnored, 1).Exit(filesIgnored, 1).Stdout(ignoredUnder, "")
	fake.Exit("rev-parse --verify --quiet --end-of-options HEAD:.ledger.toml", 1).Stdout(branchTips, "")
	return &ledger{
		t: t, root: root, git: noDefaultBranch(fake), binary: fakeLedger(t), writes: record.Format,
		newPerson: drawn[record.Person]("p"), newContact: drawn[record.Contact]("c"),
	}
}

// globalPersonRead is how git is asked for the machine's person in the
// global git config alone, and seat is how init sets it there.
const (
	globalPersonRead = "config --global --get ledger.person"
	seat             = "config --global --replace-all ledger.person " + firstPerson
)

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
	l.git.Local(map[string]string{
		githooks.Entry(githooks.PreCommit) + ".event":   githooks.PreCommit,
		githooks.Entry(githooks.PreCommit) + ".command": githooks.Command(l.binary, githooks.PreCommit),
	})
	write(t, filepath.Join(l.root, ".claude", "settings.json"), `{"hooks": {}}`)
	write(t, filepath.Join(l.root, "CLAUDE.md"), "# Shop\n")

	code, stdout, stderr := l.run(t.Context(), "", "init", "--name", "Dalia")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger init --name Dalia = %d, stderr %q", code, stderr)
	}
	checkGolden(t, "init-beside", stdout)
}

func TestInitRefusesOnAGitThatRunsNoConfigHooks(t *testing.T) {
	l := newRepo(t)
	l.git.Exit(githookstest.Probe, 1)

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := "ledger: the git on the PATH runs no config hooks, so it wouldn't run Ledger's git hooks, and init wrote nothing\n" +
		"fix: upgrade git, then run ledger init\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init on a git without config hooks = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(l.root, ".ledger.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ledger init on a git without config hooks wrote .ledger.toml: %v", err)
	}
}

func TestInitThatFailsToWriteGitsConfigSaysTheRecordIsSetUpAndToRunItAgain(t *testing.T) {
	l := newRepo(t)
	l.git.Seed("config --local --replace-all hook.ledger-pre-commit.event pre-commit",
		git.Result{Stderr: []byte("error: could not lock config file .git/config: File exists\n")}, &gittest.ExitError{Code: 255})

	code, stdout, stderr := l.run(t.Context(), "", "init")

	const start = "ledger: the record is set up, but Ledger's git hooks aren't: write git config hook.ledger-pre-commit.event: "
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, start) || !strings.HasSuffix(stderr, "\nfix: run ledger init again\n") {
		t.Errorf("ledger init failing to write git's config = %d, stdout %q, stderr %q; want 1, opening %q, and the fix to run it again", code, stdout, stderr, start)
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

	want := alreadySetUp +
		"created .ledger/sessions/\ncreated .ledger/research/\n" +
		"wrote git config hook.ledger-pre-commit\nwrote git config hook.ledger-pre-merge-commit\nwrote git config hook.ledger-pre-push\n" +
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

// alreadySetUp is how init opens in a repository already set up.
const alreadySetUp = "already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: " +
	"its git hooks' entries in git's config where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty\n"

func TestInitSaysWhatItDidWithEachOfLedgersEntries(t *testing.T) {
	l := newRepo(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	for _, dir := range []string{"sessions", "research"} {
		if err := os.MkdirAll(filepath.Join(l.root, ".ledger", dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeClaudeSetup(t, l.root)
	l.git.Local(map[string]string{
		githooks.Entry(githooks.PreCommit) + ".event":        githooks.PreCommit,
		githooks.Entry(githooks.PreCommit) + ".command":      githooks.Command("/usr/local/Cellar/ledger/0.1.0/bin/ledger", githooks.PreCommit),
		githooks.Entry(githooks.PreMergeCommit) + ".event":   githooks.PreMergeCommit,
		githooks.Entry(githooks.PreMergeCommit) + ".command": githooks.Command(l.binary, githooks.PreMergeCommit),
	})

	code, stdout, stderr := l.run(t.Context(), "", "init")

	want := alreadySetUp +
		"wrote git config hook.ledger-pre-commit\n" +
		"skipped git config hook.ledger-pre-merge-commit: Ledger's entry is already there\n" +
		"wrote git config hook.ledger-pre-push\n" +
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

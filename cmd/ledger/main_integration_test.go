//go:build integration

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// hooksOn is what init says where git's hooks are Ledger's, on.
const hooksOn = "git hooks: on, so ledger hook checks the record before each commit, merge and push\n"

// alreadySetUp is how init opens in a repository already set up.
const alreadySetUp = "already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: " +
	"its git hooks' entries in git's config where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty\n"

// claudeThere is what init in a repository already set up says where
// Ledger's Claude Code setup is all there.
const claudeThere = "skipped .claude/settings.json: Ledger's hooks are already there\n" +
	"skipped CLAUDE.md: its section on the design record is already there\n"

// addedDecision is what add prints of a new decision: its random id, the
// kind's letter, a digit from 2 to 9, then four of the digits 2 to 9 and
// the lower-case letters but i, l and o.
var addedDecision = regexp.MustCompile(`^D[2-9][2-9a-hjkmnp-z]{4}\n$`)

// summaryOf is the summary ledger agent printed as stdout, the practice
// after it cut away.
func summaryOf(stdout string) string {
	summary, _, _ := strings.Cut(stdout, "\n# How to keep the record\n")
	return summary
}

func TestAddThenShowInARealRepository(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	writeLeeAlone(t, root)
	write(t, filepath.Join(root, filepath.FromSlash(sessionFile)), "# 1 Dec 2026\n\n## The iPad key\n")
	m.cd(filepath.Join(root, ".ledger", "sessions"))

	input := `{"type":"decision","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"ipad","title":"t","text":"x"}`
	code, added, stderr := m.ledger(input, "add")
	if code != 0 || !addedDecision.MatchString(added) {
		t.Fatalf("ledger add = %d, stdout %q, stderr %q; want 0 and a random decision id", code, added, stderr)
	}
	id := strings.TrimSuffix(added, "\n")
	code, stdout, stderr := m.ledger("", "show", id)

	if code != 0 || !strings.HasPrefix(stdout, id+" decision, ") || stderr != "" {
		t.Errorf("ledger show %s = %d, stdout %q, stderr %q; want 0 and its history", id, code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "ledger.lock")); err != nil {
		t.Errorf("the lock isn't in the git folder: %v", err)
	}
}

func TestMigrateInARealRepositoryMovesAFormat1RecordToTheFormatThisLedgerWrites(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\npage_limit = 3000\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "plan.md"), "# Plan\n\n## Where we are\n")
	m.cd(root)

	code, stdout, stderr := m.ledger("", "migrate")

	if want := "migrated the record from format 1 to format 10\n"; code != 0 || !strings.Contains(stdout, want) || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, holding %q, and nothing", code, stdout, stderr, want)
	}
	if got, want := read(t, filepath.Join(root, ".ledger.toml")), "format = 10\npage_limits = { \".ledger/product.md\" = 3000 }\n"; got != want {
		t.Errorf(".ledger.toml reads %q, want %q", got, want)
	}
	if got, want := read(t, filepath.Join(root, filepath.FromSlash(peopleFile))), "people = [\n  { id = \"p938es\", name = \"Lee\" },\n\n]\n\ncontacts = [\n]\n\nservices = [\n]\n"; got != want {
		t.Errorf("%s reads %q, want %q", peopleFile, got, want)
	}
	if got := read(t, filepath.Join(root, ".ledger", "now.md")); got != "# Plan\n\n## Where we are\n" {
		t.Errorf(".ledger/now.md reads %q, want plan.md's text", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger", "plan.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger/plan.md is still there: %v", err)
	}
}

func TestAnOlderRecordInARealRepositoryHealsAtItsNextCommand(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	write(t, filepath.Join(root, ".ledger.toml"), "format = 2\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	// The session file of a day before format 7, which the migration moves
	// to Lee's, under the id it gives him.
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	m.cd(root)
	input := `{"type":"decision","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"ipad","title":"t","text":"x"}`

	code, stdout, stderr := m.ledger("", "list", "--json")

	refused := `{"error":{"kind":"failed","message":".ledger.toml: the record is format 2, older than this Ledger, which writes format 10, so it neither reads nor writes it until it's migrated",` +
		`"fix":"run ledger migrate now, do the steps it prints, and commit, then run this command again"}}` + "\n"
	if code != 1 || stdout != refused || stderr != "" {
		t.Errorf("ledger list --json = %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, refused)
	}
	if code, _, stderr := m.ledger(input, "add"); code != 1 || !strings.HasSuffix(stderr, "then run this command again\n") {
		t.Fatalf("ledger add = %d, stderr %q; want 1, saying to migrate then run it again", code, stderr)
	}
	if code, _, stderr := m.ledger("", "migrate"); code != 0 || stderr != "" {
		t.Fatalf("ledger migrate = %d, stderr %q; want 0 and nothing", code, stderr)
	}
	if code, _, stderr := m.ledger(input, "add"); code != 1 || !strings.HasSuffix(stderr, "ledger join --name NAME\n") {
		t.Fatalf("ledger add after migrating, by a machine whose person the record doesn't know = %d, stderr %q; want 1, naming ledger join", code, stderr)
	}
	m.unseat()
	if code, stdout, stderr := m.ledger("", "join", "--name", "Lee"); code != 0 || stderr != "" {
		t.Fatalf("ledger join --name Lee after migrating = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	if code, stdout, stderr := m.ledger(input, "add"); code != 0 || !addedDecision.MatchString(stdout) || stderr != "" {
		t.Errorf("ledger add after joining = %d, stdout %q, stderr %q; want 0, a random decision id and nothing", code, stdout, stderr)
	}
}

func TestRunOutsideARealRepository(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	dir := t.TempDir()
	m.setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	m.cd(dir)

	code, stdout, stderr := m.ledger("", "show", "D1")

	want := "ledger: this project isn't set up for Ledger: the folder is in no git repository\nfix: git init, then ledger setup\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger show D1 = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func TestInitThenCheckInARealRepository(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.gitAt(root, "config", "user.name", "Lee Overy")
	m.cd(root)

	if code, stdout, stderr := m.ledger("", "init"); code != 0 || !strings.HasPrefix(stdout, "set up Ledger, its first person Lee, as "+lee+"\n") {
		t.Fatalf("ledger init = %d, stdout %q, stderr %q; want it set up", code, stdout, stderr)
	}
	code, stdout, stderr := m.ledger("", "check")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check after init = %d, stdout %q, stderr %q; want 0 and nothing to report", code, stdout, stderr)
	}
	m.gitAt(root, "add", "-A")
	if code, stdout, stderr := m.ledger("", "check", "--staged"); code != 0 || stdout != "" {
		t.Errorf("ledger check --staged after init = %d, stdout %q, stderr %q; want 0 and nothing to report", code, stdout, stderr)
	}
	if code, stdout, _ := m.ledger("", "agent"); code != 0 || !strings.HasPrefix(stdout, "# Where the record stands\n") {
		t.Errorf("ledger agent after init = %d, stdout %q; want the summary", code, stdout)
	}
	if out, _, err := m.gitMayAt(root, "config", "--get", "core.hooksPath"); err == nil {
		t.Errorf("core.hooksPath after init = %q, want it never set", out)
	}
}

// freshRepo is a repository set up for no one, in the working folder, whose
// .gitignore holds ignore.
func freshRepo(t *testing.T, ignore string) (*machine, string) {
	t.Helper()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.gitAt(root, "config", "user.name", "Lee Overy")
	write(t, filepath.Join(root, ".gitignore"), ignore)
	m.cd(root)
	return m, root
}

func TestInitStopsWhereGitWouldIgnoreAFileItWrites(t *testing.T) {
	t.Parallel()
	m, root := freshRepo(t, "*.jsonl\n")

	code, stdout, stderr := m.ledger("", "init")

	want := "ledger: git ignores .ledger/record.jsonl by the rule *.jsonl at .gitignore:1, so no commit holds it\n" +
		"fix: remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml, then ledger init\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init, *.jsonl ignored = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ledger init, *.jsonl ignored, made .ledger/: %v", err)
	}
}

func TestInitInARepositorySetUpStopsWhereGitWouldIgnoreAFolderItMakes(t *testing.T) {
	t.Parallel()
	m, root := freshRepo(t, "")
	if code, _, stderr := m.ledger("", "init"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "-m", "set up")
	sessions := filepath.Join(root, ".ledger", "sessions")
	if err := os.Remove(sessions); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".gitignore"), "sessions/\n")

	code, stdout, stderr := m.ledger("", "init")

	want := "ledger: git ignores .ledger/sessions/ by the rule sessions/ at .gitignore:1, so no commit holds a file added there\n" +
		"fix: remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml, then ledger init\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init, set up, sessions/ ignored = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(sessions); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ledger init, set up, sessions/ ignored, made .ledger/sessions/: %v", err)
	}
}

func TestAFileOfTheProjectsOwnIgnoredInTheRecordsFolderIsNoneOfLedgersBusiness(t *testing.T) {
	t.Parallel()
	m, root := freshRepo(t, ".DS_Store\n")
	if code, _, stderr := m.ledger("", "init"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	write(t, filepath.Join(root, ".ledger", ".DS_Store"), "finder\n")

	code, stdout, stderr := m.ledger("", "check")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check, a .DS_Store ignored in .ledger/ = %d, stdout %q, stderr %q; want 0 and nothing to report", code, stdout, stderr)
	}
	if code, stdout, stderr := m.ledger("", "init"); code != 0 || !strings.HasPrefix(stdout, "already set up: ") {
		t.Errorf("ledger init again, a .DS_Store ignored in .ledger/ = %d, stdout %q, stderr %q; want it set up already", code, stdout, stderr)
	}
}

func TestOneRuleIgnoringManySessionFilesIsReportedOnce(t *testing.T) {
	t.Parallel()
	m, root := freshRepo(t, "")
	if code, _, stderr := m.ledger("", "init"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	write(t, filepath.Join(root, ".gitignore"), "# notes\nsessions/\n")
	for _, day := range []string{"01", "02", "03"} {
		write(t, filepath.Join(root, ".ledger", "sessions", "2026", "12", day+"-"+lee+".md"), "# A day\n")
	}

	code, stdout, stderr := m.ledger("", "check")

	want := "report: git ignores 3 files of the record by the rule sessions/ at .gitignore:2, .ledger/sessions/2026/12/01-" + lee + ".md among them, " +
		"so no commit holds them; remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger check, sessions/ ignored = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestInitRefusesInALinkedWorktree(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "wt")
	m.gitAt(root, "worktree", "add", "--quiet", worktree)
	m.cd(worktree)

	code, stdout, stderr := m.ledger("", "init", "--name", "Lee")

	want := "ledger: this is a linked worktree, and ledger init sets up the repository from its main checkout\n" +
		"fix: run ledger init in the repository's main checkout\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init in a worktree = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if entries, err := os.ReadDir(worktree); err != nil || len(entries) != 1 {
		t.Errorf("the worktree holds %v, %v after a refused init; want its .git alone", entries, err)
	}
}

func TestTheGuardLetsTheLogBeMendedOnlyWhileItMustBe(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.cd(root)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	edit := `{"cwd":"` + root + `","tool_name":"Edit","tool_input":{"file_path":".ledger/record.jsonl"}}`
	guard := func() int {
		code, _, _ := m.ledger(edit, "hook", "guard")
		return code
	}

	if code := guard(); code != 2 {
		t.Errorf("ledger hook guard on an edit of the log = %d, want 2", code)
	}
	rebase := filepath.Join(root, ".git", "rebase-merge")
	write(t, filepath.Join(rebase, "head-name"), "refs/heads/feature\n")
	if code := guard(); code != 0 {
		t.Errorf("ledger hook guard mid-rebase = %d, want 0: the conflict is mended by hand", code)
	}
	if err := os.RemoveAll(rebase); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "<<<<<<< HEAD\n")
	if code := guard(); code != 0 {
		t.Errorf("ledger hook guard on a log that doesn't load = %d, want 0", code)
	}
	write(t, filepath.Join(root, filepath.FromSlash(sessionFile)), "# 1 Dec 2026\n\n## The iPad key\n")
	d1 := `{"type":"decision","id":"D1","date":"2026-12-01","by":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"},"area":"keys","title":"t","text":"t"}` + "\n"
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), d1+d1)
	if code := guard(); code != 2 {
		t.Errorf("ledger hook guard on a log holding a line twice = %d, want 2: the line is one entry, and the log loads", code)
	}
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), d1+strings.Replace(d1, `"title":"t"`, `"title":"another"`, 1))
	if code := guard(); code != 0 {
		t.Errorf("ledger hook guard on a log holding two entries with one id = %d, want 0: the clash is mended by hand", code)
	}
}

func TestInitInAFreshCloneWritesLedgersEntries(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	origin := t.TempDir()
	m.gitAt(origin, "init", "--quiet")
	m.cd(origin)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	m.gitAt(origin, "add", "-A")
	m.gitAt(origin, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--no-verify", "-m", "set up")
	clone := filepath.Join(t.TempDir(), "clone")
	m.gitAt(origin, "clone", "--quiet", origin, clone)
	m.cd(clone)
	off := "\ngit hooks are off, so nothing checks the record before a commit or a push: hook.ledger-pre-commit isn't in git's config, " +
		"hook.ledger-pre-merge-commit isn't in git's config and hook.ledger-pre-push isn't in git's config; run ledger init\n"
	if _, stdout, _ := m.ledger("", "agent"); !strings.Contains(stdout, off) {
		t.Errorf("ledger agent in a fresh clone:\n%s\nwant it to say %q", stdout, off)
	}

	code, stdout, stderr := m.ledger("", "init")

	want := alreadySetUp +
		"created .ledger/sessions/\ncreated .ledger/research/\n" +
		"wrote git config hook.ledger-pre-commit\nwrote git config hook.ledger-pre-merge-commit\nwrote git config hook.ledger-pre-push\n" + claudeThere + hooksOn
	if code != 0 || stdout != want {
		t.Errorf("ledger init in a fresh clone = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
	if code, stdout, _ := m.ledger("", "check"); code != 0 || stdout != "" {
		t.Errorf("ledger check in the clone = %d, stdout %q; want 0 and the hooks on", code, stdout)
	}
}

func TestOnABranchFromBeforeLedgerEachCommandSaysSoAndInitRefuses(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet", "-b", "main")
	write(t, filepath.Join(root, "README.md"), "# Shop\n")
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "code")
	m.gitAt(root, "branch", "old")
	m.cd(root)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	m.gitAt(root, "checkout", "--quiet", "old")
	if _, err := os.Stat(filepath.Join(root, ".ledger", "research")); err != nil {
		t.Fatalf(".ledger/research/ after checking out a branch from before Ledger: %v, want the empty folder left, as git leaves it", err)
	}
	const want = "ledger: this branch is from before Ledger was set up: main holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto main, or merge it, rather than start a second record\n"

	for _, args := range [][]string{{"overview"}, {"check"}, {"init"}} {
		code, stdout, stderr := m.ledger("", args...)

		if code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", args, code, stdout, stderr, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger.toml after init on a branch from before Ledger: %v, want none written", err)
	}
}

func TestInitAgainWritesBackLedgersEntriesOnceRemoved(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.cd(root)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	for _, name := range []string{"hook.ledger-pre-commit", "hook.ledger-pre-push"} {
		m.gitAt(root, "config", "--local", "--remove-section", name)
	}
	if _, stdout, _ := m.ledger("", "check"); !strings.HasSuffix(stdout, "; run ledger init\n") {
		t.Errorf("ledger check with Ledger's entries removed = %q, want the hooks off, and to run ledger init", stdout)
	}

	code, stdout, _ := m.ledger("", "init")

	want := alreadySetUp +
		"wrote git config hook.ledger-pre-commit\nskipped git config hook.ledger-pre-merge-commit: Ledger's entry is already there\nwrote git config hook.ledger-pre-push\n" + claudeThere + hooksOn
	if code != 0 || stdout != want {
		t.Errorf("ledger init again = %d, stdout %q; want 0 and %q", code, stdout, want)
	}
	if _, stdout, _ := m.ledger("", "check"); stdout != "" {
		t.Errorf("ledger check once init wrote the entries back = %q, want nothing to report", stdout)
	}
}

func TestInitInARepositorySeededWithoutItAddsLedgersClaudeCodeSetup(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.cd(root)
	writeLeeAlone(t, root)
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	if code, _, stderr := m.ledger("", "init"); code != 0 {
		t.Fatalf("ledger init to write Ledger's entries = %d, stderr %q", code, stderr)
	}
	// init wrote Ledger's Claude Code setup too: put back the project's own, as where the record was copied across without init
	write(t, filepath.Join(root, "CLAUDE.md"), "# Shop\n")
	write(t, filepath.Join(root, ".claude", "settings.json"), `{"model": "opus"}`)
	missing := "report: Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction, " +
		"and nothing stops an edit of the log: .claude/settings.json lacks Ledger's SessionStart and PreToolUse hooks; run ledger init\n" +
		"report: Ledger's section of CLAUDE.md is missing, so nothing there points Claude to ledger agent or says only ledger add writes the record: " +
		"neither CLAUDE.md nor .claude/CLAUDE.md holds ## The design record; run ledger init\n"
	if code, stdout, _ := m.ledger("", "check"); code != 0 || stdout != missing {
		t.Errorf("ledger check without Ledger's Claude Code setup = %d, stdout %q; want 0 and %q", code, stdout, missing)
	}

	code, stdout, _ := m.ledger("", "init")

	added := "merged into .claude/settings.json: added Ledger's SessionStart and PreToolUse hooks\n" +
		"appended to CLAUDE.md: Ledger's section on the design record\n" + hooksOn
	if code != 0 || !strings.HasSuffix(stdout, added) {
		t.Errorf("ledger init again = %d, stdout %q; want it to end %q", code, stdout, added)
	}
	if settings, err := os.ReadFile(filepath.Join(root, ".claude", "settings.json")); err != nil || !strings.Contains(string(settings), `"model": "opus"`) {
		t.Errorf(".claude/settings.json = %q, %v; want its own keys kept", settings, err)
	}
	if code, stdout, _ := m.ledger("", "check"); code != 0 || stdout != "" {
		t.Errorf("ledger check once init added the setup = %d, stdout %q; want 0 and nothing to report", code, stdout)
	}
}

func TestOnABranchFromBeforeLedgerWhoseDefaultBranchIsDevelopInitRefuses(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	m.gitAt(t.TempDir(), "init", "--quiet", "--bare", "-b", "develop", origin)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet", "-b", "develop")
	m.gitAt(root, "remote", "add", "origin", origin)
	write(t, filepath.Join(root, "README.md"), "# Shop\n")
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "code")
	m.gitAt(root, "branch", "old")
	m.cd(root)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	m.gitAt(root, "push", "--quiet", "origin", "develop")
	if code, stdout, stderr := m.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check with origin's HEAD unset = %d, stdout %q, stderr %q; want 0 and nothing said", code, stdout, stderr)
	}
	m.gitAt(root, "checkout", "--quiet", "old")

	code, stdout, stderr := m.ledger("", "init")

	want := "ledger: this branch is from before Ledger was set up: develop holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto develop, or merge it, rather than start a second record\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}

func TestWithTheSettingsDeletedEachCommandSaysToRestoreThem(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.cd(root)
	if code, _, stderr := m.ledger("", "init", "--name", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	m.gitAt(root, "add", "-A")
	m.gitAt(root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	if err := os.Remove(filepath.Join(root, ".ledger.toml")); err != nil {
		t.Fatal(err)
	}
	const want = "ledger: .ledger.toml is gone from the working tree, though HEAD holds it\nfix: restore it with git restore .ledger.toml\n"

	for _, args := range [][]string{{"overview"}, {"init"}} {
		if code, stdout, stderr := m.ledger("", args...); code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s with .ledger.toml deleted = %d, stdout %q, stderr %q; want 1 and %q", args, code, stdout, stderr, want)
		}
	}
}

func TestInitWritesNoEntryWhereAnotherLedgerIsFirstOnThePath(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	other := filepath.Join(t.TempDir(), "ledger")
	write(t, other, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(other, 0o755); err != nil {
		t.Fatal(err)
	}
	m.setenv("PATH", filepath.Dir(other)+string(os.PathListSeparator)+m.getenv("PATH"))
	root := t.TempDir()
	m.gitAt(root, "init", "--quiet")
	m.cd(root)

	code, stdout, stderr := m.ledger("", "init", "--name", "Lee")

	if want := "ledger: the ledger first on the PATH is " + other + ", not this one, "; code != 1 || stdout != "" || !strings.HasPrefix(stderr, want) {
		t.Errorf("ledger init with another ledger first on the PATH = %d, stdout %q, stderr %q; want 1 and it to open %q", code, stdout, stderr, want)
	}
	if out, _, err := m.gitMayAt(root, "config", "--local", "--get-regexp", `^hook\.`); err == nil {
		t.Errorf("git's config after init refused holds %q, want no entry written", out)
	}
}

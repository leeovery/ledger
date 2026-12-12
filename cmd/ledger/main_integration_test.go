//go:build integration

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hooksOn is what init says where git's hooks are Ledger's, on.
const hooksOn = "git hooks: on, so ledger hook checks the record before each commit, merge and push\n"

func TestAddThenShowInARealRepository(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	t.Chdir(filepath.Join(root, ".ledger", "sessions"))

	input := `{"type":"decision","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"ipad","title":"t","text":"x"}`
	if code, stdout, stderr := ledger(t, input, "add"); code != 0 || stdout != "D1\n" {
		t.Fatalf("ledger add = %d, stdout %q, stderr %q; want 0 and D1", code, stdout, stderr)
	}
	code, stdout, stderr := ledger(t, "", "show", "D1")

	if code != 0 || !strings.HasPrefix(stdout, "D1 decision, ") || stderr != "" {
		t.Errorf("ledger show D1 = %d, stdout %q, stderr %q; want 0 and D1's history", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "ledger.lock")); err != nil {
		t.Errorf("the lock isn't in the git folder: %v", err)
	}
}

func TestMigrateInARealRepositoryAtTheFirstFormatHasNothingToMove(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	t.Chdir(root)

	code, stdout, stderr := ledger(t, "", "migrate")

	want := "nothing to migrate: the record is format 1, the format this Ledger writes\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger migrate = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestRunOutsideARealRepository(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Chdir(dir)

	code, stdout, stderr := ledger(t, "", "show", "D1")

	want := "ledger: this project isn't set up for Ledger: the folder is in no git repository\nfix: git init, then ledger setup\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger show D1 = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func ledger(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(t.Context(), args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// isolate keeps the person's git settings and their ledger out of the
// test: the ledger first on the PATH, which init finds and git's hooks
// call, is a link to this test binary, at the path it gives.
func isolate(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	link := filepath.Join(bin, "ledger")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return link
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInitThenCheckInARealRepository(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	gitIn(t, root, "config", "user.name", "Lee Overy")
	t.Chdir(root)

	if code, stdout, stderr := ledger(t, "", "init"); code != 0 || !strings.HasPrefix(stdout, "set up Ledger, owned by Lee\n") {
		t.Fatalf("ledger init = %d, stdout %q, stderr %q; want it set up", code, stdout, stderr)
	}
	code, stdout, stderr := ledger(t, "", "check")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check after init = %d, stdout %q, stderr %q; want 0 and nothing to report", code, stdout, stderr)
	}
	gitIn(t, root, "add", "-A")
	if code, stdout, stderr := ledger(t, "", "check", "--staged"); code != 0 || stdout != "" {
		t.Errorf("ledger check --staged after init = %d, stdout %q, stderr %q; want 0 and nothing to report", code, stdout, stderr)
	}
	if code, stdout, _ := ledger(t, "", "agent"); code != 0 || !strings.HasPrefix(stdout, "# Where the record stands\n") {
		t.Errorf("ledger agent after init = %d, stdout %q; want the summary", code, stdout)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "-C", root, "config", "--get", "core.hooksPath").CombinedOutput(); err == nil {
		t.Errorf("core.hooksPath after init = %q, want it never set", out)
	}
}

func TestInitRefusesInALinkedWorktree(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "x")
	worktree := filepath.Join(t.TempDir(), "wt")
	gitIn(t, root, "worktree", "add", "--quiet", worktree)
	t.Chdir(worktree)

	code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee")

	want := "ledger: this is a linked worktree, and ledger init sets up the repository from its main checkout\n" +
		"fix: run ledger setup again in the repository's main checkout\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init in a worktree = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if entries, err := os.ReadDir(worktree); err != nil || len(entries) != 1 {
		t.Errorf("the worktree holds %v, %v after a refused init; want its .git alone", entries, err)
	}
}

func TestInitInABareRepositorysWorktreeOnTheDefaultBranchAlone(t *testing.T) {
	tests := []struct {
		name string
		head string // the branch the bare repository's HEAD names
	}{
		{"its HEAD on main", "main"},
		{"its HEAD on master, which holds no commit", "master"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			bare := filepath.Join(t.TempDir(), "shop.git")
			gitIn(t, filepath.Dir(bare), "init", "--quiet", "--bare", "--initial-branch", tt.head, bare)
			main, feature := filepath.Join(t.TempDir(), "main"), filepath.Join(t.TempDir(), "feature")
			gitIn(t, bare, "worktree", "add", "--quiet", "-b", "main", main)
			gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "x")
			gitIn(t, bare, "worktree", "add", "--quiet", "-b", "feature", feature, "main")
			at, err := filepath.EvalSymlinks(main)
			if err != nil {
				t.Fatal(err)
			}

			t.Chdir(feature)
			code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee")
			want := "ledger: this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, main, checked out at " + at + "\nfix: run ledger setup again in the worktree on main\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger init in a bare repository's worktree on feature = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
			}

			t.Chdir(main)
			if code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 || !strings.HasPrefix(stdout, "set up Ledger, owned by Lee\n") {
				t.Errorf("ledger init in a bare repository's worktree on main = %d, stdout %q, stderr %q; want it set up", code, stdout, stderr)
			}
		})
	}
}

func TestSetupNeverNamesAGitFolderAsTheMainCheckout(t *testing.T) {
	isolate(t)
	main, gitDir, worktree := filepath.Join(t.TempDir(), "shop"), filepath.Join(t.TempDir(), "shop.git"), filepath.Join(t.TempDir(), "wt")
	gitIn(t, filepath.Dir(main), "init", "--quiet", "--separate-git-dir", gitDir, main)
	gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "x")
	gitIn(t, main, "worktree", "add", "--quiet", worktree)
	t.Chdir(worktree)

	code, stdout, stderr := ledger(t, "", "setup")

	if code != 0 || strings.Contains(stdout, "main checkout is at") || !strings.Contains(stdout, "so ask the owner where the main checkout is") {
		t.Errorf("ledger setup in a worktree of a separate git folder = %d, stderr %q:\n%s\nwant it to ask where the main checkout is, naming none", code, stderr, stdout)
	}
}

func TestTheGuardLetsTheLogBeMendedOnlyWhileItMustBe(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	edit := `{"cwd":"` + root + `","tool_name":"Edit","tool_input":{"file_path":".ledger/record.jsonl"}}`
	guard := func() int {
		code, _, _ := ledger(t, edit, "hook", "guard")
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
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	d1 := `{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"keys","title":"t","text":"t"}` + "\n"
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), d1+d1)
	if code := guard(); code != 2 {
		t.Errorf("ledger hook guard on a log with D1 twice = %d, want 2: ledger renumber mends that", code)
	}
}

func TestInitInAFreshCloneWritesLedgersHooks(t *testing.T) {
	isolate(t)
	origin := t.TempDir()
	gitIn(t, origin, "init", "--quiet")
	t.Chdir(origin)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, origin, "add", "-A")
	gitIn(t, origin, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--no-verify", "-m", "set up")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, origin, "clone", "--quiet", origin, clone)
	t.Chdir(clone)
	off := "\ngit hooks are off, so nothing checks the record before a commit or a push: .git/hooks/pre-commit isn't there, " +
		".git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push isn't there; run ledger init\n"
	if _, stdout, _ := ledger(t, "", "agent"); !strings.Contains(stdout, off) {
		t.Errorf("ledger agent in a fresh clone:\n%s\nwant it to say %q", stdout, off)
	}

	code, stdout, stderr := ledger(t, "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init writes no file but Ledger's git hooks that are missing or out of date, and makes the record's folders git dropped as empty\n" +
		"created .ledger/sessions/\ncreated .ledger/research/\n" +
		"created .git/hooks/pre-commit\ncreated .git/hooks/pre-merge-commit\ncreated .git/hooks/pre-push\n" + hooksOn
	if code != 0 || stdout != want {
		t.Errorf("ledger init in a fresh clone = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
	if code, stdout, _ := ledger(t, "", "check"); code != 0 || stdout != "" {
		t.Errorf("ledger check in the clone = %d, stdout %q; want 0 and the hooks on", code, stdout)
	}
}

func TestInitFoldsGitLFSsPrePushIntoLedgersAndAPushStillSendsItsObjects(t *testing.T) {
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs isn't installed")
	}
	isolate(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "-b", "main", origin)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet", "-b", "main")
	gitIn(t, root, "remote", "add", "origin", origin)
	gitIn(t, root, "lfs", "install", "--local")
	t.Chdir(root)

	code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee")

	replaced := "replaced .git/hooks/pre-push: Git LFS's, with Ledger's, which runs Git LFS's once its check passes; " +
		"git lfs install will now say the pre-push hook already exists, which is expected\n"
	if code != 0 || !strings.Contains(stdout, replaced) || strings.Contains(stdout, "report:") {
		t.Fatalf("ledger init beside Git LFS's pre-push = %d, stdout %q, stderr %q; want it to say %q, and the hooks on", code, stdout, stderr, replaced)
	}
	gitIn(t, root, "lfs", "track", "*.bin")
	const object = "a large object\n"
	write(t, filepath.Join(root, "model.bin"), object)
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up, with a large object")
	gitIn(t, root, "push", "--quiet", "origin", "main")

	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, t.TempDir(), "clone", "--quiet", origin, clone)
	gitIn(t, clone, "lfs", "install", "--local")
	gitIn(t, clone, "lfs", "pull")
	if data, err := os.ReadFile(filepath.Join(clone, "model.bin")); err != nil || string(data) != object {
		t.Errorf("model.bin in a fresh clone = %q, %v; want the object Git LFS's pre-push sent, %q", data, err, object)
	}
}

func TestOnABranchFromBeforeLedgerEachCommandSaysSoAndInitRefuses(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet", "-b", "main")
	write(t, filepath.Join(root, "README.md"), "# Shop\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "code")
	gitIn(t, root, "branch", "old")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	gitIn(t, root, "checkout", "--quiet", "old")
	if _, err := os.Stat(filepath.Join(root, ".ledger", "research")); err != nil {
		t.Fatalf(".ledger/research/ after checking out a branch from before Ledger: %v, want the empty folder left, as git leaves it", err)
	}
	const want = "ledger: this branch is from before Ledger was set up: main holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto main, or merge it, rather than start a second record\n"

	for _, args := range [][]string{{"overview"}, {"check"}, {"init"}} {
		code, stdout, stderr := ledger(t, "", args...)

		if code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", args, code, stdout, stderr, want)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger.toml")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger.toml after init on a branch from before Ledger: %v, want none written", err)
	}
}

func TestAnEmptyCoreHooksPathIsSaidToRunNoHooks(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, root, "config", "core.hooksPath", "")

	code, stdout, stderr := ledger(t, "", "check")

	want := "report: git hooks are off, so nothing checks the record before a commit or a push: core.hooksPath is empty, so git runs no hooks; " +
		"unset it with git config --unset core.hooksPath, then run ledger init\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger check with core.hooksPath empty = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestInitAgainWritesBackLedgersHooksOnceDeleted(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	for _, name := range []string{"pre-commit", "pre-push"} {
		if err := os.Remove(filepath.Join(root, ".git", "hooks", name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, stdout, _ := ledger(t, "", "check"); !strings.HasSuffix(stdout, "; run ledger init\n") {
		t.Errorf("ledger check with Ledger's hooks deleted = %q, want the hooks off, and to run ledger init", stdout)
	}

	code, stdout, _ := ledger(t, "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init writes no file but Ledger's git hooks that are missing or out of date, and makes the record's folders git dropped as empty\n" +
		"created .git/hooks/pre-commit\nskipped .git/hooks/pre-merge-commit: Ledger's hook is already there\ncreated .git/hooks/pre-push\n" + hooksOn
	if code != 0 || stdout != want {
		t.Errorf("ledger init again = %d, stdout %q; want 0 and %q", code, stdout, want)
	}
	if _, stdout, _ := ledger(t, "", "check"); stdout != "" {
		t.Errorf("ledger check once init wrote the hooks back = %q, want nothing to report", stdout)
	}
}

func TestOnABranchFromBeforeLedgerWhoseDefaultBranchIsDevelopInitRefuses(t *testing.T) {
	isolate(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "-b", "develop", origin)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet", "-b", "develop")
	gitIn(t, root, "remote", "add", "origin", origin)
	write(t, filepath.Join(root, "README.md"), "# Shop\n")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "code")
	gitIn(t, root, "branch", "old")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	gitIn(t, root, "push", "--quiet", "origin", "develop")
	if code, stdout, stderr := ledger(t, "", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check with origin's HEAD unset = %d, stdout %q, stderr %q; want 0 and nothing said", code, stdout, stderr)
	}
	gitIn(t, root, "checkout", "--quiet", "old")

	code, stdout, stderr := ledger(t, "", "init")

	want := "ledger: this branch is from before Ledger was set up: develop holds .ledger.toml, and this checkout doesn't\n" +
		"fix: rebase onto develop, or merge it, rather than start a second record\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init on a branch from before Ledger = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}

func TestWithTheSettingsDeletedEachCommandSaysToRestoreThem(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up")
	if err := os.Remove(filepath.Join(root, ".ledger.toml")); err != nil {
		t.Fatal(err)
	}
	const want = "ledger: .ledger.toml is gone from the working tree, though HEAD holds it\nfix: restore it with git restore .ledger.toml\n"

	for _, args := range [][]string{{"overview"}, {"init"}} {
		if code, stdout, stderr := ledger(t, "", args...); code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s with .ledger.toml deleted = %d, stdout %q, stderr %q; want 1 and %q", args, code, stdout, stderr, want)
		}
	}
}

func TestInitWritesNoHookWhereAnotherLedgerIsFirstOnThePath(t *testing.T) {
	isolate(t)
	other := filepath.Join(t.TempDir(), "ledger")
	write(t, other, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(other, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(other)+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	t.Chdir(root)

	code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee")

	if want := "ledger: the ledger first on the PATH is " + other + ", not this one, "; code != 1 || stdout != "" || !strings.HasPrefix(stderr, want) {
		t.Errorf("ledger init with another ledger first on the PATH = %d, stdout %q, stderr %q; want 1 and it to open %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "hooks", "pre-commit")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".git/hooks/pre-commit after init refused: %v, want none written", err)
	}
}

func TestGitLFSInstalledAfterLedgerIsNamedAndFoldedInByInit(t *testing.T) {
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs isn't installed")
	}
	isolate(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "-b", "main", origin)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet", "-b", "main")
	gitIn(t, root, "remote", "add", "origin", origin)
	t.Chdir(root)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	_ = exec.CommandContext(t.Context(), "git", "-C", root, "lfs", "install", "--local").Run() // says pre-push already exists, and leaves it
	gitIn(t, root, "lfs", "track", "*.bin")
	skipped := "report: Git LFS is used here, but .git/hooks/pre-push doesn't run it, so a push sends no LFS objects; run ledger init\n"
	if _, stdout, _ := ledger(t, "", "check"); stdout != skipped {
		t.Errorf("ledger check with Git LFS installed after Ledger = %q, want %q", stdout, skipped)
	}

	code, stdout, _ := ledger(t, "", "init")

	rewrote := "rewrote .git/hooks/pre-push: Ledger's, to run Git LFS's too; git lfs install will now say the pre-push hook already exists, which is expected\n"
	if code != 0 || !strings.Contains(stdout, rewrote) || strings.Contains(stdout, "report:") {
		t.Fatalf("ledger init once Git LFS is installed = %d, stdout %q; want it to say %q, and the hooks on", code, stdout, rewrote)
	}
	const object = "a large object\n"
	write(t, filepath.Join(root, "model.bin"), object)
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "set up, with a large object")
	gitIn(t, root, "push", "--quiet", "origin", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, t.TempDir(), "clone", "--quiet", origin, clone)
	gitIn(t, clone, "lfs", "install", "--local")
	gitIn(t, clone, "lfs", "pull")
	if data, err := os.ReadFile(filepath.Join(clone, "model.bin")); err != nil || string(data) != object {
		t.Errorf("model.bin in a fresh clone = %q, %v; want the object pushed, %q", data, err, object)
	}
}

//go:build integration

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

	want := "ledger: this project isn't set up for Ledger: the folder is in no git repository\nfix: git init, then ledger init\n"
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

// isolate keeps the person's git settings out of the test.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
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
		"fix: run ledger init in the repository's main checkout\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger init in a worktree = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if entries, err := os.ReadDir(worktree); err != nil || len(entries) != 1 {
		t.Errorf("the worktree holds %v, %v after a refused init; want its .git alone", entries, err)
	}
}

func TestInitBesideGitsOwnHooksLeavesThemRunningAndCheckSaysSo(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	gitIn(t, root, "init", "--quiet")
	write(t, filepath.Join(root, ".git", "hooks", "pre-commit"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(root, ".git", "hooks", "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	if code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 || !strings.Contains(stdout, "core.hooksPath is unset, and .git/hooks/ holds pre-commit") {
		t.Fatalf("ledger init = %d, stdout %q, stderr %q; want core.hooksPath left unset", code, stdout, stderr)
	}
	code, stdout, _ := ledger(t, "", "check")

	if want := "report: git hooks aren't turned on: core.hooksPath is unset"; code != 0 || !strings.HasPrefix(stdout, want) {
		t.Errorf("ledger check = %d, stdout %q; want 0 and %q", code, stdout, want)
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

func TestInitInAFreshCloneTurnsTheHooksOn(t *testing.T) {
	isolate(t)
	origin := t.TempDir()
	gitIn(t, origin, "init", "--quiet")
	t.Chdir(origin)
	if code, _, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stderr %q", code, stderr)
	}
	gitIn(t, origin, "add", "-A")
	gitIn(t, origin, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "core.hooksPath=/dev/null", "commit", "--quiet", "-m", "set up")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, origin, "clone", "--quiet", origin, clone)
	t.Chdir(clone)
	if _, stdout, _ := ledger(t, "", "agent"); !strings.Contains(stdout, "git hooks: off") {
		t.Errorf("ledger agent in a fresh clone:\n%s\nwant it to say the git hooks are off", stdout)
	}

	code, stdout, stderr := ledger(t, "", "init")

	want := "already set up: .ledger.toml is at the repository's root, so init wrote no file\nset core.hooksPath to .githooks\n"
	if code != 0 || stdout != want {
		t.Errorf("ledger init in a fresh clone = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
	if code, stdout, _ := ledger(t, "", "check"); code != 0 || stdout != "" {
		t.Errorf("ledger check in the clone = %d, stdout %q; want 0 and the hooks on", code, stdout)
	}
}

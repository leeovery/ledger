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

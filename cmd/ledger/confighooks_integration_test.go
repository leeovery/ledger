//go:build integration

package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// appleGit is the git macOS ships, which a Git client started from the Dock
// may run in place of the one on the person's PATH.
const appleGit = "/usr/bin/git"

// initFlow is a flow set up by ledger init, not by hand: its git hooks are
// the entries init wrote, calling the ledger isolate put on the PATH.
func initFlow(t *testing.T) *flow {
	t.Helper()
	ledgerAt := isolate(t)
	t.Setenv("GIT_EDITOR", "true")
	f := &flow{t: t, root: resolvedTemp(t), remote: filepath.Join(t.TempDir(), "origin.git"), ledger: ledgerAt}
	f.git("init", "-q", "--bare", f.remote)
	f.git("init", "-q", "-b", "main")
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		f.git("config", kv[0], kv[1])
	}
	f.git("remote", "add", "origin", f.remote)
	t.Chdir(f.root)
	if code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 || !strings.HasSuffix(stdout, hooksOn+"next: ledger agent prints how to keep the record\n") {
		t.Fatalf("ledger init = %d, stdout %q, stderr %q; want the hooks on", code, stdout, stderr)
	}
	write(t, filepath.Join(f.root, sessionFile), "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n")
	return f
}

// entriesHeld is what the repository's own git config holds under
// Ledger's names, as git config --get-regexp prints it.
func (f *flow) entriesHeld() string {
	f.t.Helper()
	return f.git("config", "--local", "--get-regexp", `^hook\.ledger-`)
}

// rewriteD1 changes D1's title in the log, as no one may, and stages it.
func (f *flow) rewriteD1() {
	f.t.Helper()
	write(f.t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("add", "-A")
}

// withAppleGit puts Apple's git first on the PATH, where it is there and
// isn't the git the PATH gives already, and reports whether it did.
func withAppleGit(t *testing.T) bool {
	t.Helper()
	onPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(appleGit); err != nil || resolvedPath(onPath) == resolvedPath(appleGit) {
		return false
	}
	bin := t.TempDir()
	if err := os.Symlink(appleGit, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return true
}

// workingTree is every file and folder under root but .git, each with its
// mode and text.
func workingTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		text := ""
		if !d.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text = string(data)
		}
		tree[path] = info.Mode().String() + " " + text
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func resolvedPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

func TestInitWritesLedgersEntriesAndGitRunsThem(t *testing.T) {
	for _, apple := range []bool{false, true} {
		name := "the git on the PATH"
		if apple {
			name = "Apple's git"
		}
		t.Run(name, func(t *testing.T) {
			if apple && !withAppleGit(t) {
				t.Skip(appleGit + " isn't there, or is the git on the PATH")
			}
			f := initFlow(t)

			var want strings.Builder
			for _, hook := range githooks.Names() {
				want.WriteString(githooks.Entry(hook) + ".command " + githooks.Command(f.ledger, hook) + "\n")
				want.WriteString(githooks.Entry(hook) + ".event " + hook + "\n")
			}
			if held := f.entriesHeld(); held != want.String() {
				t.Errorf("git's config after init holds\n%s\nwant\n%s", held, want.String())
			}
			for _, hook := range githooks.Names() {
				if _, err := os.Lstat(filepath.Join(f.root, ".git", "hooks", hook)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf(".git/hooks/%s after init: %v, want no hook file written", hook, err)
				}
			}
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
				t.Fatalf("git push of D1 = %v, %q; want it through, saying nothing", err, out)
			}

			f.rewriteD1()
			if out, err := f.gitMay("commit", "-q", "-m", "rewrite D1"); err == nil || !strings.Contains(out, "changes what HEAD holds") {
				t.Errorf("git commit of a rewritten log line = %v, %q; want hook.ledger-pre-commit to refuse it", err, out)
			}
			f.git("commit", "-q", "--no-verify", "-m", "rewrite D1")
			if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, "changes what origin/main holds") {
				t.Errorf("git push of a rewritten pushed line = %v, %q; want hook.ledger-pre-push, given git's arguments and stdin, to refuse it", err, out)
			}

			before, tree := f.entriesHeld(), workingTree(t, f.root)
			code, stdout, stderr := ledger(t, "", "init")
			again := alreadySetUp +
				"skipped git config hook.ledger-pre-commit: Ledger's entry is already there\n" +
				"skipped git config hook.ledger-pre-merge-commit: Ledger's entry is already there\n" +
				"skipped git config hook.ledger-pre-push: Ledger's entry is already there\n" + claudeThere + hooksOn
			if code != 0 || stdout != again || stderr != "" {
				t.Errorf("ledger init again = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, again)
			}
			if after := f.entriesHeld(); after != before {
				t.Errorf("git's config after init again holds\n%s\nwant it as it was\n%s", after, before)
			}
			if after := workingTree(t, f.root); !maps.Equal(after, tree) {
				t.Errorf("the working tree after init again = %q, want it as it was, %q", after, tree)
			}
		})
	}
}

func TestALinkedWorktreeRunsLedgersEntries(t *testing.T) {
	f := initFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	wt := filepath.Join(resolvedTemp(t), "feature")
	f.git("worktree", "add", "-q", "-b", "feature", wt)
	w := &flow{t: t, root: wt, remote: f.remote, ledger: f.ledger}
	t.Chdir(wt)

	w.rewriteD1()
	out, err := w.gitMay("commit", "-q", "-m", "rewrite D1")

	if err == nil || !strings.Contains(out, "changes what HEAD holds") {
		t.Errorf("git commit of a rewritten log line in a linked worktree = %v, %q; want hook.ledger-pre-commit to refuse it", err, out)
	}
}

func TestLedgersEntriesRunWhateverCoreHooksPathNames(t *testing.T) {
	tests := []struct {
		name  string
		hooks string // the folder core.hooksPath names
		husky bool   // a husky-style pre-commit there
	}{
		{name: "a husky-style folder", hooks: ".husky/_", husky: true},
		{name: "a folder that isn't there", hooks: ".hooks-gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := initFlow(t)
			if tt.husky {
				hook := filepath.Join(f.root, filepath.FromSlash(tt.hooks), "pre-commit")
				write(t, hook, "#!/bin/sh\necho husky ran >&2\n")
				if err := os.Chmod(hook, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			f.git("config", "core.hooksPath", tt.hooks)
			if code, stdout, _ := ledger(t, "", "check"); code != 0 || stdout != "" {
				t.Errorf("ledger check with core.hooksPath at %s = %d, %q; want the hooks on, nothing to report", tt.hooks, code, stdout)
			}

			f.rewriteD1()
			out, err := f.gitMay("commit", "-q", "-m", "rewrite D1")

			if err == nil || !strings.Contains(out, "changes what HEAD holds") {
				t.Errorf("git commit of a rewritten log line, core.hooksPath at %s = %v, %q; want hook.ledger-pre-commit to refuse it", tt.hooks, err, out)
			}
			if !tt.husky {
				return
			}
			f.git("reset", "-q", "--hard")
			write(t, filepath.Join(f.root, "README.md"), "# Shop\n")
			f.git("add", "-A")
			if out, err := f.gitMay("commit", "-q", "-m", "a readme"); err != nil || out != "husky ran\n" {
				t.Errorf("git commit of a readme beside husky's hook = %v, %q; want it through, husky's hook run", err, out)
			}
		})
	}
}

func TestAProjectsOwnPrePushRunsBesideLedgersEntry(t *testing.T) {
	f := initFlow(t)
	ran := filepath.Join(t.TempDir(), "own pre-push")
	hook := filepath.Join(f.root, ".git", "hooks", "pre-push")
	write(t, hook, "#!/bin/sh\nprintf '%s %s\\n' \"$1\" \"$2\" > '"+ran+"'\ncat >> '"+ran+"'\n")
	if err := os.Chmod(hook, 0o755); err != nil {
		t.Fatal(err)
	}
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	tip := f.commitID("HEAD")

	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
		t.Fatalf("git push of D1 = %v, %q; want it through, saying nothing", err, out)
	}

	want := "origin " + f.remote + "\nrefs/heads/main " + tip + " refs/heads/main 0000000000000000000000000000000000000000\n"
	if got := read(t, ran); got != want {
		t.Errorf("the project's own pre-push was given %q, want git's arguments and its whole stdin, %q", got, want)
	}
	f.rewriteD1()
	f.git("commit", "-q", "--no-verify", "-m", "rewrite D1")
	if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, "changes what origin/main holds") {
		t.Errorf("git push of a rewritten pushed line beside the project's own pre-push = %v, %q; want hook.ledger-pre-push to refuse it", err, out)
	}
}

func TestACommitPassesWithAWarningOnceTheLedgerInitFoundIsGone(t *testing.T) {
	f := initFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	if err := os.Remove(f.ledger); err != nil {
		t.Fatal(err)
	}
	f.rewriteD1()

	out, err := f.gitMay("commit", "-q", "-m", "rewrite D1")

	if want := "ledger: not installed at " + f.ledger + ", so the record isn't checked\n"; err != nil || out != want {
		t.Errorf("git commit with the ledger gone = %v, %q; want it through, with %q", err, out, want)
	}
}

// TestAnEntryWithACommandAndNoEventCommitsAndInitWritesItAgain is the
// state a write of init cut off between an entry's command and its event
// leaves: git ignores the command, so commits and init still run.
func TestAnEntryWithACommandAndNoEventCommitsAndInitWritesItAgain(t *testing.T) {
	f := initFlow(t)
	f.git("config", "--local", "--unset", "hook.ledger-pre-commit.event")
	write(t, filepath.Join(f.root, "README.md"), "# Shop\n")
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "-m", "a readme"); err != nil || out != "" {
		t.Fatalf("git commit with hook.ledger-pre-commit's event unset = %v, %q; want it through", err, out)
	}
	stale := "report: git hooks are off, so nothing checks the record before a commit: hook.ledger-pre-commit isn't as Ledger writes it now; run ledger init\n"
	if code, stdout, stderr := ledger(t, "", "check"); code != 0 || stdout != stale || stderr != "" {
		t.Errorf("ledger check with hook.ledger-pre-commit's event unset = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, stale)
	}

	code, stdout, stderr := ledger(t, "", "init")

	if code != 0 || !strings.Contains(stdout, "wrote git config hook.ledger-pre-commit\n") || !strings.HasSuffix(stdout, hooksOn) {
		t.Errorf("ledger init = %d, stdout %q, stderr %q; want hook.ledger-pre-commit written again, and the hooks on", code, stdout, stderr)
	}
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.rewriteD1()
	if out, err := f.gitMay("commit", "-q", "-m", "rewrite D1"); err == nil || !strings.Contains(out, "changes what HEAD holds") {
		t.Errorf("git commit of a rewritten log line once init wrote the entry again = %v, %q; want hook.ledger-pre-commit to refuse it", err, out)
	}
}

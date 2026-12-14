package githooks_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// fakeLedger is a ledger on the PATH that notes the command line it is run
// with, then what it reads on stdin, and exits with $LEDGER_EXIT.
const fakeLedger = `#!/bin/sh
echo "$*" > "$LEDGER_RAN"
cat >> "$LEDGER_RAN"
exit "${LEDGER_EXIT:-0}"
`

const pushLine = "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main 0000000000000000000000000000000000000000\n"

func TestEachHookHandsGitsCallToTheLedgerAtItsPath(t *testing.T) {
	tests := []struct {
		hook  string
		lfs   bool
		stdin string
		want  string
	}{
		{"pre-commit", false, "", "hook pre-commit\n"},
		{"pre-merge-commit", false, "", "hook pre-merge-commit\n"},
		{"pre-push", false, pushLine, "hook pre-push origin https://example.com/x.git\n" + pushLine},
		{"pre-push", true, pushLine, "hook pre-push --lfs origin https://example.com/x.git\n" + pushLine},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s, LFS %v", tt.hook, tt.lfs), func(t *testing.T) {
			ran, code := runHook(t, tt.hook, tt.lfs, tt.stdin, "0")

			if code != 0 || ran != tt.want {
				t.Errorf("%s ran ledger as %q and exited %d; want %q and 0", tt.hook, ran, code, tt.want)
			}
		})
	}
}

func TestAHookFailsAsLedgerHookDoes(t *testing.T) {
	for _, name := range githooks.Names() {
		t.Run(name, func(t *testing.T) {
			if _, code := runHook(t, name, false, "", "3"); code != 3 {
				t.Errorf("%s with ledger hook exiting 3 exited %d, want 3", name, code)
			}
		})
	}
}

func TestAHookWarnsAndPassesWhereItsLedgerIsGone(t *testing.T) {
	for _, name := range githooks.Names() {
		t.Run(name, func(t *testing.T) {
			ran, stderr, code := runHookWithoutLedger(t, name, false, pushLine)

			want := "ledger: not installed at /gone/it's here/ledger, so the record isn't checked\n"
			if code != 0 || stderr != want || ran != "" {
				t.Errorf("%s = exit %d, stderr %q, ran %q; want 0, %q and nothing run", name, code, stderr, ran, want)
			}
		})
	}
}

func TestPrePushStillRunsGitLFSsWhereItsLedgerIsGone(t *testing.T) {
	ran, _, code := runHookWithoutLedger(t, githooks.PrePush, true, pushLine)

	if want := "lfs pre-push origin https://example.com/x.git\n" + pushLine; code != 0 || ran != want {
		t.Errorf("pre-push ran git as %q and exited %d; want %q and 0", ran, code, want)
	}
}

func TestHooksAreEachNamedOnce(t *testing.T) {
	if want := []string{"pre-commit", "pre-merge-commit", "pre-push"}; !slices.Equal(githooks.Names(), want) {
		t.Errorf("Names() are %q, want %q", githooks.Names(), want)
	}
}

// The hooks as init writes them, calling /opt/homebrew/bin/ledger.
const (
	preCommit = "#!/bin/sh\n" +
		"ledger='/opt/homebrew/bin/ledger'\n" +
		"[ -x \"$ledger\" ] && exec \"$ledger\" hook pre-commit\n" +
		"printf '%s\\n' \"ledger: not installed at $ledger, so the record isn't checked\" >&2\n"
	prePushLFS = "#!/bin/sh\n" +
		"ledger='/opt/homebrew/bin/ledger'\n" +
		"[ -x \"$ledger\" ] && exec \"$ledger\" hook pre-push --lfs \"$@\"\n" +
		"printf '%s\\n' \"ledger: not installed at $ledger, so the record isn't checked\" >&2\n" +
		"exec git lfs pre-push \"$@\"\n"
)

func TestScriptWritesEachHook(t *testing.T) {
	bin := "/opt/homebrew/bin/ledger"
	tests := []struct {
		name string
		call githooks.Call
		want string
	}{
		{githooks.PreCommit, githooks.Call{Binary: bin}, preCommit},
		{githooks.PreMergeCommit, githooks.Call{Binary: bin}, strings.ReplaceAll(preCommit, "pre-commit", "pre-merge-commit")},
		{githooks.PrePush, githooks.Call{Binary: bin}, strings.ReplaceAll(preCommit, "hook pre-commit", "hook pre-push \"$@\"")},
		{githooks.PrePush, githooks.Call{Binary: bin, LFS: true}, prePushLFS},
		{githooks.PreCommit, githooks.Call{Binary: bin, LFS: true}, preCommit},
	}
	for _, tt := range tests {
		if got := tt.call.Script(tt.name); got != tt.want {
			t.Errorf("%+v.Script(%s) =\n%s\nwant\n%s", tt.call, tt.name, got, tt.want)
		}
	}
}

func TestParseHook(t *testing.T) {
	const bin = "/opt/homebrew/bin/ledger"
	tests := []struct {
		name   string
		hook   string
		script string
		want   githooks.Call
		ok     bool
	}{
		{"Ledger's pre-commit as init writes it", "pre-commit", preCommit, githooks.Call{Binary: bin}, true},
		{"Ledger's pre-push running Git LFS's", "pre-push", prePushLFS, githooks.Call{Binary: bin, LFS: true}, true},
		{"no final newline", "pre-commit", strings.TrimSuffix(preCommit, "\n"), githooks.Call{Binary: bin}, true},
		{"a line after it", "pre-commit", preCommit + "make lint\n", githooks.Call{}, false},
		{"Git LFS's pre-push dropped", "pre-push", strings.TrimSuffix(prePushLFS, "exec git lfs pre-push \"$@\"\n"), githooks.Call{}, false},
		{"a binary not named ledger", "pre-commit", strings.ReplaceAll(preCommit, bin, "/usr/bin/true"), githooks.Call{}, false},
		{"an older Ledger's pre-commit", "pre-commit", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-commit\n", githooks.Call{Binary: bin, Older: true}, true},
		{"an older Ledger's pre-push", "pre-push", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-push \"$@\"\n", githooks.Call{Binary: bin, Older: true}, true},
		{"an older Ledger's pre-push running Git LFS's", "pre-push", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-push --lfs \"$@\"\n", githooks.Call{Binary: bin, LFS: true, Older: true}, true},
		{"any whole path to a ledger", "pre-commit", "#!/bin/sh\nexec '/home/dalia/go/bin/ledger' hook pre-commit\n", githooks.Call{Binary: "/home/dalia/go/bin/ledger", Older: true}, true},
		{"a path with a quote in it", "pre-commit", "#!/bin/sh\nexec '/tmp/it'\\''s/ledger' hook pre-commit\n", githooks.Call{Binary: "/tmp/it's/ledger", Older: true}, true},
		{"an older Ledger's, with no final newline", "pre-commit", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-commit", githooks.Call{Binary: bin, Older: true}, true},
		{"--lfs on a hook other than pre-push", "pre-commit", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-commit --lfs\n", githooks.Call{}, false},
		{"a carriage return", "pre-commit", "#!/bin/sh\r\nexec '/opt/homebrew/bin/ledger' hook pre-commit\r\n", githooks.Call{}, false},
		{"a line joined to it", "pre-commit", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-commit; make lint\n", githooks.Call{}, false},
		{"a line after an older Ledger's", "pre-commit", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-commit\nmake lint\n", githooks.Call{}, false},
		{"a line before it", "pre-commit", "#!/bin/sh\nmake lint\nexec '/opt/homebrew/bin/ledger' hook pre-commit\n", githooks.Call{}, false},
		{"a relative path", "pre-commit", "#!/bin/sh\nexec 'bin/ledger' hook pre-commit\n", githooks.Call{}, false},
		{"the path unquoted", "pre-commit", "#!/bin/sh\nexec /opt/homebrew/bin/ledger hook pre-commit\n", githooks.Call{}, false},
		{"ledger by the PATH", "pre-commit", "#!/bin/sh\nexec ledger hook pre-commit\n", githooks.Call{}, false},
		{"Ledger's pre-commit, read as pre-push", "pre-push", preCommit, githooks.Call{}, false},
		{"pre-push without git's arguments", "pre-push", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-push\n", githooks.Call{}, false},
		{"Ledger's first script", "pre-commit", "#!/bin/sh\nexec ledger check --staged\n", githooks.Call{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := githooks.ParseHook(tt.hook, []byte(tt.script))
			if got != tt.want || ok != tt.ok {
				t.Errorf("ParseHook(%s, %q) = %+v, %v; want %+v, %v", tt.hook, tt.script, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestEachHookParsesAsTheCallThatWroteIt(t *testing.T) {
	for _, call := range []githooks.Call{{Binary: "/opt/homebrew/bin/ledger"}, {Binary: "/a b/it's/ledger", LFS: true}, {Binary: "/opt/homebrew/bin/ledger", LFS: true, Older: true}} {
		for _, name := range githooks.Names() {
			t.Run(name+" calling "+call.Binary, func(t *testing.T) {
				want := call
				want.LFS = call.LFS && name == githooks.PrePush
				script := want.Script(name)
				if got, ok := githooks.ParseHook(name, []byte(script)); got != want || !ok {
					t.Errorf("ParseHook(%s, %q) = %+v, %v; want %+v, true", name, script, got, ok, want)
				}
			})
		}
	}
}

func TestIsLFSStock(t *testing.T) {
	// As git lfs install wrote it, in git-lfs 3.8.1.
	const stock = "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { printf >&2 \"\\n%s\\n\\n\" \"This repository is configured for Git LFS but 'git-lfs' was not found on your path. If you no longer wish to use Git LFS, remove this hook by deleting the 'pre-push' file in the hooks directory (set by 'core.hookspath'; usually '.git/hooks').\"; exit 2; }\ngit lfs pre-push \"$@\"\n"
	tests := []struct {
		name   string
		hook   string
		script string
		want   bool
	}{
		{"as git lfs install writes it", "pre-push", stock, true},
		{"an older version's wording", "pre-push", "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { echo >&2 \"\\nThis repository is configured for Git LFS but 'git-lfs' was not found on your path.\\n\"; exit 2; }\ngit lfs pre-push \"$@\"\n", true},
		{"with a line added", "pre-push", stock + "make lint\n", false},
		{"read as another hook", "post-merge", stock, false},
		{"Git LFS's post-merge", "post-merge", strings.ReplaceAll(stock, "pre-push", "post-merge"), true},
		{"running another command", "pre-push", strings.Replace(stock, "git lfs pre-push", "git lfs post-merge", 1), false},
		{"Ledger's", "pre-push", "#!/bin/sh\nexec '/opt/homebrew/bin/ledger' hook pre-push \"$@\"\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := githooks.IsLFSStock(tt.hook, []byte(tt.script)); got != tt.want {
				t.Errorf("IsLFSStock(%s, %q) = %v, want %v", tt.hook, tt.script, got, tt.want)
			}
		})
	}
}

func TestThere(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	writeScript(t, file, "")
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"a file", file, true},
		{"a link that leads nowhere", dangling, true},
		{"nothing", filepath.Join(dir, "nothing"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := githooks.There(tt.path)
			if err != nil || got != tt.want {
				t.Errorf("There(%s) = %v, %v; want %v, nil", tt.path, got, err, tt.want)
			}
		})
	}
}

// runHook runs Ledger's hook of the name, calling a fake ledger at a path
// that needs quoting and isn't on the PATH, as git runs a push's, the fake
// exiting with exit; it gives what ledger was run with and read, and the
// hook's exit code.
func runHook(t *testing.T, name string, lfs bool, stdin, exit string) (ran string, code int) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "it's here", "ledger")
	writeScript(t, bin, fakeLedger)
	hook := filepath.Join(dir, name)
	writeScript(t, hook, githooks.Call{Binary: bin, LFS: lfs}.Script(name))
	cmd := exec.CommandContext(t.Context(), hook, "origin", "https://example.com/x.git") // pre-push's remote and URL; the rest take none
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LEDGER_RAN=" + filepath.Join(dir, "ran"), "LEDGER_EXIT=" + exit}
	cmd.Stdin = strings.NewReader(stdin)
	if name != githooks.PrePush {
		cmd.Args = cmd.Args[:1]
	}
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", name, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ran"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data), code
}

// runHookWithoutLedger runs Ledger's hook of the name, calling a ledger
// that isn't there, as git runs a push's, with a fake git first on the PATH
// that notes how it is run, as fakeLedger does; it gives what git was run
// with and read, the hook's stderr, and its exit code.
func runHookWithoutLedger(t *testing.T, name string, lfs bool, stdin string) (ran, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	writeScript(t, filepath.Join(dir, "bin", "git"), fakeLedger)
	hook := filepath.Join(dir, name)
	writeScript(t, hook, githooks.Call{Binary: "/gone/it's here/ledger", LFS: lfs}.Script(name))
	cmd := exec.CommandContext(t.Context(), hook, "origin", "https://example.com/x.git")
	cmd.Env = []string{"PATH=" + filepath.Join(dir, "bin") + ":/usr/bin:/bin", "LEDGER_RAN=" + filepath.Join(dir, "ran")}
	cmd.Stdin = strings.NewReader(stdin)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	if name != githooks.PrePush {
		cmd.Args = cmd.Args[:1]
	}
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", name, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ran"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data), errOut.String(), code
}

func writeScript(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), githooks.Perm); err != nil {
		t.Fatal(err)
	}
}

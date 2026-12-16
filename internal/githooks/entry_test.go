package githooks_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

func TestEntryIsLedgersNameInGitsConfig(t *testing.T) {
	for hook, want := range map[string]string{
		"pre-commit":       "hook.ledger-pre-commit",
		"pre-merge-commit": "hook.ledger-pre-merge-commit",
		"pre-push":         "hook.ledger-pre-push",
	} {
		if got := githooks.Entry(hook); got != want {
			t.Errorf("Entry(%s) = %q, want %q", hook, got, want)
		}
	}
}

func TestCommandIsAShellFunctionCalledLast(t *testing.T) {
	got := githooks.Command("/opt/homebrew/bin/ledger", "pre-push")

	want := `ledger_hook() { if [ -x '/opt/homebrew/bin/ledger' ]; then exec '/opt/homebrew/bin/ledger' hook pre-push "$@"; ` +
		`else printf '%s\n' "ledger: not installed at "'/opt/homebrew/bin/ledger'", so the record isn't checked" >&2; fi; }; ledger_hook`
	if got != want {
		t.Errorf("Command(/opt/homebrew/bin/ledger, pre-push) = %q\nwant %q", got, want)
	}
}

func TestEachEntryHandsGitsCallToTheLedgerAtItsPath(t *testing.T) {
	tests := []struct {
		hook  string
		stdin string
		want  string
	}{
		{"pre-commit", "", "hook pre-commit\n"},
		{"pre-merge-commit", "", "hook pre-merge-commit\n"},
		{"pre-push", pushLine, "hook pre-push origin https://example.com/x.git\n" + pushLine},
	}
	for _, tt := range tests {
		t.Run(tt.hook, func(t *testing.T) {
			got := runEntry(t, tt.hook, installed(t), tt.stdin, "0")

			if got.code != 0 || got.ran != tt.want {
				t.Errorf("%s ran ledger as %q and exited %d; want %q and 0", tt.hook, got.ran, got.code, tt.want)
			}
		})
	}
}

func TestAnEntryFailsAsLedgerHookDoes(t *testing.T) {
	for _, hook := range githooks.Names() {
		t.Run(hook, func(t *testing.T) {
			if got := runEntry(t, hook, installed(t), "", "3"); got.code != 3 {
				t.Errorf("%s with ledger hook exiting 3 exited %d, want 3", hook, got.code)
			}
		})
	}
}

func TestAnEntryWarnsAndPassesWhereItsLedgerIsGone(t *testing.T) {
	for _, hook := range githooks.Names() {
		t.Run(hook, func(t *testing.T) {
			gone := filepath.Join(t.TempDir(), "it's here", "ledger")

			got := runEntry(t, hook, gone, pushLine, "0")

			want := "ledger: not installed at " + gone + ", so the record isn't checked\n"
			if got.code != 0 || got.stderr != want {
				t.Errorf("%s with no ledger = %d, stderr %q; want 0 and %q", hook, got.code, got.stderr, want)
			}
		})
	}
}

// shellish are folders a ledger's path may pass through that mean
// something to the shell, each saying "injected" on stderr if it runs.
var shellish = []string{`say "hi"`, `$(echo injected >&2)`, "`echo injected >&2`", `${HOME}`}

func TestAnEntryCallsALedgerWhateverItsPathHolds(t *testing.T) {
	for _, folder := range shellish {
		t.Run(folder, func(t *testing.T) {
			ledger := filepath.Join(t.TempDir(), folder, "ledger")
			writeScript(t, ledger, fakeLedger)

			got := runEntry(t, "pre-commit", ledger, "", "0")

			if got.code != 0 || got.ran != "hook pre-commit\n" || got.stderr != "" {
				t.Errorf("pre-commit calling %s = %d, ran %q, stderr %q; want 0, hook pre-commit and nothing", ledger, got.code, got.ran, got.stderr)
			}
		})
	}
}

func TestAnEntryWarnsAndPassesWhateverTheGoneLedgersPathHolds(t *testing.T) {
	for _, folder := range shellish {
		t.Run(folder, func(t *testing.T) {
			gone := filepath.Join(t.TempDir(), folder, "ledger")

			got := runEntry(t, "pre-commit", gone, "", "0")

			want := "ledger: not installed at " + gone + ", so the record isn't checked\n"
			if got.code != 0 || got.stderr != want {
				t.Errorf("pre-commit calling %s, gone = %d, stderr %q; want 0 and %q", gone, got.code, got.stderr, want)
			}
		})
	}
}

func TestParseEntry(t *testing.T) {
	const binary = "/opt/homebrew/bin/ledger"
	tests := []struct {
		name    string
		hook    string
		event   string
		command string
		want    string
		wantOK  bool
	}{
		{"as Ledger writes it", "pre-commit", "pre-commit", githooks.Command(binary, "pre-commit"), binary, true},
		{"calling a ledger at another path", "pre-push", "pre-push", githooks.Command("/usr/local/bin/ledger", "pre-push"), "/usr/local/bin/ledger", true},
		{"calling a ledger at a path that needs quoting", "pre-push", "pre-push", githooks.Command("/Users/sam/it's here/ledger", "pre-push"), "/Users/sam/it's here/ledger", true},
		{"calling a ledger at a path the shell reads", "pre-push", "pre-push", githooks.Command(`/Users/sam/"$(x)"/ledger`, "pre-push"), `/Users/sam/"$(x)"/ledger`, true},
		{"for another event", "pre-commit", "pre-push", githooks.Command(binary, "pre-commit"), "", false},
		{"with no event", "pre-commit", "", githooks.Command(binary, "pre-commit"), "", false},
		{"running another hook", "pre-commit", "pre-commit", githooks.Command(binary, "pre-push"), "", false},
		{"out of date", "pre-commit", "pre-commit", "exec '" + binary + "' hook pre-commit", "", false},
		{"someone else's command", "pre-commit", "pre-commit", "npx lint-staged", "", false},
		{"with a command added", "pre-commit", "pre-commit", githooks.Command(binary, "pre-commit") + "; make lint", "", false},
		{"calling a binary not named ledger", "pre-commit", "pre-commit", githooks.Command("/opt/homebrew/bin/other", "pre-commit"), "", false},
		{"calling a ledger by a path that isn't whole", "pre-commit", "pre-commit", githooks.Command("bin/ledger", "pre-commit"), "", false},
		{"with an unclosed quote", "pre-commit", "pre-commit", "ledger_hook() { if [ -x '/opt/ledger", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := githooks.ParseEntry(tt.hook, tt.event, tt.command)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("ParseEntry(%s, %q, %q) = %q, %v; want %q, %v", tt.hook, tt.event, tt.command, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestReadEntry(t *testing.T) {
	key := githooks.Entry(githooks.PreCommit)
	ledger := installed(t)
	gone := filepath.Join(t.TempDir(), "ledger")
	tests := []struct {
		name       string
		held       map[string]string
		want       githooks.EntryState
		wantBinary string
	}{
		{"nothing under Ledger's name", map[string]string{githooks.Entry(githooks.PrePush) + ".event": "pre-push"}, githooks.EntryMissing, ""},
		{"Ledger's, calling a ledger that can run", map[string]string{key + ".event": "pre-commit", key + ".command": githooks.Command(ledger, "pre-commit")}, githooks.EntryCurrent, ledger},
		{"Ledger's, disabled", map[string]string{key + ".event": "pre-commit", key + ".command": githooks.Command(ledger, "pre-commit"), key + ".enabled": "false"}, githooks.EntryCurrent, ledger},
		{"Ledger's, calling a ledger that's gone", map[string]string{key + ".event": "pre-commit", key + ".command": githooks.Command(gone, "pre-commit")}, githooks.EntryLost, gone},
		{"a command with no event, as a write cut off between them leaves it", map[string]string{key + ".command": githooks.Command(ledger, "pre-commit")}, githooks.EntryStale, ""},
		{"an event with no command", map[string]string{key + ".event": "pre-commit"}, githooks.EntryStale, ""},
		{"someone else's command", map[string]string{key + ".event": "pre-commit", key + ".command": "npx lint-staged"}, githooks.EntryStale, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, binary := githooks.ReadEntry(githooks.PreCommit, tt.held)

			if got != tt.want || binary != tt.wantBinary {
				t.Errorf("ReadEntry(pre-commit, %q) = %v, %q; want %v, %q", tt.held, got, binary, tt.want, tt.wantBinary)
			}
		})
	}
}

func FuzzParseEntry(f *testing.F) {
	f.Add("pre-push", githooks.Command("/opt/homebrew/bin/ledger", "pre-push"))
	f.Add("pre-commit", githooks.Command("/Users/sam/it's here/ledger", "pre-commit"))
	f.Add("pre-commit", "ledger_hook() { if [ -x '")
	f.Fuzz(func(t *testing.T, hook, command string) {
		binary, ok := githooks.ParseEntry(hook, hook, command)
		if ok && githooks.Command(binary, hook) != command {
			t.Errorf("ParseEntry(%s, %q) = %q, true; but Command gives %q", hook, command, binary, githooks.Command(binary, hook))
		}
	})
}

// entryRun is what a run of one of Ledger's entries did.
type entryRun struct {
	ran    string // what the ledger was run with, then read
	stderr string
	code   int
}

// installed is the path to fakeLedger, at a path that needs quoting and
// isn't on the PATH.
func installed(t *testing.T) string {
	t.Helper()
	ledger := filepath.Join(t.TempDir(), "it's here", "ledger")
	writeScript(t, ledger, fakeLedger)
	return ledger
}

// runEntry runs Ledger's entry for the hook as git runs a config hook,
// through sh with git's arguments appended, calling the ledger at path,
// which, where it is fakeLedger, exits with exit.
func runEntry(t *testing.T, hook, ledger, stdin, exit string) entryRun {
	t.Helper()
	dir := t.TempDir()
	command := githooks.Command(ledger, hook)
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", command+` "$@"`, command, "origin", "https://example.com/x.git") // pre-push's remote and URL; the rest take none
	if hook != githooks.PrePush {
		cmd.Args = cmd.Args[:4]
	}
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LEDGER_RAN=" + filepath.Join(dir, "ran"), "LEDGER_EXIT=" + exit}
	cmd.Stdin = strings.NewReader(stdin)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	var run entryRun
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		run.code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", hook, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "ran"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	run.ran, run.stderr = string(data), errOut.String()
	return run
}

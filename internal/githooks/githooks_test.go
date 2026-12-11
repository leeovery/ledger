package githooks_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// fakeLedger is a ledger on the PATH that notes each command line it is
// run with, and fails one naming a commit that starts bad.
const fakeLedger = `#!/bin/sh
echo "$*" >> "$LEDGER_RAN"
case "$*" in
*--commit\ bad*) exit 1 ;;
esac
`

const (
	good    = "1111111111111111111111111111111111111111"
	bad     = "bad0000000000000000000000000000000000000"
	deleted = "0000000000000000000000000000000000000000"
)

func TestEachHookRunsTheCheckItIsFor(t *testing.T) {
	tests := []struct {
		hook  string
		stdin string
		want  []string
	}{
		{"pre-commit", "", []string{"check --staged"}},
		{"pre-merge-commit", "", []string{"check --staged"}},
		{
			"pre-push",
			"refs/heads/main " + good + " refs/heads/main " + deleted + "\n" +
				"refs/heads/gone " + deleted + " refs/heads/gone " + good + "\n" +
				"refs/heads/main " + good + " refs/heads/trunk " + bad + "\n",
			[]string{
				"check --commit " + good + " --remote origin --remote-ref refs/heads/main --remote-sha " + deleted,
				"check --commit " + good + " --remote origin --remote-ref refs/heads/trunk --remote-sha " + bad,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.hook, func(t *testing.T) {
			ran, code, _ := runHook(t, tt.hook, tt.stdin)

			if code != 0 || !slices.Equal(ran, tt.want) {
				t.Errorf("%s ran ledger %q and exited %d; want %q and 0", tt.hook, ran, code, tt.want)
			}
		})
	}
}

func TestPrePushChecksEveryTipAndNamesTheOneThatFails(t *testing.T) {
	stdin := "refs/heads/feature " + bad + " refs/heads/feature " + deleted + "\n" +
		"refs/heads/main " + good + " refs/heads/main " + deleted + "\n"

	ran, code, stderr := runHook(t, "pre-push", stdin)

	want := []string{
		"check --commit " + bad + " --remote origin --remote-ref refs/heads/feature --remote-sha " + deleted,
		"check --commit " + good + " --remote origin --remote-ref refs/heads/main --remote-sha " + deleted,
	}
	if code != 1 || !slices.Equal(ran, want) {
		t.Errorf("pre-push ran ledger %q and exited %d; want %q and 1", ran, code, want)
	}
	if wantErr := "pre-push: refs/heads/feature (" + bad + ") fails ledger check\n"; stderr != wantErr {
		t.Errorf("pre-push said %q, want %q", stderr, wantErr)
	}
}

func TestACommitHookFailsAsTheCheckDoes(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	writeScript(t, filepath.Join(bin, "ledger"), "#!/bin/sh\nexit 1\n")

	code, _ := run(t, dir, bin, "pre-commit", "")

	if code != 1 {
		t.Errorf("pre-commit with a failing check exited %d, want 1", code)
	}
}

func TestHooksAreEachNamedOnce(t *testing.T) {
	var names []string
	for _, h := range githooks.Hooks() {
		names = append(names, h.Name)
	}

	if want := []string{"pre-commit", "pre-merge-commit", "pre-push"}; !slices.Equal(names, want) {
		t.Errorf("Hooks() are %q, want %q", names, want)
	}
}

// runHook runs the hook with the fake ledger first on the PATH, giving what
// it ran ledger with, its exit code and what it said on stderr.
func runHook(t *testing.T, name, stdin string) (ran []string, code int, stderr string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	writeScript(t, filepath.Join(bin, "ledger"), fakeLedger)
	code, stderr = run(t, dir, bin, name, stdin)
	data, err := os.ReadFile(filepath.Join(dir, "ran"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		ran = append(ran, strings.TrimSuffix(line, "\n"))
	}
	return ran, code, stderr
}

// run writes the hook named name to dir and runs it as git runs a push's,
// with bin first on the PATH, giving its exit code and what it said on
// stderr.
func run(t *testing.T, dir, bin, name, stdin string) (int, string) {
	t.Helper()
	i := slices.IndexFunc(githooks.Hooks(), func(h githooks.Hook) bool { return h.Name == name })
	if i < 0 {
		t.Fatalf("no hook %s", name)
	}
	hook := filepath.Join(dir, name)
	writeScript(t, hook, githooks.Hooks()[i].Script)
	cmd := exec.CommandContext(t.Context(), hook, "origin", "https://example.com/x.git") // pre-push's remote and URL; the rest take none
	cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "LEDGER_RAN=" + filepath.Join(dir, "ran")}
	cmd.Stdin = strings.NewReader(stdin)
	var errOut strings.Builder
	cmd.Stderr = &errOut
	err := cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), errOut.String()
	}
	if err != nil {
		t.Fatalf("run %s: %v", name, err)
	}
	return 0, errOut.String()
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

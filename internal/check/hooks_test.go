package check

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
)

func TestHooksAreReportedInGithooksWords(t *testing.T) {
	const off = "git hooks are off, so nothing checks the record before a push: hook.ledger-pre-push isn't in git's config; run ledger init"
	tests := []struct {
		name  string
		hooks []string // Ledger's entries in git's config, by hook
		want  []Finding
	}{
		{name: "turned on", hooks: []string{"pre-commit", "pre-merge-commit", "pre-push"}},
		{name: "pre-push missing", hooks: []string{"pre-commit", "pre-merge-commit"}, want: []Finding{{Text: off}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, githookstest.Ledgers(passingLedger(t), tt.hooks...))
			writeClaudeSetup(t, root)

			got, err := Checker{}.hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

// A host, such as GitHub Actions, runs no git hooks, so a check there never
// reports them off.
func TestAHostedCheckReportsNoHooksOff(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New()
	writeClaudeSetup(t, root)

	got, err := Checker{Hosted: true}.hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

	if err != nil || len(got) != 0 || len(fake.Ran()) != 0 {
		t.Errorf("hooksReport() on a host = %+v, %v, ran %v; want nothing, git never asked", got, err, fake.Ran())
	}
}

func TestWhatIsMissingOfLedgersClaudeCodeSetupIsReportedInClaudesetupsWords(t *testing.T) {
	root := t.TempDir()
	fake := githookstest.On(gittest.New(), passingLedger(t))

	got, err := Checker{}.hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

	var want []Finding
	for _, text := range claudesetup.Read(root).Reports() {
		want = append(want, Finding{Text: text})
	}
	if err != nil || len(want) != 2 || !reflect.DeepEqual(got, want) {
		t.Errorf("hooksReport() with no Claude Code setup = %+v, %v; want %+v", got, err, want)
	}
}

// writeClaudeSetup writes Ledger's Claude Code setup at root, as init does.
func writeClaudeSetup(t *testing.T, root string) {
	t.Helper()
	settings, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, filepath.FromSlash(claudehooks.SettingsFile)), string(settings))
	writeFile(t, filepath.Join(root, claudesetup.File), claudesetup.Section)
}

// passingLedger is the path to a ledger that passes everything.
func passingLedger(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "ledger")
	writeFile(t, binary, "#!/bin/sh\nexit 0\n")
	return binary
}

// writeFile writes an executable file at path.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

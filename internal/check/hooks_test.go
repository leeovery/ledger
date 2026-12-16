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
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
)

func TestHooksAreReportedInGithooksWords(t *testing.T) {
	const off = "git hooks are off, so nothing checks the record before a push: hook.ledger-pre-push isn't in git's config; run ledger init"
	tests := []struct {
		name   string
		hooks  []string // Ledger's entries in git's config, by hook
		byHook bool     // the check is run by one of git's hooks
		want   []Finding
	}{
		{name: "turned on", hooks: []string{"pre-commit", "pre-merge-commit", "pre-push"}},
		{name: "pre-push missing", hooks: []string{"pre-commit", "pre-merge-commit"}, want: []Finding{{Text: off}}},
		{name: "pre-push missing, by a hook", hooks: []string{"pre-commit", "pre-merge-commit"}, byHook: true, want: []Finding{{Text: off}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, githookstest.Ledgers(passingLedger(t), tt.hooks...))
			writeClaudeSetup(t, root)

			got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root}, Checker{ByHook: tt.byHook}.hooksReports())

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport(byHook %v) = %+v, %v; want %+v", tt.byHook, got, err, tt.want)
			}
		})
	}
}

func TestWhatIsMissingOfLedgersClaudeCodeSetupIsReportedInClaudesetupsWords(t *testing.T) {
	root := t.TempDir()
	fake := githookstest.On(gittest.New(), passingLedger(t))

	got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root}, githooks.Status.Reports)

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
	if err := os.WriteFile(path, []byte(text), githooks.Perm); err != nil {
		t.Fatal(err)
	}
}

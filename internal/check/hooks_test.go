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
)

const (
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
)

func TestHooksAreReportedInGithooksWords(t *testing.T) {
	tests := []struct {
		name  string
		hooks []string // Ledger's hooks in git's own hooks folder, .git/hooks
		want  []Finding
	}{
		{name: "turned on", hooks: []string{"pre-commit", "pre-merge-commit", "pre-push"}},
		{
			name:  "pre-push missing",
			hooks: []string{"pre-commit", "pre-merge-commit"},
			want:  []Finding{{Text: "git hooks are off, so nothing checks the record before a push: .git/hooks/pre-push isn't there; run ledger init"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
			writeLedgersHooks(t, root, tt.hooks...)
			writeClaudeSetup(t, root)

			got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestWhatIsMissingOfLedgersClaudeCodeSetupIsReportedInClaudesetupsWords(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
	writeLedgersHooks(t, root, githooks.Names()...)

	got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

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

// writeLedgersHooks writes Ledger's hooks of the names into git's own hooks
// folder, .git/hooks at root, calling a ledger that passes everything.
func writeLedgersHooks(t *testing.T, root string, names ...string) {
	t.Helper()
	call := githooks.Call{Binary: filepath.Join(t.TempDir(), "ledger")}
	writeFile(t, call.Binary, "#!/bin/sh\nexit 0\n")
	for _, name := range names {
		writeFile(t, filepath.Join(root, ".git", "hooks", name), call.Script(name))
	}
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

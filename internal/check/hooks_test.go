package check

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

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

			got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root}, WorkingTree())

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestHooksReportByAHookLeavesOutWhatLedgerCantConfirm(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().Stdout(hooksPath, ".husky\n").Stdout(hooksDir, filepath.Join(root, ".husky")+"\n")
	repo := git.Repo{Runner: fake, Dir: root}

	byHook, err := hooksReport(t.Context(), repo, Index().ByHook())
	byCheck, checkErr := hooksReport(t.Context(), repo, Index())

	if err != nil || checkErr != nil || len(byHook) != 0 || len(byCheck) != 1 {
		t.Errorf("hooksReport() by a hook = %+v, %v, by check = %+v, %v; want none by the hook, one by check", byHook, err, byCheck, checkErr)
	}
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

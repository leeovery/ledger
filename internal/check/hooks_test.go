package check

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
)

func TestHooksAreReportedWhenNotTurnedOn(t *testing.T) {
	const fix = "git config core.hooksPath .githooks turns them on"
	unset := "git hooks aren't turned on: core.hooksPath is unset, so the hooks in .githooks/ never run; " + fix
	husky := "git hooks aren't turned on: core.hooksPath is .husky, not .githooks; " + fix
	tests := []struct {
		name  string
		set   string            // core.hooksPath, "" for unset
		hooks map[string]string // executable hooks, by their paths from the root
		want  []Finding
	}{
		{name: "turned on", set: ".githooks"},
		{name: "turned on by the folder's whole path", set: "ROOT/.githooks"},
		{name: "core.hooksPath unset", want: []Finding{{Text: unset}}},
		{name: "core.hooksPath set elsewhere", set: ".husky", want: []Finding{{Text: husky}}},
		{
			name: "husky's hooks calling ledger check", set: ".husky",
			hooks: map[string]string{".husky/pre-commit": "npx lint-staged\nledger check --staged\n", ".husky/pre-push": "ledger check --commit HEAD\n"},
		},
		{
			name:  "git's own hooks calling ledger check",
			hooks: map[string]string{".git/hooks/pre-commit": "ledger check --staged\n", ".git/hooks/pre-push": "ledger check --commit HEAD\n"},
		},
		{
			name: "husky's pre-commit alone calling ledger check", set: ".husky",
			hooks: map[string]string{".husky/pre-commit": "ledger check --staged\n", ".husky/pre-push": "npm test\n"},
			want:  []Finding{{Text: husky}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			fake := gittest.New()
			if tt.set == "" {
				fake.Exit(hooksPath, 1).Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n")
			} else {
				set := replaceRoot(tt.set, root)
				fake.Stdout(hooksPath, set+"\n").Stdout(hooksDir, filepath.Join(root, strings.TrimPrefix(set, root))+"\n")
			}
			for name, script := range tt.hooks {
				writeHook(t, filepath.Join(root, name), script)
			}

			got, err := hooksReport(t.Context(), git.Repo{Runner: fake, Dir: root})

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func replaceRoot(s, root string) string {
	if rest, ok := strings.CutPrefix(s, "ROOT/"); ok {
		return filepath.Join(root, rest)
	}
	return s
}

func writeHook(t *testing.T, path, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

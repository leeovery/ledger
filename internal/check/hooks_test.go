package check

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const hooksPath = "config --get core.hooksPath"

func TestHooksAreReportedWhenNotTurnedOn(t *testing.T) {
	root := t.TempDir()
	const fix = "git config core.hooksPath .githooks turns them on"
	tests := []struct {
		name string
		fake *gittest.Runner
		want []Finding
	}{
		{"turned on", gittest.New().Stdout(hooksPath, ".githooks\n"), nil},
		{"turned on by the folder's whole path", gittest.New().Stdout(hooksPath, filepath.Join(root, ".githooks")+"\n"), nil},
		{
			"core.hooksPath unset", gittest.New().Exit(hooksPath, 1),
			[]Finding{{Text: "git hooks aren't turned on: core.hooksPath is unset, so the hooks in .githooks/ never run; " + fix}},
		},
		{
			"core.hooksPath set elsewhere", gittest.New().Stdout(hooksPath, ".husky\n"),
			[]Finding{{Text: "git hooks aren't turned on: core.hooksPath is .husky, not .githooks; " + fix}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := hooksReport(t.Context(), git.Repo{Runner: tt.fake, Dir: root}, root)

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("hooksReport() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

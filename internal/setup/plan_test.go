package setup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// A repository holding .ledger.toml is set up, so an init that fails while
// putting files in place, before it, leaves one init can run on again.
func TestPlanPutsTheSettingsInPlaceLast(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Stdout(githookstest.Probe, "ledger-probe\n").
		Local(nil)
	proj, err := project.Locate(t.Context(), git.Repo{Runner: fake}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	p, err := planFor(t.Context(), proj.Git(fake), proj, record.Named[record.Person]{ID: "p4tq8n", Name: "Lee"}, binary{path: "/opt/homebrew/bin/ledger"})
	if err != nil {
		t.Fatalf("planFor() error = %v", err)
	}

	writes := p.writes()
	if last := writes[len(writes)-1].Path; last != filepath.Join(root, ".ledger.toml") {
		t.Errorf("planFor() puts %s in place last, want .ledger.toml", last)
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger.toml")); err == nil {
		t.Errorf("planFor() wrote .ledger.toml, want nothing written while planning")
	}
}

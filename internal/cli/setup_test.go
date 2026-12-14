package cli_test

import (
	"testing"

	"github.com/leeovery/ledger/internal/agent"
)

func TestSetupPrintsTheGuideOutsideAnyProject(t *testing.T) {
	l := newLedger(t)
	l.root = t.TempDir()

	code, stdout, stderr := l.run(t.Context(), "", "setup")

	if code != 0 || stdout != agent.Setup || stderr != "" {
		t.Errorf("ledger setup outside a project = %d, stdout %q, stderr %q; want 0, the guide, and nothing", code, stdout, stderr)
	}
	checkGolden(t, "setup", stdout)
}

func TestSetupPrintsTheGuideInAProjectSetUp(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "setup")

	if code != 0 || stdout != agent.Setup || stderr != "" {
		t.Errorf("ledger setup in a project = %d, stdout %q, stderr %q; want 0, the guide, and nothing", code, stdout, stderr)
	}
}

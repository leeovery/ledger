package cli_test

import (
	"bytes"
	"testing"

	"github.com/leeovery/ledger/internal/cli"
)

// The release's build checks the binary prints exactly this line, so its
// wording is the release's as much as Ledger's.
func TestVersionPrintsTheStampedVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	deps := cli.Deps{Version: "1.4.1", Out: &stdout, Err: &stderr}
	root := cli.NewRootCommand(deps)
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	code := cli.Execute(t.Context(), root, []string{"--version"}, deps)

	if code != 0 || stdout.String() != "ledger version 1.4.1\n" || stderr.Len() != 0 {
		t.Errorf("ledger --version = %d, stdout %q, stderr %q; want 0, stdout %q, no stderr", code, stdout.String(), stderr.String(), "ledger version 1.4.1\n")
	}
}

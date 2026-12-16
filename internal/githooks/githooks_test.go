package githooks_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// fakeLedger is a ledger on the PATH that notes the command line it is run
// with, then what it reads on stdin, and exits with $LEDGER_EXIT.
const fakeLedger = `#!/bin/sh
echo "$*" > "$LEDGER_RAN"
cat >> "$LEDGER_RAN"
exit "${LEDGER_EXIT:-0}"
`

const pushLine = "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main 0000000000000000000000000000000000000000\n"

func TestHooksAreEachNamedOnce(t *testing.T) {
	if want := []string{"pre-commit", "pre-merge-commit", "pre-push"}; !slices.Equal(githooks.Names(), want) {
		t.Errorf("Names() are %q, want %q", githooks.Names(), want)
	}
}

func writeScript(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

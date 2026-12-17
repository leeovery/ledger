//go:build integration

package gh_test

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/leeovery/ledger/internal/gh"
)

// The real gh, its config an empty folder of the test's own, is signed in
// to nothing: gh auth status exits 1, which SignedIn reads as signed out.
// It reaches no network, and no account of the person's.
func TestTheRealGhSignedInToNothingIsSignedOut(t *testing.T) {
	if _, err := exec.LookPath("gh"); err != nil {
		t.Skip("gh isn't installed here")
	}
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")

	err := gh.CLI{Runner: gh.Exec{}}.SignedIn(t.Context())

	if !errors.Is(err, gh.ErrSignedOut) {
		t.Errorf("SignedIn() with gh signed in to nothing = %v, want gh.ErrSignedOut", err)
	}
}

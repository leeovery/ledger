//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// frozenFlow is a flow whose record freezes .ledger/history/, holding
// notes.md there, committed and pushed through the hooks.
func frozenFlow(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	write(t, filepath.Join(f.root, ".ledger.toml"), frozenSettings)
	write(t, filepath.Join(f.root, ".ledger", "history", "notes.md"), "# Notes\n")
	f.decide("Keys at start", "the-ipad-key", "")
	f.commit("the record")
	f.git("push", "-q", "origin", "main")
	return f
}

const (
	frozenSettings = "format = 10\nfrozen = [\".ledger/history/\"]\n"
	thawed         = "format = 10\n"
)

// D6ujxa: a frozen file changes on purpose as the practice says: its path
// dropped from frozen in the commit that changes it, pushed, then put back
// in a commit of its own once the default branch holds that commit, each
// passing the hooks. Put back before the push, it is refused.
func TestAFrozenFileChangesOnPurposeAsThePracticeSays(t *testing.T) {
	t.Run("the path put back once the default branch holds the change", func(t *testing.T) {
		t.Parallel()
		f := frozenFlow(t)
		write(t, filepath.Join(f.root, ".ledger.toml"), thawed)
		write(t, filepath.Join(f.root, ".ledger", "history", "notes.md"), "# Notes\n\nMisfiled, now mended.\n")

		if out, err := f.gitMay("commit", "-q", "-am", "mend the notes, thawed"); err != nil {
			t.Fatalf("git commit of the change, its path dropped from frozen = %v, %q; want it through", err, out)
		}
		if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
			t.Fatalf("git push of the change = %v, %q; want it through", err, out)
		}
		write(t, filepath.Join(f.root, ".ledger.toml"), frozenSettings)
		if out, err := f.gitMay("commit", "-q", "-am", "freeze the history again"); err != nil {
			t.Fatalf("git commit putting the path back = %v, %q; want it through", err, out)
		}
		if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
			t.Errorf("git push putting the path back = %v, %q; want it through", err, out)
		}
	})
	t.Run("the path put back before the change is pushed", func(t *testing.T) {
		t.Parallel()
		f := frozenFlow(t)
		write(t, filepath.Join(f.root, ".ledger.toml"), thawed)
		write(t, filepath.Join(f.root, ".ledger", "history", "notes.md"), "# Notes\n\nMisfiled, now mended.\n")
		f.git("commit", "-q", "-am", "mend the notes, thawed")
		write(t, filepath.Join(f.root, ".ledger.toml"), frozenSettings)

		out, err := f.gitMay("commit", "-q", "-am", "freeze the history again")

		want := ".ledger/history/notes.md:2: changes what origin/main holds: a frozen file never changes once committed; put origin/main's text back"
		if err == nil || !strings.HasPrefix(out, want) {
			t.Errorf("git commit of the path put back before the change is pushed = %v, %q; want pre-commit to refuse it, "+
				"the default branch holding the notes as they were: %q", err, out, want)
		}
	})
}

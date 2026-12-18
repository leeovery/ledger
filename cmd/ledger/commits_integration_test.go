//go:build integration

package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withSpec is a flow holding the spec keys in a commit of its own, and the
// commit's full hash.
func withSpec(t *testing.T) (*flow, string) {
	t.Helper()
	f := newFlow(t)
	write(t, filepath.Join(f.root, ".ledger/specs/keys.md"), "# Keys\n")
	f.commit("the spec keys")
	return f, f.commitID("HEAD")
}

func TestAddStoresACommitGivenShortInFullAndShowGivesItShort(t *testing.T) {
	t.Parallel()
	f, signed := withSpec(t)

	id := f.decide("Lee signs off keys", "the-ipad-key", `,"specs":["keys"],"commits":["`+signed[:7]+`"]`)

	if log := f.read(logFile); !strings.Contains(log, `"commits":["`+signed+`"]`) {
		t.Errorf("the log reads %q, want the commit given short stored in full, %s", log, signed)
	}
	if shown := f.mustLedger("show", id); !strings.Contains(shown, "\ncommits: "+signed[:12]+"\n") {
		t.Errorf("ledger show %s = %q, want the commit by its first 12 characters", id, shown)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 || strings.Contains(stdout+stderr, "commits") {
		t.Errorf("ledger check = %d, stdout %q, stderr %q; want 0, saying nothing of the commit, which holds the spec", code, stdout, stderr)
	}
}

func TestAddRefusesACommitTheRepositoryDoesntHold(t *testing.T) {
	t.Parallel()
	f, _ := withSpec(t)

	code, stdout, stderr := f.ledger(`{"type":"decision","by":"Lee","said":"the-ipad-key","area":"a","title":"t","text":"x","commits":["c0ffee1"]}`, "add")

	want := "ledger: new entry: commits c0ffee1 names no commit this repository holds: give one by its hash, long enough to name only it\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger add naming a commit the repository lacks = %d, stdout %q, stderr %q; want 1, nothing, and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(f.root, logFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a refused add wrote the log: %v", err)
	}
}

func TestAddInAShallowCloneSaysACommitOlderThanItMayBeBeyondItsHistory(t *testing.T) {
	t.Parallel()
	f, signed := withSpec(t)
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.commit("code past the spec")
	clone := filepath.Join(t.TempDir(), "clone")
	f.git("clone", "-q", "--depth", "1", "file://"+f.root, clone)
	f.cd(clone)

	code, stdout, stderr := f.ledger(`{"type":"decision","by":"Lee","said":"the-ipad-key","area":"a","title":"t","text":"x","commits":["`+signed[:7]+`"]}`, "add")

	want := "ledger: new entry: commits " + signed[:7] + " names no commit this repository holds, but it is a shallow clone, " +
		"so the commit may be older than the history it fetched: git fetch --unshallow fetches the rest\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger add in a shallow clone of a commit older than it = %d, stdout %q, stderr %q; want 1, nothing, and %q", code, stdout, stderr, want)
	}
}

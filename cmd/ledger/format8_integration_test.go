//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// atFormat7 is a flow whose record is format 7, set up, committed and pushed
// past the hooks, which refuse a commit at an older format, as a Ledger
// writing format 7 committed it: its people file lists Lee alone, and no
// services.
func atFormat7(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	write(t, filepath.Join(f.root, ".ledger.toml"), "format = 7\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "format 7")
	f.git("push", "-q", "--no-verify", "origin", "main")
	return f
}

// olderAt7 is what a git hook says of the record at format 7, to this
// Ledger.
const olderAt7 = ".ledger.toml: the record is format 7, older than this Ledger, which writes format 9, so the commit is refused: " +
	"run ledger migrate now, do the steps it prints, and commit\n"

func TestAFormat7RecordMigratesToFormat8ThroughTheHooks(t *testing.T) {
	t.Parallel()
	f := atFormat7(t)
	at7 := f.commitID("HEAD")
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.git("add", "main.go")
	if out, err := f.gitMay("commit", "-q", "-m", "code"); err == nil || out != olderAt7 {
		t.Fatalf("git commit of code on a format 7 record = %v, %q; want the pre-commit check to refuse it, saying only to migrate: %q", err, out, olderAt7)
	}

	code, stdout, stderr := f.ledger("", "migrate")

	if want := "migrated the record from format 7 to format 9\n"; code != 0 || !strings.Contains(stdout, want) || stderr != "" {
		t.Fatalf("ledger migrate = %d, stdout %q, stderr %q; want 0, holding %q, and nothing", code, stdout, stderr, want)
	}
	if got, want := f.read(peopleFile), leeAlone+"\nservices = [\n]\n"; got != want {
		t.Errorf("%s once migrated reads %q, want %q", peopleFile, got, want)
	}
	if out, err := f.gitMay("commit", "-q", "-m", "migrate to format 8, and code"); err != nil || out != "" {
		t.Fatalf("git commit of the migration = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
		t.Fatalf("git push of the migration = %v, %q; want the pre-push check to pass, reading the format 7 commit behind it through the migrations", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check", "--commit", at7); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit of the format 7 commit = %d, stdout %q, stderr %q; want 0 and nothing, read through the migrations", code, stdout, stderr)
	}
}

// A branch cut at format 7 migrates itself: its people file meets main's
// line for line, and the two merge as one, beside a contact added on main.
func TestABranchMadeBeforeFormat8MigratesItselfAndMergesAsOne(t *testing.T) {
	t.Parallel()
	f := atFormat7(t)
	f.git("checkout", "-q", "-b", "feature")
	f.git("checkout", "-q", "main")
	f.mustLedger("migrate")
	f.commit("migrate to format 8")
	f.mustLedger("contact", "add", "counsel")
	f.commit("counsel")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "feature")

	f.mustLedger("migrate")
	f.commit("migrate to format 8")
	f.decide("Refunds by card", "the-ipad-key", "")
	f.commit("D1")
	f.git("checkout", "-q", "main")

	if out, err := f.gitMay("merge", "-q", "--no-edit", "--no-ff", "feature"); err != nil {
		t.Fatalf("git merge of the branch that migrated itself = %v, %q; want it merged with no conflict, the pre-merge-commit check passing", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push of the merge = %v, %q; want the pre-push check to pass", err, out)
	}
	if people := f.read(peopleFile); strings.Count(people, "services = [") != 1 || !strings.Contains(people, `name = "counsel"`) {
		t.Errorf("%s merged reads %q, want one list of services, and counsel", peopleFile, people)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check of the merge = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

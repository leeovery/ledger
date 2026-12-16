//go:build integration

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// storedPlain is what a check says of a file git stored with a plain line
// in a record kept encrypted.
const storedPlain = "stored plain in a record kept encrypted, as git ran without Ledger's filter: " +
	"run any ledger command, which sets the filter up, then git add --renormalize .ledger, and commit"

// withoutTheFilter is the machine with its global git config emptied, as one
// Ledger never set the filter up on, or one where filter.ledger was unset.
func withoutTheFilter(t *testing.T) {
	t.Helper()
	global := filepath.Join(t.TempDir(), "gitconfig")
	write(t, global, "")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
}

func TestAMachineWithoutTheFilterCantCommitAPlainLineToAnEncryptedRecord(t *testing.T) {
	f := encryptedAndPushed(t)
	withoutTheFilter(t)
	f.append(sessionFile, "A plain line.\n")
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "a plain line")

	want := sessionFile + ":1: " + storedPlain + "\n" // git stores the whole file plain
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("git commit of a plain line with no filter = %v, %q; want the pre-commit check to refuse it, %q", err, out, want)
	}
}

func TestAMachineWithoutTheFilterCantPushAPlainLineToAnEncryptedRecord(t *testing.T) {
	f := encryptedAndPushed(t)
	withoutTheFilter(t)
	f.append(sessionFile, "A plain line.\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", "a plain line")

	out, err := f.gitMay("push", "-q", "origin", "main")

	want := sessionFile + ":1: " + storedPlain + "\n" // git stores the whole file plain
	if err == nil || !strings.Contains(out, want) || !strings.Contains(out, "pre-push: pushing refs/heads/main") {
		t.Errorf("git push of a plain line with no filter = %v, %q; want the pre-push check to refuse it, %q", err, out, want)
	}
	if blob := f.git("cat-file", "blob", "origin/main:"+sessionFile); strings.Contains(blob, "A plain line.") {
		t.Errorf("the remote holds %s as %q, want the plain line never pushed", sessionFile, blob)
	}
}

func TestAKeylessCloneSaysTheRecordIsLockedReadsOnAndRefusesToAdd(t *testing.T) {
	f := encryptedAndPushed(t)
	clone := keylessClone(t, f)
	t.Chdir(clone)
	where := ".ledger/record.jsonl:1 is sealed with key " + logKey(t, clone, "HEAD") + ", which no key here opens"
	folder := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ledger", "keys")

	_, summary, _ := ledger(t, "", "agent")
	listCode, listed, listStderr := ledger(t, "", "list")
	addCode, _, addStderr := ledger(t, `{"type":"decision","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"second","text":"x"}`, "add")

	wantSummary := "# Where the record stands\n" +
		"the record is locked on this machine, so what follows is only what it can read: " + where + "\n" +
		"fix: ask someone who can read the record to give your key access; your keys are in " + folder +
		", where ledger key new makes one, and ledger key list prints its public key\n"
	if !strings.HasPrefix(summary, wantSummary) {
		t.Errorf("ledger agent in the keyless clone = %q; want it opening %q", summary, wantSummary)
	}
	if want := "ledger: the record is locked on this machine, so only what it can read is shown: " + where + "\n"; listCode != 0 || listed != "no entries match\n" || listStderr != want {
		t.Errorf("ledger list in the keyless clone = %d, stdout %q, stderr %q; want 0, no entries, and %q", listCode, listed, listStderr, want)
	}
	if want := "ledger: the record is locked on this machine, so ledger add can't write it: " + where + "\n"; addCode != 1 || !strings.HasPrefix(addStderr, want) {
		t.Errorf("ledger add in the keyless clone = %d, stderr %q; want 1, %q", addCode, addStderr, want)
	}
}

// TestAQuotedStoredLineNamingAKeyTheProjectNeverHadIsNamedWhereItIs quotes,
// in a session file, a line wholly in stored form under a key the project
// never had: it reads as a lock, and every locked message names its file and
// line, so it is found and mended by hand.
func TestAQuotedStoredLineNamingAKeyTheProjectNeverHadIsNamedWhereItIs(t *testing.T) {
	f := encryptedAndPushed(t)
	f.append(sessionFile, "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n")
	where := sessionFile + ":6 is sealed with key 0badc0de, which no key here opens"

	_, summary, _ := ledger(t, "", "agent")
	code, _, stderr := ledger(t, "", "list")

	if !strings.Contains(summary, where) {
		t.Errorf("ledger agent with a quoted stored line = %q; want it naming %q", summary, where)
	}
	if want := "ledger: the record is locked on this machine, so only what it can read is shown: " + where + "\n"; code != 0 || stderr != want {
		t.Errorf("ledger list with a quoted stored line = %d, stderr %q; want 0 and %q", code, stderr, want)
	}
}

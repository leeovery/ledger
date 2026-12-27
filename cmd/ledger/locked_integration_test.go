//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// keptEncrypted is why a file of a record kept encrypted holds a plain
// line, and the first step of its fix.
const keptEncrypted = "in a record kept encrypted, as git ran without Ledger's filter: " +
	"run any ledger command, which sets the filter up, then "

// storedPlain is what a check of the index says of a file git stored with a
// plain line in a record kept encrypted.
const storedPlain = "stored plain " + keptEncrypted + "git add --renormalize .ledger, and commit"

// renormalize stores each file of the record again, through the filter,
// into the commit being rewritten.
const renormalize = "git add --renormalize .ledger && git commit --amend --no-edit"

// withoutTheFilter is the machine with nothing of Ledger in its global git
// config, as one Ledger never set the filter up on, or one where
// filter.ledger was unset.
func (m *machine) withoutTheFilter() {
	m.t.Helper()
	global := filepath.Join(m.t.TempDir(), "gitconfig")
	write(m.t, global, noMaintenance)
	m.setenv("GIT_CONFIG_GLOBAL", global)
}

func TestAMachineWithoutTheFilterCantCommitAPlainLineToAnEncryptedRecord(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	f.withoutTheFilter()
	f.append(sessionFile, "A plain line.\n")
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "a plain line")

	want := sessionFile + ":1: " + storedPlain + "\n" // git stores the whole file plain
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("git commit of a plain line with no filter = %v, %q; want the pre-commit check to refuse it, %q", err, out, want)
	}
}

func TestAMachineWithoutTheFilterCantPushAPlainLineToAnEncryptedRecord(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	f.withoutTheFilter()
	f.append(sessionFile, "A plain line.\n")
	f.git("add", sessionFile)
	f.git("commit", "-q", "--no-verify", "-m", "a plain line")

	out, err := f.gitMay("push", "-q", "origin", "main", "main:refs/heads/copy")

	// git stores the whole file plain
	want := sessionFile + ":1: stored plain by commit " + f.commitID("HEAD") + ", " + keptEncrypted + "rewrite it: " + renormalize + "\n"
	if err == nil || strings.Count(out, want) != 1 || !strings.Contains(out, "to refs/heads/main fails") || !strings.Contains(out, "to refs/heads/copy fails") {
		t.Errorf("git push of a plain line with no filter, to two refs = %v, %q; want the pre-push check to refuse both, naming the line once: %q", err, out, want)
	}
	if blob := f.git("cat-file", "blob", "origin/main:"+sessionFile); strings.Contains(blob, "A plain line.") {
		t.Errorf("the remote holds %s as %q, want the plain line never pushed", sessionFile, blob)
	}
}

func TestAPushRefusesAPlainLineASealedCommitCoversAndItsFixRewritesIt(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	pushed := f.commitID("origin/main")
	held := f.getenv("GIT_CONFIG_GLOBAL")
	f.withoutTheFilter()
	f.append(sessionFile, "A plain line.\n")
	f.git("add", sessionFile)
	f.git("commit", "-q", "--no-verify", "-m", "a plain line")
	plain := f.commitID("HEAD")
	f.setenv("GIT_CONFIG_GLOBAL", held)
	f.append(sessionFile, "A sealed line.\n")
	f.git("add", sessionFile)
	f.git("commit", "-q", "-m", "a sealed line")

	out, err := f.gitMay("push", "-q", "origin", "main")

	rewrite := "git rebase -X renormalize --exec '" + renormalize + "' " + plain + "^ main"
	want := sessionFile + ":1: stored plain by commit " + plain + ", " + keptEncrypted + "rewrite it and the commits after it: " + rewrite + "\n"
	if err == nil || !strings.Contains(out, want) {
		t.Fatalf("git push of a plain line under a sealed one = %v, %q; want the pre-push check to refuse it, %q", err, out, want)
	}
	f.ledger("", "list")
	if out, err := f.command(f.root, "sh", "-c", rewrite).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", rewrite, err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push once the fix rewrote the plain line = %v, %q; want it to pass", err, out)
	}
	if got := f.read(sessionFile); !strings.HasSuffix(got, "A plain line.\nA sealed line.\n") {
		t.Errorf("%s once rewritten reads %q, want both lines plain on disk still", sessionFile, got)
	}
	sent := strings.Fields(f.git("rev-list", "origin/main", "^"+pushed))
	if len(sent) != 2 {
		t.Errorf("the push sent %d commits, want the plain one, rewritten, and the sealed one", len(sent))
	}
	for _, c := range sent {
		if blob := f.git("cat-file", "blob", c+":"+sessionFile); !everyLineStored(blob) {
			t.Errorf("the remote holds %s at %s as %q, want every line sealed", sessionFile, c, blob)
		}
	}
}

// everyLineStored reports whether each line of text is in stored form.
func everyLineStored(text string) bool {
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, "L1:") {
			return false
		}
	}
	return true
}

func TestAKeylessCloneSaysTheRecordIsLockedReadsOnAndRefusesToAdd(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	clone := keylessClone(t, f)
	f.cd(clone)
	where := ".ledger/record.jsonl:1 is sealed with key " + f.logKey(clone, "HEAD") + ", which no key here opens"
	folder := filepath.Join(f.getenv("XDG_CONFIG_HOME"), "ledger", "keys")

	_, summary, _ := f.ledger("", "agent")
	listCode, listed, listStderr := f.ledger("", "list")
	addCode, _, addStderr := f.ledger(`{"type":"decision","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"second","text":"x"}`, "add")

	wantSummary := "# Where the record stands\n" +
		"at the keyboard: Lee\n" +
		"the record is locked on this machine, so the summary leaves out what the record holds until it opens here: " + where + "\n" +
		"fix: .ledger/access/" + lee + ", your access file, is for a key on another machine: bring that key into your keys folder, " + folder +
		", which you make first with mkdir -m 700 -p " + folder + "; ledger key list on that machine names it\n"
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
	t.Parallel()
	f := encryptedAndPushed(t)
	f.append(sessionFile, "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n")
	where := sessionFile + ":6 is sealed with key 0badc0de, which no key here opens"

	_, summary, _ := f.ledger("", "agent")
	code, _, stderr := f.ledger("", "list")

	if !strings.Contains(summary, where) {
		t.Errorf("ledger agent with a quoted stored line = %q; want it naming %q", summary, where)
	}
	if want := "ledger: the record is locked on this machine, so only what it can read is shown: " + where + "\n"; code != 0 || stderr != want {
		t.Errorf("ledger list with a quoted stored line = %d, stderr %q; want 0 and %q", code, stderr, want)
	}
}

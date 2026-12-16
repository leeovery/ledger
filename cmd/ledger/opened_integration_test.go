//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// openedNotice is what any ledger command says, on stderr, of the files it
// checked out again, plain, a key here now opening them.
const openedNotice = "ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/record.jsonl, .ledger/sessions/2026-12-01.md\n"

func TestAKeyArrivingOpensTheRecordByItself(t *testing.T) {
	p := newPeople(t)
	clone := p.samsClone()
	p.giveSam()

	var code int
	var stderr string
	p.asSam(func() {
		gitAt(t, clone, "pull", "-q", "--ff-only")
		if got := read(t, filepath.Join(clone, logFile)); !allStored(got) {
			t.Fatalf("Sam's log after the pull alone reads %q, want it sealed still: git checks out no file that didn't change", got)
		}
		t.Chdir(clone)
		code, _, stderr = ledger(t, "", "list")
	})

	if code != 0 || stderr != openedNotice {
		t.Errorf("ledger list in Sam's clone, given access since = %d, stderr %q; want 0, saying %q", code, stderr, openedNotice)
	}
	for _, f := range []string{logFile, sessionFile} {
		if got, want := read(t, filepath.Join(clone, f)), p.read(f); got != want {
			t.Errorf("Sam's %s after the command reads %q, want it plain, %q", f, got, want)
		}
	}
	if status := gitAt(t, clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in Sam's clone after = %q, want nothing changed", status)
	}
	p.asSam(func() {
		if code, _, stderr := ledger(t, "", "list"); code != 0 || stderr != "" {
			t.Errorf("ledger list in Sam's clone again = %d, stderr %q; want 0 and nothing more checked out", code, stderr)
		}
	})
}

// TestACloneLeftSealedByABadLEDGER_KEYOpensAtTheNextSessionStartOnceItsMended
// opens it with the session start, as any ledger command does.
func TestACloneLeftSealedByABadLEDGER_KEYOpensAtTheNextSessionStartOnceItsMended(t *testing.T) {
	f := encryptedAndPushed(t)
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.commit("code")
	f.git("push", "-q", "origin", "main")
	t.Setenv("LEDGER_KEY", "garbage")
	clone := filepath.Join(t.TempDir(), "clone")

	_, stderr, err := gitMay(t, f.root, "clone", "-q", "-b", "main", f.remote, clone)

	if err != nil {
		t.Fatalf("git clone with a bad LEDGER_KEY: %v, stderr %q; want it to succeed", err, stderr)
	}
	if got := read(t, filepath.Join(clone, "main.go")); got != "package main\n" {
		t.Errorf("the clone's main.go reads %q, want it checked out", got)
	}
	if got := read(t, filepath.Join(clone, logFile)); !allStored(got) {
		t.Errorf("the clone's log reads %q, want its lines left sealed", got)
	}
	wantFix := "\nfix: set LEDGER_KEY to the whole of a key file ledger key new made, or unset it; then any ledger command checks them out again, opened\n"
	if strings.Count(stderr, "were left sealed") != 1 || !strings.Contains(stderr, "LEDGER_KEY isn't a key Ledger can use") || !strings.Contains(stderr, wantFix) {
		t.Errorf("git clone with a bad LEDGER_KEY said %q; want, once, the lines left sealed, why, and %q", stderr, wantFix)
	}

	f.setUp(clone)
	t.Chdir(clone)
	draft := filepath.Join(clone, ".ledger", "draft.md")
	write(t, draft, "a draft, not yet staged\n")
	if _, _, stderr := ledger(t, "", "list"); !strings.HasPrefix(stderr, "ledger: lines a checkout left sealed stay sealed: ") {
		t.Errorf("ledger list, LEDGER_KEY still bad, said %q; want why the lines stay sealed first", stderr)
	}
	t.Setenv("LEDGER_KEY", "")
	code, _, stderr := ledger(t, "", "hook", "session-start")

	if code != 0 || stderr != openedNotice {
		t.Errorf("ledger hook session-start, LEDGER_KEY mended = %d, stderr %q; want 0, saying %q", code, stderr, openedNotice)
	}
	if got, want := read(t, filepath.Join(clone, logFile)), f.read(logFile); got != want {
		t.Errorf("the clone's log after reads %q, want it plain, %q", got, want)
	}
	if status := gitAt(t, clone, "status", "--porcelain"); status != "?? .ledger/draft.md\n" {
		t.Errorf("git status in the clone after = %q, want only the draft, untracked", status)
	}
	if got := read(t, draft); got != "a draft, not yet staged\n" {
		t.Errorf("the draft reads %q after, want it left alone", got)
	}
}

func TestEncryptOffRefusesWhileTheRecordIsLocked(t *testing.T) {
	p := newPeople(t)
	clone := p.samsClone()

	var code int
	var stdout, stderr string
	p.asSam(func() {
		t.Chdir(clone)
		code, stdout, stderr = ledger(t, "", "encrypt", "off")
	})

	want := "ledger: the record is locked on this machine: no key here opens lines a checkout left sealed in .ledger/record.jsonl, .ledger/sessions/2026-12-01.md, " +
		"and turning encryption off would store them sealed\n" +
		"fix: ask someone who can read the record to give your key access; ledger key list prints its public key\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger encrypt off in Sam's clone, locked = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if status := gitAt(t, clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

func TestEncryptOffThenOnKeepsThePeople(t *testing.T) {
	p := newPeople(t)
	p.giveSam()
	p.turnEncryptionOff()
	p.commit("encryption off")

	stdout := mustLedger(t, "encrypt", "on")
	p.commit("encrypted again")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()

	if want := "locked it too for each key kept since encryption was last on: sam\n"; !strings.Contains(stdout, want) {
		t.Errorf("ledger encrypt on again = %q, want it to say %q", stdout, want)
	}
	if blob := p.git("cat-file", "blob", "HEAD:"+logFile); !allStored(blob) {
		t.Errorf("git stores the log as %q once encryption is on again, want every line sealed", blob)
	}
	for _, f := range []string{logFile, sessionFile} {
		if got, want := read(t, filepath.Join(clone, f)), p.read(f); got != want {
			t.Errorf("Sam's clone reads %s as %q once encryption is on again, want it plain, %q", f, got, want)
		}
	}
	if status := gitAt(t, clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in Sam's clone = %q, want nothing changed", status)
	}
}

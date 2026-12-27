//go:build integration

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/access"
)

// openedNotice is what any ledger command says, on stderr, of the files it
// checked out again, plain, a key here now opening them.
const openedNotice = "ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/record.jsonl, " + sessionFile + "\n"

// editRefusedFix is the fix line of an edit to file, which git stores, that
// the filter refuses while the record is locked, access being how access
// comes.
func editRefusedFix(file, access string) string {
	return "\nfix: copy your edits aside, then rm " + file + " && git checkout -- " + file + ", so git works here again, " +
		"and make them again once the record opens on this machine; " + access + "\n"
}

func TestAKeyArrivingOpensTheRecordByItself(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	clone := p.samsClone()
	p.giveSam()

	var code int
	var stderr string
	p.asSam(func() {
		p.gitAt(clone, "pull", "-q", "--ff-only")
		if got := read(t, filepath.Join(clone, logFile)); !allStored(got) {
			t.Fatalf("Sam's log after the pull alone reads %q, want it sealed still: git checks out no file that didn't change", got)
		}
		p.cd(clone)
		code, _, stderr = p.ledger("", "list")
	})

	if code != 0 || stderr != openedNotice {
		t.Errorf("ledger list in Sam's clone, given access since = %d, stderr %q; want 0, saying %q", code, stderr, openedNotice)
	}
	for _, f := range []string{logFile, sessionFile} {
		if got, want := read(t, filepath.Join(clone, f)), p.read(f); got != want {
			t.Errorf("Sam's %s after the command reads %q, want it plain, %q", f, got, want)
		}
	}
	if status := p.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in Sam's clone after = %q, want nothing changed", status)
	}
	p.asSam(func() {
		if code, _, stderr := p.ledger("", "list"); code != 0 || stderr != "" {
			t.Errorf("ledger list in Sam's clone again = %d, stderr %q; want 0 and nothing more checked out", code, stderr)
		}
	})
}

// TestACloneLeftSealedByABadLEDGER_KEYOpensAtTheNextSessionStartOnceItsMended
// opens it with the session start, as any ledger command does.
func TestACloneLeftSealedByABadLEDGER_KEYOpensAtTheNextSessionStartOnceItsMended(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	write(t, filepath.Join(f.root, "main.go"), "package main\n")
	f.commit("code")
	f.git("push", "-q", "origin", "main")
	f.setenv("LEDGER_KEY", "garbage")
	clone := filepath.Join(t.TempDir(), "clone")

	_, stderr, err := f.gitMayAt(f.root, "clone", "-q", "-b", "main", f.remote, clone)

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
	f.cd(clone)
	draft := filepath.Join(clone, ".ledger", "draft.md")
	write(t, draft, "a draft, not yet staged\n")
	if _, _, stderr := f.ledger("", "list"); !strings.HasPrefix(stderr, "ledger: lines a checkout left sealed stay sealed: ") {
		t.Errorf("ledger list, LEDGER_KEY still bad, said %q; want why the lines stay sealed first", stderr)
	}
	f.setenv("LEDGER_KEY", "")
	code, _, stderr := f.ledger("", "hook", "session-start")

	if code != 0 || stderr != openedNotice {
		t.Errorf("ledger hook session-start, LEDGER_KEY mended = %d, stderr %q; want 0, saying %q", code, stderr, openedNotice)
	}
	if got, want := read(t, filepath.Join(clone, logFile)), f.read(logFile); got != want {
		t.Errorf("the clone's log after reads %q, want it plain, %q", got, want)
	}
	if status := f.gitAt(clone, "status", "--porcelain"); status != "?? .ledger/draft.md\n" {
		t.Errorf("git status in the clone after = %q, want only the draft, untracked", status)
	}
	if got := read(t, draft); got != "a draft, not yet staged\n" {
		t.Errorf("the draft reads %q after, want it left alone", got)
	}
}

func TestEncryptOffRefusesWhileTheRecordIsLocked(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	clone := p.samsClone()

	var code int
	var stdout, stderr string
	p.asSam(func() {
		p.cd(clone)
		code, stdout, stderr = p.ledger("", "encrypt", "off")
	})

	want := "ledger: the record is locked on this machine: no key here opens lines a checkout left sealed in .ledger/record.jsonl, " + sessionFile + ", " +
		"and turning encryption off would store them sealed\n" +
		"fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger encrypt off in Sam's clone, locked = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if status := p.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

// TestEncryptOffThenOnKeepsThePeople commits what each stages as it is,
// through the hooks, with nothing staged by hand.
func TestEncryptOffThenOnKeepsThePeople(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	p.turnEncryptionOff()
	p.git("commit", "-q", "-m", "encryption off")

	stdout := p.mustLedger("encrypt", "on")
	p.git("commit", "-q", "-m", "encrypted again")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()

	if want := "locked it too for each key kept since encryption was last on: Sam\n"; !strings.Contains(stdout, want) {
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
	if status := p.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in Sam's clone = %q, want nothing changed", status)
	}
	if status := p.git("status", "--porcelain"); status != "" {
		t.Errorf("git status in Lee's repository = %q, want everything committed", status)
	}
}

// TestEncryptOnRefusesWhileTurningEncryptionOffIsntCommitted: turned on
// again first, the record would keep HEAD's ciphertext under the old
// project key, which the new access files don't lock, and a fresh clone
// would be locked for good.
func TestEncryptOnRefusesWhileTurningEncryptionOffIsntCommitted(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	f.turnEncryptionOff()
	staged := f.git("status", "--porcelain")

	code, stdout, stderr := f.ledger("", "encrypt", "on")

	want := "ledger: turning encryption off isn't committed: HEAD's .ledger.toml sets encrypt = true\n" +
		"fix: commit what ledger encrypt off staged, then ledger encrypt on; or put encryption back as it was: " +
		"git restore --source=HEAD --staged --worktree .ledger/.gitattributes .ledger/access .ledger.toml && git add --renormalize .ledger\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger encrypt on before the off is committed = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if status := f.git("status", "--porcelain"); status != staged {
		t.Errorf("git status after the refusal = %q, want it as the off left it, %q", status, staged)
	}
	if got := f.read(".ledger.toml"); !strings.Contains(got, "encrypt = false\n") {
		t.Errorf(".ledger.toml after the refusal reads %q, want encryption off still", got)
	}
}

func TestEncryptOffNamesWhatItCheckedOutThenAFileWithEditsOfItsOwnOnce(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	clone := p.samsClone()
	session := filepath.Join(clone, sessionFile)
	p.giveSam()

	// Sam pulls the access, then edits, before the key is on this machine:
	// from git 2.98, a pull over the edit is refused.
	p.setenv("XDG_CONFIG_HOME", t.TempDir())
	p.gitAt(clone, "pull", "-q", "--ff-only")
	write(t, session, read(t, session)+"a line Sam added while locked\n")
	var code int
	var stderr string
	p.asSam(func() {
		p.cd(clone)
		code, _, stderr = p.ledger("", "encrypt", "off")
	})

	// The log, left sealed beside it with no edit, is checked out again
	// first, and said so before the refusal.
	want := "ledger: checked out again, plain, as a key here now opens what a checkout left sealed: .ledger/record.jsonl\n" +
		"ledger: lines a checkout left sealed are still on disk in " + sessionFile + ", beside edits of your own, and turning encryption off would store them sealed\n" +
		"fix: copy your edits aside, then rm " + sessionFile + " && git checkout -- " + sessionFile + ", and make them again; then ledger encrypt off\n"
	if code != 1 || stderr != want {
		t.Errorf("ledger encrypt off in Sam's clone, the session file edited while sealed = %d, stderr %q; want 1 and, once, %q", code, stderr, want)
	}
}

// TestAnEditOfALockedFileIsRefusedWithTheStepsThatLetThePullBringTheAccess
// follows the fix line's own steps.
func TestAnEditOfALockedFileIsRefusedWithTheStepsThatLetThePullBringTheAccess(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	clone := p.samsClone()
	session := filepath.Join(clone, sessionFile)
	sealed := read(t, session)
	const edit = "a line of Sam's\n"
	p.giveSam()

	p.asSam(func() {
		write(t, session, sealed+edit)
		_, stderr, err := p.gitMayAt(clone, "add", sessionFile)
		want := "ledger: can't store " + sessionFile + ": the record is locked on this machine, so no plain line can be stored" +
			editRefusedFix(sessionFile, access.GetAccess)
		if err == nil || !strings.HasPrefix(stderr, want) {
			t.Fatalf("git add of an edit to the locked session file = %v, stderr %q; want it refused with %q", err, stderr, want)
		}

		if err := os.Remove(session); err != nil {
			t.Fatal(err)
		}
		p.gitAt(clone, "checkout", "--", sessionFile)
		if got := read(t, session); got != sealed {
			t.Errorf("the session file checked out again reads %q, want it sealed as before, %q", got, sealed)
		}
		if status := p.gitAt(clone, "status", "--porcelain"); status != "" {
			t.Errorf("git status after the steps = %q, want nothing changed", status)
		}
		p.gitAt(clone, "pull", "-q", "--ff-only")
		p.cd(clone)
		if code, _, stderr := p.ledger("", "list"); code != 0 || stderr != openedNotice {
			t.Fatalf("ledger list once the access is pulled = %d, stderr %q; want 0, saying %q", code, stderr, openedNotice)
		}

		write(t, session, read(t, session)+edit)
		if status := p.gitAt(clone, "status", "--porcelain"); status != " M "+sessionFile+"\n" {
			t.Errorf("git status, the edit made again = %q, want the session file alone changed", status)
		}
		p.gitAt(clone, "add", sessionFile)
	})

	if blob := p.gitAt(clone, "cat-file", "blob", ":"+sessionFile); !allStored(blob) || !strings.HasPrefix(blob, sealed) || blob == sealed {
		t.Errorf("git add stored the session file as %q, want the edit sealed after the lines git held, %q", blob, sealed)
	}
}

// TestAConflictOnALockedMachineIsRefusedSayingOnlyHowAccessComes: git
// checkout -- fails on an unmerged file, so removing it first would lose it.
func TestAConflictOnALockedMachineIsRefusedSayingOnlyHowAccessComes(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.git("checkout", "-q", "-b", "side")
	write(t, filepath.Join(p.root, nowFile), "the side's line\n")
	p.commit("side")
	p.git("push", "-q", "origin", "side")
	p.git("checkout", "-q", "main")
	write(t, filepath.Join(p.root, nowFile), "main's line\n")
	p.commit("main")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()

	p.asSam(func() {
		if _, _, err := p.gitMayAt(clone, "merge", "-q", "origin/side"); err == nil {
			t.Fatal("git merge of the side on Sam's machine succeeded, want a conflict")
		}
		if unmerged := p.gitAt(clone, "ls-files", "--unmerged", nowFile); unmerged == "" {
			t.Fatalf("%s after the merge is merged, want it in conflict", nowFile)
		}
		_, stderr, err := p.gitMayAt(clone, "add", nowFile)

		want := "ledger: can't store " + nowFile + ": the record is locked on this machine, so no plain line can be stored\n" +
			"fix: " + access.GetAccess + "\n"
		if err == nil || !strings.HasPrefix(stderr, want) {
			t.Errorf("git add of a conflict in %s on Sam's machine = %v, stderr %q; want it refused with only how access comes, %q", nowFile, err, stderr, want)
		}
	})
}

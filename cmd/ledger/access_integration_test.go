//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// pair is Lee's repository, Ledger's hooks on, its record holding D1 and
// a session file, encrypted for Lee's key and pushed. Lee and Sam each have
// a keys folder of their own, and the global git config is the test's own.
type pair struct {
	*flow
	lee, sam string // the folder XDG_CONFIG_HOME names for each, holding ledger/keys
	samKey   string // Sam's public key, as ledger key new printed it
}

func newPair(t *testing.T) *pair {
	t.Helper()
	p := &pair{flow: newFlow(t), lee: t.TempDir(), sam: t.TempDir()}
	p.setenv("XDG_CONFIG_HOME", p.sam)
	made := strings.Split(p.mustLedger("key", "new", "sam"), "\n")
	p.samKey = made[2]
	p.setenv("XDG_CONFIG_HOME", p.lee)
	p.mustLedger("key", "new", "lee")
	p.decide("first", "the-ipad-key", "")
	p.commit("D1")
	p.mustLedger("encrypt", "on")
	p.commit("encrypted")
	p.git("push", "-q", "origin", "main")
	return p
}

// samsClone is Sam's clone of what Lee pushed, made on Sam's machine, with
// Ledger's hooks.
func (p *pair) samsClone() string {
	p.t.Helper()
	clone := filepath.Join(p.t.TempDir(), "sam")
	p.asSam(func() { p.gitAt(p.root, "clone", "-q", "-b", "main", p.remote, clone) })
	p.setUp(clone)
	return clone
}

// asSam runs do on Sam's machine: with Sam's keys folder.
func (p *pair) asSam(do func()) {
	p.t.Helper()
	p.setenv("XDG_CONFIG_HOME", p.sam)
	defer p.setenv("XDG_CONFIG_HOME", p.lee)
	do()
}

// giveSam gives Sam's key access, commits it and pushes it.
func (p *pair) giveSam() {
	p.t.Helper()
	p.mustLedger("access", "add", "sam", p.samKey)
	p.commit("sam given access")
	p.git("push", "-q", "origin", "main")
}

// newestKey is the project key a change of access printed it made.
func newestKey(t *testing.T, stdout string) string {
	t.Helper()
	_, after, ok := strings.Cut(stdout, "made the project key ")
	key, _, _ := strings.Cut(after, ",")
	if !ok || len(key) != 8 {
		t.Fatalf("the change of access printed %q, want the project key it made", stdout)
	}
	return key
}

// lastLine is the last line of text.
func lastLine(text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return lines[len(lines)-1]
}

func TestSamGivenAccessOpensTheRecordAndARotationAfterAPull(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	stdout := p.mustLedger("access", "add", "sam", p.samKey)
	if want := "locked the ring for sam, in .ledger/access/sam, and staged it\nnext: commit .ledger/access/sam, and push it: once sam pulls it, their key opens the record\n"; stdout != want {
		t.Errorf("ledger access add sam = %q, want %q", stdout, want)
	}
	p.commit("sam given access")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()
	if got, want := read(t, filepath.Join(clone, logFile)), p.read(logFile); got != want {
		t.Fatalf("Sam's clone reads the log as %q, want it plain, %q", got, want)
	}

	key := newestKey(t, p.mustLedger("access", "rotate"))
	p.commit("rotated")
	if changed := p.git("show", "--name-only", "--format=", "HEAD"); changed != ".ledger/access/"+lee+"\n.ledger/access/sam\n" {
		t.Errorf("the rotation's commit changed %q, want the access files alone", changed)
	}
	p.decide("second", "the-ipad-key", "")
	p.commit("D2")
	p.git("push", "-q", "origin", "main")

	if blob := p.git("cat-file", "blob", "HEAD:"+logFile); !strings.HasPrefix(lastLine(blob), "L1:"+key+":") {
		t.Errorf("the line Lee added after the rotation is stored as %q, want it sealed with the new key, %s", lastLine(blob), key)
	}
	p.asSam(func() { p.gitAt(clone, "pull", "-q", "--ff-only") })
	if got, want := read(t, filepath.Join(clone, logFile)), p.read(logFile); got != want || !strings.Contains(got, `"title":"second"`) {
		t.Errorf("Sam's clone reads the log after the pull as %q, want it plain, %q", got, want)
	}
}

func TestSamRemovedCantOpenWhatsWrittenAfterAndStillOpensWhatCameBefore(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	clone := p.samsClone()

	stdout := p.mustLedger("access", "remove", "sam")
	key := newestKey(t, stdout)
	if !strings.HasPrefix(stdout, "removed .ledger/access/sam\nmade the project key "+key+", and locked the ring again for Lee\nstaged .ledger/access/\nnext: commit .ledger/access/;") {
		t.Errorf("ledger access remove sam = %q, want what it removed, the key it made, who it locked it for, and the commit left to make", stdout)
	}
	p.commit("sam's access taken away")
	p.decide("second", "the-ipad-key", "")
	p.commit("D2")
	p.git("push", "-q", "origin", "main")
	p.asSam(func() { p.gitAt(clone, "pull", "-q", "--ff-only") })

	log := read(t, filepath.Join(clone, logFile))
	if last := lastLine(log); !strings.HasPrefix(last, "L1:"+key+":") {
		t.Errorf("Sam's clone reads the line Lee added after taking Sam's access away as %q, want it sealed with %s", last, key)
	}
	if got, want := read(t, filepath.Join(clone, sessionFile)), p.read(sessionFile); got != want {
		t.Errorf("Sam's clone reads the session file, unchanged since before, as %q, want it plain, %q", got, want)
	}
}

func TestAccessListNamesEachFileAndItsPublicKey(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	write(t, filepath.Join(p.root, ".ledger", "access", "desk"), "recipient: "+p.samKey+"\n")
	_, leesKey, _ := strings.Cut(strings.TrimSuffix(p.mustLedger("key", "list"), "\n"), " ")

	code, stdout, stderr := p.ledger("", "access", "list")

	want := "desk " + p.samKey + " (its public key alone, locking no ring: a request for access, which only ledger access add NAME grants)\n" +
		"Lee " + leesKey + "\nsam " + p.samKey + "\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list = %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
	}
}

func TestTakingAwayTheLastAccessFileIsRefused(t *testing.T) {
	t.Parallel()
	p := newPair(t)

	code, stdout, stderr := p.ledger("", "access", "remove", "lee")

	want := "ledger: Lee's is the only access file, and taking it away would lock everyone out of the record\nfix: give another key access first, with ledger access add NAME KEY\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger access remove lee, the only one = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if status := p.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

func TestAChangeOfAccessOnALockedMachineIsRefused(t *testing.T) {
	t.Parallel()
	p := newPair(t)

	for _, args := range [][]string{{"access", "rotate"}, {"access", "add", "desk", p.samKey}, {"access", "remove", "lee"}} {
		var code int
		var stdout, stderr string
		p.asSam(func() { code, stdout, stderr = p.ledger("", args...) })

		want := "ledger: the record is locked on this machine: no key here opens an access file in .ledger/access\n" +
			"fix: ask someone who can read the record to give your key access; where this machine has no key, ledger key new makes one, and ledger key list prints its public key\n"
		if code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s with Sam's key alone = %d, stdout %q, stderr %q; want 1 and %q", strings.Join(args, " "), code, stdout, stderr, want)
		}
	}
	if status := p.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusals = %q, want nothing changed", status)
	}
}

// TestAStaleRingIsRefusedRatherThanLockedForEveryone: on one branch Lee
// rotates and writes a line under the new key; on main Lee gives Sam
// access with the ring before it. Once they merge, Sam's file locks the
// older ring, and Sam's rotation, which would lock it for Lee too and lose
// the newer key, is refused.
func TestAStaleRingIsRefusedRatherThanLockedForEveryone(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.git("switch", "-q", "-c", "rotated")
	key := newestKey(t, p.mustLedger("access", "rotate"))
	p.commit("rotated")
	p.decide("second", "the-ipad-key", "")
	p.commit("D2")
	p.git("switch", "-q", "main")
	p.mustLedger("access", "add", "sam", p.samKey)
	p.commit("sam given access")
	p.git("merge", "-q", "--no-edit", "rotated")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()

	var code int
	var stdout, stderr string
	p.asSam(func() {
		p.cd(clone)
		code, stdout, stderr = p.ledger("", "access", "rotate")
	})

	want := "ledger: the ring your key opens lacks the project keys " + key + ", which lines of the record are sealed with, so locking it again would lock everyone out of those lines\n" +
		"fix: ask someone whose access file holds " + key + " to make this change\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("Sam's ledger access rotate, Sam's ring lacking %s = %d, stdout %q, stderr %q; want 1 and %q", key, code, stdout, stderr, want)
	}
	if status := p.gitAt(clone, "status", "--porcelain", "--", ".ledger/access"); status != "" {
		t.Errorf("git status of .ledger/access in Sam's clone after the refusal = %q, want nothing changed", status)
	}
}

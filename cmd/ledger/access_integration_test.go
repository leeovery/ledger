//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/unlock"
)

// pair is Lee's repository, Ledger's hooks on, its people Lee and Sam, its
// record holding D1 and a session file, encrypted for Lee's key and pushed.
// Lee and Sam each have a keys folder of their own, and the global git
// config is the test's own.
type pair struct {
	*flow
	lee, sam string // the folder XDG_CONFIG_HOME names for each, holding ledger/keys
	samKey   string // Sam's public key, as ledger key new printed it
}

// samID is Sam's id, and leeAndSam lists Lee and Sam as the people of a
// pair.
const (
	samID     = "p8nbdy"
	leeAndSam = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n  { id = \"" + samID + "\", name = \"Sam\" },\n\n]\n"
)

func newPair(t *testing.T) *pair {
	t.Helper()
	p := &pair{flow: newFlow(t), lee: t.TempDir(), sam: t.TempDir()}
	write(t, filepath.Join(p.root, filepath.FromSlash(peopleFile)), leeAndSam)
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
	p.mustLedger("access", "add", "Sam", p.samKey)
	p.commit("Sam given access")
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
	stdout := p.mustLedger("access", "add", "Sam", p.samKey)
	if want := "locked the ring for Sam, in .ledger/access/" + samID + ", and staged it\nnext: commit .ledger/access/" + samID + ", and push it: once Sam pulls it, their key opens the record\n"; stdout != want {
		t.Errorf("ledger access add Sam KEY = %q, want %q", stdout, want)
	}
	p.commit("Sam given access")
	p.git("push", "-q", "origin", "main")
	clone := p.samsClone()
	if got, want := read(t, filepath.Join(clone, logFile)), p.read(logFile); got != want {
		t.Fatalf("Sam's clone reads the log as %q, want it plain, %q", got, want)
	}

	key := newestKey(t, p.mustLedger("access", "rotate"))
	p.commit("rotated")
	if changed := p.git("show", "--name-only", "--format=", "HEAD"); changed != ".ledger/access/"+lee+"\n.ledger/access/"+samID+"\n" {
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

	stdout := p.mustLedger("access", "remove", "Sam")
	key := newestKey(t, stdout)
	want := "removed .ledger/access/" + samID + ", Sam's access file\nmade the project key " + key + ", and locked the ring again for Lee\nstaged .ledger/access/\n" +
		"next: if Sam is leaving the project, mark them as having left with ledger leave Sam; then commit .ledger/people.toml and .ledger/access/, and push\n" +
		"new lines seal with " + key + " here at once, and on other machines once it reaches the default branch\n"
	if stdout != want {
		t.Errorf("ledger access remove Sam = %q, want %q: what it removed, the key it made, who it locked it for, and the commit and push left to make", stdout, want)
	}
	p.commit("Sam's access taken away")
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
	_, leesKey, _ := strings.Cut(strings.TrimSuffix(p.mustLedger("key", "list"), "\n"), " ")

	code, stdout, stderr := p.ledger("", "access", "list")

	if want := "Lee " + leesKey + "\nSam " + p.samKey + "\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list = %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
	}
}

func TestTakingAwayTheLastAccessFileIsRefusedThoughARequestIsBesideIt(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		asking bool // whether Sam has asked for access
	}{
		{"alone", false},
		{"Sam's request beside it", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			if tt.asking {
				write(t, filepath.Join(p.root, ".ledger", "access", samID+".request"), "recipient: "+p.samKey+"\n")
				p.commit("Sam asks")
			}

			code, stdout, stderr := p.ledger("", "access", "remove", "Lee")

			want := "ledger: Lee holds the only access file, and taking it away would lock everyone out of the record\n" +
				"fix: give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger access remove Lee, the only access file = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
			}
			if status := p.git("status", "--porcelain"); status != "" {
				t.Errorf("git status after the refusal = %q, want nothing changed", status)
			}
		})
	}
}

func TestAccessByKeyIsRefusedForSomeoneNotOneOfThePeople(t *testing.T) {
	t.Parallel()
	p := newPair(t)

	code, stdout, stderr := p.ledger("", "access", "add", "Pat", p.samKey)

	want := "ledger: Pat isn't one of the people, and access is given only to one of them\n" +
		"fix: Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger access add Pat KEY = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
	if status := p.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusal = %q, want nothing changed", status)
	}
}

func TestAChangeOfAccessOnALockedMachineIsRefused(t *testing.T) {
	t.Parallel()
	p := newPair(t)

	for _, args := range [][]string{{"access", "rotate"}, {"access", "add", "Sam", p.samKey}, {"access", "remove", "Lee"}} {
		var code int
		var stdout, stderr string
		p.asSam(func() { code, stdout, stderr = p.ledger("", args...) })

		want := "ledger: the record is locked on this machine: no key here opens an access file in .ledger/access\n" +
			"fix: ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder\n"
		if code != 1 || stdout != "" || stderr != want {
			t.Errorf("ledger %s with Sam's key alone = %d, stdout %q, stderr %q; want 1 and %q", strings.Join(args, " "), code, stdout, stderr, want)
		}
	}
	if status := p.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the refusals = %q, want nothing changed", status)
	}
}

// grantRebasedOntoRotate rotates on a branch and writes a line under the
// new key; on main gives Sam access with the ring before it, then rebases
// the grant onto the rotation, which no check catches, as branches whose
// access changed merge (D3vqfn), and pushes it. Sam's file then locks the
// older ring. It is the new key, and Sam's clone, Sam at its keyboard.
func (p *pair) grantRebasedOntoRotate() (key, clone string) {
	p.t.Helper()
	p.git("switch", "-q", "-c", "rotated")
	key = newestKey(p.t, p.mustLedger("access", "rotate"))
	p.commit("rotated")
	p.decide("second", "the-ipad-key", "")
	p.commit("D2")
	p.git("switch", "-q", "main")
	p.mustLedger("access", "add", "Sam", p.samKey)
	p.commit("Sam given access")
	p.git("rebase", "-q", "rotated")
	p.git("push", "-q", "origin", "main")
	clone = p.samsClone()
	p.gitAt(clone, "config", "ledger.person", samID)
	return key, clone
}

// TestAStaleRingIsRefusedRatherThanLockedForEveryone: Sam's rotation of a
// ring short of a key, which would lock it for Lee too and lose the newer
// key, is refused.
func TestAStaleRingIsRefusedRatherThanLockedForEveryone(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	key, clone := p.grantRebasedOntoRotate()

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

// TestARingShortOfAKeyAddedOnAnotherBranchSaysSoAndARotateMendsIt: Sam's
// access opens on Sam's machine, though the record doesn't, so the summary
// and ledger add say which key the ring lacks, and who mends it; Lee's
// rotate locks every key Lee holds for Sam, and the record opens.
func TestARingShortOfAKeyAddedOnAnotherBranchSaysSoAndARotateMendsIt(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	key, clone := p.grantRebasedOntoRotate()
	fix := "your access opens here, but lacks key " + key + ", added on another branch: someone with access runs ledger access rotate, " +
		"which locks every key they hold for you; once you pull that, the record opens here"

	var summary, addOut string
	p.asSam(func() {
		p.cd(clone)
		_, summary, _ = p.ledger("", "agent")
		_, _, addOut = p.ledger(`{"type":"finding","by":"Sam","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"t","text":"x"}`, "add")
	})
	if !strings.Contains(summary, "\nfix: "+fix+"\n") {
		t.Errorf("Sam's summary, Sam's ring lacking %s:\n%s\nwant it to hold fix: %q", key, summary, fix)
	}
	if !strings.HasSuffix(addOut, "\nfix: "+fix+"\n") {
		t.Errorf("Sam's ledger add, Sam's ring lacking %s = stderr %q; want the fix %q", key, addOut, fix)
	}

	p.cd(p.root)
	p.mustLedger("access", "rotate")
	p.commit("rotated for Sam")
	p.git("push", "-q", "origin", "main")
	var code int
	var stdout, stderr string
	p.asSam(func() {
		p.gitAt(clone, "pull", "-q", "--ff-only")
		p.cd(clone)
		code, stdout, stderr = p.ledger("", "list")
	})
	if code != 0 || !strings.Contains(stdout, "second") {
		t.Errorf("Sam's ledger list, a line sealed with %s, after Lee's rotate = %d, stdout %q, stderr %q; want it read", key, code, stdout, stderr)
	}
}

func TestTheHooksRefuseAFileInAccessNamedForNoOnePassingOverDotfiles(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	write(t, filepath.Join(p.root, ".ledger", "access", ".DS_Store"), "a file manager's\n")
	p.commit("a dotfile")
	write(t, filepath.Join(p.root, ".ledger", "access", "desk"), "recipient: "+p.samKey+"\n")
	p.git("add", "-A")

	out, err := p.gitMay("commit", "-q", "-m", "access by a key's name")

	want := ".ledger/access/desk: names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request; " +
		"take it out with git rm .ledger/access/desk, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them"
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("git commit of .ledger/access/desk = %v, %q; want the pre-commit hook to refuse it, saying %q", err, out, want)
	}
}

// TestAMergeLeavingNoAccessFileIsRefused: on one branch Lee takes Sam's
// access away, and on main Sam's alone is kept. Resolving the merge by
// taking every deletion leaves only a request, which no key opens.
func TestAMergeLeavingNoAccessFileIsRefused(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	p.git("switch", "-q", "-c", "a")
	p.mustLedger("access", "remove", "Sam")
	p.commit("Sam's access taken away")
	p.git("switch", "-q", "main")
	p.mustLedger("access", "remove", "Lee")
	p.commit("Lee's access taken away")
	if out, err := p.gitMay("merge", "-q", "--no-edit", "a"); err == nil {
		t.Fatalf("git merge a = %q, want the crossing removals in conflict", out)
	}
	p.git("rm", "-q", ".ledger/access/"+lee, ".ledger/access/"+samID)
	write(t, filepath.Join(p.root, ".ledger", "access", samID+".request"), "recipient: "+p.samKey+"\n")
	p.git("add", ".ledger/access")

	out, err := p.gitMay("commit", "-q", "--no-edit")

	want := ".ledger/access: holds no access file, and the record is encrypted, so no key would open what is sealed from now on, a request opening nothing; " +
		"where an access file is here but not staged, stage it with git add .ledger/access; otherwise bring one back from a commit that holds it, as git checkout COMMIT -- .ledger/access/ID does"
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("git commit of the merge leaving Sam's request alone = %v, %q; want the pre-commit hook to refuse it, saying %q", err, out, want)
	}
}

func TestTheKeyringOpensWithAccessFilesAloneNeverARequestADotfileOrAFolder(t *testing.T) {
	t.Parallel()
	for _, name := range []string{samID + ".request", ".hidden", "sub/" + samID} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t)
			clone := p.samsClone()
			cached, err := unlock.CacheIn(filepath.Join(p.root, ".git")).Read()
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(p.root, ".ledger", "access", filepath.FromSlash(name)), string(lockFor(t, cached.Opening(), p.samKey)))
			p.git("add", ".ledger/access")
			p.git("commit", "-q", "--no-verify", "-m", "a ring for Sam's key, in no access file")
			p.git("push", "-q", "--no-verify", "origin", "main")

			var code int
			var stderr string
			p.asSam(func() {
				p.gitAt(clone, "pull", "-q", "--ff-only")
				p.cd(clone)
				code, _, stderr = p.ledger("", "list")
			})

			if code != 0 || !strings.HasPrefix(stderr, "ledger: the record is locked on this machine") {
				t.Errorf("ledger list in Sam's clone, a ring for Sam's key in .ledger/access/%s = %d, stderr %q; want it locked still", name, code, stderr)
			}
			if got := read(t, filepath.Join(clone, logFile)); !allStored(got) {
				t.Errorf("Sam's log reads %q, want it sealed still", got)
			}
		})
	}
}

func TestTheHooksRefuseARequestHoldingARing(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	cached, err := unlock.CacheIn(filepath.Join(p.root, ".git")).Read()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(p.root, ".ledger", "access", samID+".request"), string(lockFor(t, cached.Opening(), p.samKey)))
	p.git("add", ".ledger/access")

	out, err := p.gitMay("commit", "-q", "-m", "a request holding a ring")

	want := ".ledger/access/" + samID + ".request: holds a ring, and a request holds only a public key, as nothing locks the ring for a request; " +
		"take it out with git rm .ledger/access/" + samID + ".request, then make a new project key with ledger access rotate"
	if err == nil || !strings.Contains(out, want) {
		t.Errorf("git commit of a request holding a ring = %v, %q; want the pre-commit hook to refuse it, saying %q", err, out, want)
	}
}

func TestRemoveSaysItTookOutTheRequestBesideTheAccessFile(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	write(t, filepath.Join(p.root, ".ledger", "access", samID+".request"), "recipient: "+p.samKey+"\n")
	p.git("add", ".ledger/access")
	p.commit("Sam asks again, on a branch, and it is merged")

	stdout := p.mustLedger("access", "remove", "Sam")

	want := "removed .ledger/access/" + samID + ", Sam's access file, and .ledger/access/" + samID + ".request, the request beside it, answered\n"
	if !strings.HasPrefix(stdout, want) {
		t.Errorf("ledger access remove Sam = %q, want it to open %q", stdout, want)
	}
}

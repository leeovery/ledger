//go:build integration

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// lockedNoticeFor is what a check says, on stderr, of a record locked on the
// machine at the log's first line, sealed with key.
func lockedNoticeFor(key string) string {
	return "ledger: the record is locked on this machine, so its content wasn't checked: " +
		".ledger/record.jsonl:1 is sealed with key " + key + ", which no key here opens\n"
}

// logKey is the id of the key that sealed the first line of the log as the
// commit rev in the repository at dir holds it.
func logKey(t *testing.T, dir, rev string) string {
	t.Helper()
	blob := gitAt(t, dir, "cat-file", "blob", rev+":"+logFile)
	id, _, ok := strings.Cut(strings.TrimPrefix(blob, "L1:"), ":")
	if !ok || !strings.HasPrefix(blob, "L1:") {
		t.Fatalf("the log at %s in %s reads %q, want it sealed", rev, dir, blob)
	}
	return id
}

// newEncryptedFlow is a flow whose record, D1 and a session file, was
// committed plain, then encrypted with ledger key new and ledger encrypt
// on, the keys folder and the global git config the test's own; the
// encryption not yet committed. Ledger's hooks are on throughout.
func newEncryptedFlow(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LEDGER_KEY", "")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	for _, args := range [][]string{{"key", "new", "lee"}, {"encrypt", "on"}} {
		if code, stdout, stderr := ledger(t, "", args...); code != 0 {
			t.Fatalf("ledger %s = %d, stdout %q, stderr %q", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	return f
}

// encryptedAndPushed is an encrypted flow whose encryption is committed
// and pushed.
func encryptedAndPushed(t *testing.T) *flow {
	t.Helper()
	f := newEncryptedFlow(t)
	f.commit("encrypted")
	f.git("push", "-q", "origin", "main")
	return f
}

func TestAnEncryptedRecordCommitsAndPushesThroughTheHooks(t *testing.T) {
	f := newEncryptedFlow(t)
	f.git("add", "-A")

	if out, err := f.gitMay("commit", "-q", "-m", "encrypted"); err != nil || out != "" {
		t.Fatalf("git commit of the record encrypted = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if blob := f.git("cat-file", "blob", "HEAD:"+logFile); !allStored(blob) {
		t.Errorf("git stores the log as %q, want every line sealed", blob)
	}
	f.decide("second", "the-ipad-key", "")
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "-m", "D2"); err != nil || out != "" {
		t.Errorf("git commit of a line added to the encrypted log = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	for _, args := range [][]string{{"check"}, {"check", "--commit", "HEAD"}} {
		if code, stdout, stderr := ledger(t, "", args...); code != 0 || stdout != "" || stderr != "" {
			t.Errorf("ledger %s on the encrypted record = %d, stdout %q, stderr %q; want 0 and nothing", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != "" {
		t.Errorf("git push of the encrypted record = %v, %q; want the pre-push check to pass, saying nothing", err, out)
	}
}

// turnEncryptionOff turns encryption off with ledger encrypt off, which
// stages it, in the working folder.
func (f *flow) turnEncryptionOff() string {
	f.t.Helper()
	return mustLedger(f.t, "encrypt", "off")
}

func TestTurningEncryptionOffStoresTheRecordPlainAndCommitsThroughTheHooks(t *testing.T) {
	f := encryptedAndPushed(t)
	stdout := f.turnEncryptionOff()

	out, err := f.gitMay("commit", "-q", "-m", "encryption off")

	want := "removed .ledger/.gitattributes, so git stores .ledger/ as it is on disk\n" +
		"cut each access file to its public key, kept for when encryption is turned on again: lee\n" +
		"set encrypt = false in .ledger.toml\n" +
		"staged .ledger/ again, plain, and .ledger.toml\n" +
		"next: commit .ledger.toml and .ledger/; the record's history keeps its ciphertext\n"
	if stdout != want {
		t.Errorf("ledger encrypt off = %q, want %q", stdout, want)
	}
	if err != nil || out != "" {
		t.Errorf("git commit of encryption turned off = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	for _, path := range []string{logFile, sessionFile} {
		if blob := f.git("cat-file", "blob", "HEAD:"+path); blob != f.read(path) || strings.Contains(blob, "L1:") {
			t.Errorf("git stores %s as %q once encryption is off, want it plain, as on disk", path, blob)
		}
	}
	if blob := f.git("cat-file", "blob", "HEAD:.ledger/access/lee"); !strings.HasPrefix(blob, "recipient: age1pq1") || strings.Count(blob, "\n") != 1 {
		t.Errorf("git stores access/lee as %q once encryption is off, want its recipient line alone", blob)
	}
	if tree := f.git("ls-tree", "-r", "--name-only", "HEAD", ".ledger"); strings.Contains(tree, ".gitattributes") {
		t.Errorf("HEAD holds %q once encryption is off, want no .ledger/.gitattributes", tree)
	}
	if blob := f.git("cat-file", "blob", "HEAD:.ledger.toml"); !strings.Contains(blob, "encrypt = false\n") {
		t.Errorf("git stores .ledger.toml as %q, want encrypt = false", blob)
	}
	if status := f.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the commit = %q, want nothing changed", status)
	}
}

func TestABranchWhoseDefaultBaseIsStillEncryptedKeepsItsRecordPlain(t *testing.T) {
	f := encryptedAndPushed(t)
	f.git("checkout", "-q", "-b", "plain")
	f.turnEncryptionOff()
	f.commit("encryption off")
	f.decide("second", "the-ipad-key", "")
	f.git("add", "-A")

	if out, err := f.gitMay("commit", "-q", "-m", "D2"); err != nil || out != "" {
		t.Errorf("git commit of D2, main still encrypted = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	want := "nothing to renumber: each of the branch's own entries takes the next free id already\n"
	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || stdout != want {
		t.Errorf("ledger renumber against main's encrypted log = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
	if out, err := f.gitMay("push", "-q", "origin", "plain"); err != nil || out != "" {
		t.Errorf("git push of the plain branch = %v, %q; want the pre-push check to pass, saying nothing", err, out)
	}
}

func TestTheHooksRefuseAnEncryptedSessionFileChangedBeforeItsEnd(t *testing.T) {
	f := encryptedAndPushed(t)
	write(t, filepath.Join(f.root, sessionFile), strings.Replace(f.read(sessionFile), "Talk.", "Talk, rewritten.", 1))

	out, err := f.gitMay("commit", "-q", "-am", "rewrite the talk")

	want := ".ledger/sessions/2026-12-01.md:5: changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back\n"
	if err == nil || !strings.Contains(out, want) || strings.Contains(out, "locked") {
		t.Errorf("git commit of a session file rewritten before its end = %v, %q; want the pre-commit check to refuse it, %q", err, out, want)
	}
}

func TestRenumberMovesABranchsEntriesOnAnEncryptedRecord(t *testing.T) {
	f := encryptedAndPushed(t)
	f.git("checkout", "-q", "-b", "feature")
	f.decide("the branch's", "the-ipad-key", "")
	branchLine := strings.TrimPrefix(f.read(logFile), mainLogAt(t, f))
	f.commit("the branch's D2")
	f.git("checkout", "-q", "main")
	f.decide("main's", "the-ipad-key", "")
	f.commit("main's D2")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "feature")
	_, _ = f.gitMay("rebase", "-q", "origin/main") // stops on the log's conflict, as it means to
	write(t, filepath.Join(f.root, logFile), mainLogAt(t, f)+branchLine)
	f.git("add", logFile)
	f.git("rebase", "--continue")

	code, stdout, stderr := ledger(t, "", "renumber")

	if code != 0 || stdout != "D2 is now D3\n.ledger/record.jsonl:3: rewritten: D2 is now D3\n" {
		t.Fatalf("ledger renumber on the encrypted record = %d, stdout %q, stderr %q; want the branch's D2 moved to D3", code, stdout, stderr)
	}
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "-m", "renumber"); err != nil || out != "" {
		t.Errorf("git commit of the renumbering = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
}

// TestAMergeGitCommitsOfAnEncryptedBranchIsCheckedWithTheKeysItBrings
// merges a feature branch that turned encryption on into a branch cut
// before it, the keys cache gone: main, the default branch, stays plain, so
// only the access files the merge brings, which the index holds, lock the
// key.
func TestAMergeGitCommitsOfAnEncryptedBranchIsCheckedWithTheKeysItBrings(t *testing.T) {
	f := newFlow(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("LEDGER_KEY", "")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("branch", "side")
	f.git("checkout", "-q", "-b", "secret")
	for _, args := range [][]string{{"key", "new", "lee"}, {"encrypt", "on"}} {
		if code, stdout, stderr := ledger(t, "", args...); code != 0 {
			t.Fatalf("ledger %s = %d, stdout %q, stderr %q", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	f.commit("encrypted")
	f.decide("second", "the-ipad-key", "")
	f.commit("D2")
	f.git("checkout", "-q", "side")
	write(t, filepath.Join(f.root, "README.md"), "# Read me\n")
	f.commit("a readme")
	if err := os.RemoveAll(filepath.Join(f.root, ".git", "ledger")); err != nil {
		t.Fatal(err)
	}

	out, err := f.gitMay("merge", "--no-ff", "-m", "merge secret", "secret")

	if err != nil || strings.Contains(out, "locked") {
		t.Errorf("git merge of the encrypted branch = %v, %q; want the pre-merge-commit check to read it and pass", err, out)
	}
	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit HEAD of the merge = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

// mainLogAt is the log as origin/main holds it, read plain through the
// filter.
func mainLogAt(t *testing.T, f *flow) string {
	t.Helper()
	return f.git("cat-file", "--filters", "origin/main:"+logFile)
}

// keylessClone is a clone of f's remote on a machine with no key, its
// record locked, with f's hooks: Ledger's.
func keylessClone(t *testing.T, f *flow) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clone := filepath.Join(t.TempDir(), "clone")
	gitAt(t, f.root, "clone", "-q", "-b", "main", f.remote, clone)
	f.setUp(clone)
	return clone
}

// setUp sets the clone of f's remote at clone up as f is: a git user, and
// Ledger's hooks, as f's run them.
func (f *flow) setUp(clone string) {
	f.t.Helper()
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		gitAt(f.t, clone, "config", kv[0], kv[1])
	}
	for _, name := range githooks.Names() {
		hook := filepath.Join(clone, ".git", "hooks", name)
		write(f.t, hook, f.read(filepath.Join(".git", "hooks", name)))
		if err := os.Chmod(hook, githooks.Perm); err != nil {
			f.t.Fatal(err)
		}
	}
}

func TestACloneWithNoKeyCommitsAndPushesBesideTheRecordSayingItsLocked(t *testing.T) {
	f := encryptedAndPushed(t)
	clone := keylessClone(t, f)
	t.Chdir(clone)
	write(t, filepath.Join(clone, "README.md"), "# Read me\n")
	gitAt(t, clone, "add", "README.md")
	lockedNotice := lockedNoticeFor(logKey(t, clone, "HEAD"))

	_, stderr, err := gitMay(t, clone, "commit", "-q", "-m", "a readme")

	if err != nil || stderr != lockedNotice {
		t.Errorf("git commit of a file beside the locked record = %v, stderr %q; want it through, saying %q", err, stderr, lockedNotice)
	}
	for _, args := range [][]string{{"check"}, {"check", "--commit", "HEAD"}} {
		if code, stdout, stderr := ledger(t, "", args...); code != 0 || stdout != "" || stderr != lockedNotice {
			t.Errorf("ledger %s of the locked record = %d, stdout %q, stderr %q; want 0, saying %q", strings.Join(args, " "), code, stdout, stderr, lockedNotice)
		}
	}
	gitAt(t, clone, "branch", "side")
	if _, stderr, err := gitMay(t, clone, "push", "-q", "origin", "main", "side"); err != nil || stderr != lockedNotice {
		t.Errorf("git push of two tips beside the locked record = %v, stderr %q; want it through, saying once %q", err, stderr, lockedNotice)
	}
	if code, _, stderr := ledger(t, "", "renumber"); code != 1 || !strings.HasPrefix(stderr, "ledger: the record is locked on this machine, so renumber can't read what git holds of it: .ledger/record.jsonl:1 is sealed with key ") {
		t.Errorf("ledger renumber of the locked record = %d, stderr %q; want it refused, as the record is locked", code, stderr)
	}
}

// TestACloneWithNoKeyMergesTheTurnOffOfEncryptionSayingItsLocked merges,
// into a commit from the encrypted time, a main that has since turned
// encryption off: the commit's record, sealed here, is locked, not compared
// as ciphertext with the plain record.
func TestACloneWithNoKeyMergesTheTurnOffOfEncryptionSayingItsLocked(t *testing.T) {
	f := encryptedAndPushed(t)
	clone := keylessClone(t, f)
	write(t, filepath.Join(clone, "README.md"), "# Read me\n")
	gitAt(t, clone, "add", "README.md")
	gitAt(t, clone, "commit", "-q", "-m", "a readme")
	f.turnEncryptionOff()
	f.commit("encryption off")
	f.git("push", "-q", "origin", "main")
	gitAt(t, clone, "fetch", "-q", "origin")
	lockedNotice := lockedNoticeFor(logKey(t, clone, "HEAD"))

	_, stderr, err := gitMay(t, clone, "merge", "-q", "--no-ff", "-m", "merge main", "origin/main")

	if err != nil || stderr != lockedNotice {
		t.Errorf("git merge of encryption turned off, with no key = %v, stderr %q; want it through, saying %q", err, stderr, lockedNotice)
	}
}

func TestACloneWithNoKeyStillCantCommitAPlainLineToTheRecord(t *testing.T) {
	f := encryptedAndPushed(t)
	clone := keylessClone(t, f)
	session := filepath.Join(clone, sessionFile)
	write(t, session, read(t, session)+"a plain line\n")

	_, stderr, err := gitMay(t, clone, "commit", "-q", "-am", "a plain line")

	if err == nil || !strings.Contains(stderr, "the record is locked on this machine, so no plain line can be stored") {
		t.Errorf("git commit of a plain line to the locked record = %v, stderr %q; want the filter to refuse it", err, stderr)
	}
}

// TestAPlainRecordsChecksReadNoKeysAndSayWhatTheyAlwaysSaid quotes a line in
// stored form in a plain record, which a check of an encrypted one would
// open, and puts a file in the keys folder that reading it would name.
func TestAPlainRecordsChecksReadNoKeysAndSayWhatTheyAlwaysSaid(t *testing.T) {
	f := newFlow(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	write(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ledger", "keys", "broken"), "not a key\n")
	f.append(sessionFile, "\nL1:7a7b2a85:qIwXanfbeLgLGyr23kxNW_23pLJu\n")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	write(t, filepath.Join(f.root, sessionFile), strings.Replace(f.read(sessionFile), "Talk.", "Talk, rewritten.", 1))
	f.git("add", "-A")

	code, stdout, stderr := ledger(t, "", "check", "--staged")

	want := ".ledger/sessions/2026-12-01.md:5: changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("ledger check --staged of a plain record = %d, stdout %q, stderr %q; want 1, %q, and no keys read", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(f.root, ".git", "ledger")); !os.IsNotExist(err) {
		t.Errorf("the keys cache folder after checks of a plain record: %v, want none", err)
	}
}

//go:build integration

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/unlock"
)

const keyNow = "# Now\n\n- one\n- two\n- three\n"

// encryptedWithNow is an encrypted flow, now.md among its record, committed
// and pushed, Ledger's hooks on throughout.
func encryptedWithNow(t *testing.T) *flow {
	t.Helper()
	f := newEncryptedFlow(t)
	write(t, filepath.Join(f.root, nowFile), keyNow)
	f.commit("encrypted")
	f.git("push", "-q", "origin", "main")
	return f
}

// changeKey adds a new project key to the ring the repository at root
// holds, as ledger access rotate does, rewriting lee's access file on the
// branch checked out and committing it, and gives the key. Once on the
// default branch, it seals new lines (D102, D108).
func changeKey(t *testing.T, root string) crypt.Key {
	t.Helper()
	cached, err := unlock.CacheIn(filepath.Join(root, ".git")).Read()
	if err != nil {
		t.Fatal(err)
	}
	key, err := crypt.NewKey(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ring, err := cached.Opening().Add(key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".ledger", "access", "lee"), string(lockFor(t, ring, leesRecipient(t))))
	gitAt(t, root, "add", ".ledger/access")
	gitAt(t, root, "commit", "-q", "-m", "a new project key")
	return key
}

// storedLines are the lines git stores of the file at path in rev.
func storedLines(t *testing.T, root, rev, path string) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(gitAt(t, root, "cat-file", "blob", rev+":"+path), "\n"), "\n")
}

// touchRecord dates every file of the record at root an hour on, so git
// must read each again to tell whether it changed.
func touchRecord(t *testing.T, root string) {
	t.Helper()
	later := time.Now().Add(time.Hour)
	err := filepath.WalkDir(filepath.Join(root, ".ledger"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.Chtimes(p, later, later)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// replaceLine is the text with the line from replaced by to.
func replaceLine(t *testing.T, path, from, to string) {
	t.Helper()
	text := read(t, path)
	if !strings.Contains(text, from+"\n") {
		t.Fatalf("%s holds no line %q", path, from)
	}
	write(t, path, strings.Replace(text, from+"\n", to+"\n", 1))
}

func TestAfterAKeyChangeTouchingTheRecordChangesNothingGitSees(t *testing.T) {
	f := encryptedWithNow(t)
	changeKey(t, f.root)
	touchRecord(t, f.root)

	status := gitAt(t, f.root, "status", "--porcelain")

	if status != "" {
		t.Errorf("git status after a key change and every file touched = %q, want nothing changed", status)
	}
}

func TestAfterAKeyChangeRenormalizingTheRecordStagesNothing(t *testing.T) {
	f := encryptedWithNow(t)
	changeKey(t, f.root)

	gitAt(t, f.root, "add", "--renormalize", ".ledger")

	if staged := gitAt(t, f.root, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("git add --renormalize after a key change staged %q, want nothing", staged)
	}
}

func TestAfterAKeyChangeAnEditedLineAloneIsSealedAgainUnderTheNewKey(t *testing.T) {
	f := encryptedWithNow(t)
	key := changeKey(t, f.root)
	before := storedLines(t, f.root, "HEAD", nowFile)

	replaceLine(t, filepath.Join(f.root, nowFile), "- two", "- two, edited")
	f.commit("an edit")

	after := storedLines(t, f.root, "HEAD", nowFile)
	if len(after) != len(before) || !strings.HasPrefix(after[3], "L1:"+string(key.ID())+":") {
		t.Fatalf("git stores %s as %q after an edit of line 4, want line 4 sealed with the new key, %s", nowFile, after, key.ID())
	}
	for i := range before {
		if i != 3 && after[i] != before[i] {
			t.Errorf("git stores line %d of %s as %q after an edit of line 4, want it as it was, %q", i+1, nowFile, after[i], before[i])
		}
	}
}

// branchAcrossAKeyChange is an encrypted flow with a branch, feature, cut
// before a key change on main: feature edits the first point of now.md,
// and main, after the key change, the last. Main is checked out, and every
// file of the record touched, so git reads each again as it goes.
func branchAcrossAKeyChange(t *testing.T) *flow {
	t.Helper()
	f := encryptedWithNow(t)
	f.git("checkout", "-q", "-b", "feature")
	replaceLine(t, filepath.Join(f.root, nowFile), "- one", "- one, on feature")
	f.commit("feature's edit")
	f.git("checkout", "-q", "main")
	changeKey(t, f.root)
	replaceLine(t, filepath.Join(f.root, nowFile), "- three", "- three, on main")
	f.commit("main's edit")
	touchRecord(t, f.root)
	return f
}

// fromEither checks that each line git stores of now.md at HEAD is one of
// those main or feature stored: none was sealed again.
func fromEither(t *testing.T, root string, main, feature []string) {
	t.Helper()
	for i, line := range storedLines(t, root, "HEAD", nowFile) {
		if !slices.Contains(main, line) && !slices.Contains(feature, line) {
			t.Errorf("git stores line %d of %s as %q, want main's or feature's ciphertext, never one sealed again", i+1, nowFile, line)
		}
	}
	if got, want := read(t, filepath.Join(root, nowFile)), "# Now\n\n- one, on feature\n- two\n- three, on main\n"; got != want {
		t.Errorf("%s reads %q, want %q", nowFile, got, want)
	}
	if status := gitAt(t, root, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want nothing changed", status)
	}
}

func TestARebaseAcrossAKeyChangeKeepsEachLinesCiphertext(t *testing.T) {
	f := branchAcrossAKeyChange(t)
	main, feature := storedLines(t, f.root, "main", nowFile), storedLines(t, f.root, "feature", nowFile)
	f.git("checkout", "-q", "feature")
	touchRecord(t, f.root)

	f.git("rebase", "-q", "main")

	fromEither(t, f.root, main, feature)
	if changed := gitAt(t, f.root, "diff", "--name-only", "main", "HEAD"); changed != nowFile+"\n" {
		t.Errorf("the rebased branch differs from main in %q, want in %s alone", changed, nowFile)
	}
}

func TestACherryPickAcrossAKeyChangeKeepsEachLinesCiphertext(t *testing.T) {
	f := branchAcrossAKeyChange(t)
	main, feature := storedLines(t, f.root, "main", nowFile), storedLines(t, f.root, "feature", nowFile)

	f.git("cherry-pick", "feature")

	fromEither(t, f.root, main, feature)
	if changed := gitAt(t, f.root, "diff", "--name-only", "HEAD~", "HEAD"); changed != nowFile+"\n" {
		t.Errorf("the picked commit changes %q, want %s alone", changed, nowFile)
	}
}

// TestACherryPickOfALineUnderAKeyOnlyAnotherBranchHoldsChecksOutPlain: a
// key made on side seals a line there; main picks that commit alone, the
// keys cache gone. Git names no commit for the pick, and neither the index
// nor HEAD locks the key; side's tip does.
func TestACherryPickOfALineUnderAKeyOnlyAnotherBranchHoldsChecksOutPlain(t *testing.T) {
	f := encryptedWithNow(t)
	f.git("checkout", "-q", "-b", "side")
	key := changeKey(t, f.root)
	sides, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unlock.CacheIn(filepath.Join(f.root, ".git")).Add(t.Context(), unlock.MadeHere(sides)); err != nil {
		t.Fatal(err)
	}
	f.append(nowFile, "- four, on side\n")
	f.commit("side's line")
	if last := storedLines(t, f.root, "HEAD", nowFile)[5]; !strings.HasPrefix(last, "L1:"+string(key.ID())+":") {
		t.Fatalf("side stores its line as %q, want it sealed with side's key, %s", last, key.ID())
	}
	f.git("checkout", "-q", "main")
	if err := os.RemoveAll(filepath.Join(f.root, ".git", "ledger")); err != nil {
		t.Fatal(err)
	}

	f.git("cherry-pick", "side")

	if got := read(t, filepath.Join(f.root, nowFile)); got != keyNow+"- four, on side\n" {
		t.Errorf("%s after the pick reads %q, want it plain, the picked line opened", nowFile, got)
	}
	if status := gitAt(t, f.root, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the pick = %q, want nothing changed", status)
	}
}

// TestAPastedStoredLineReadsBackAsTypedInAFreshClone pastes into now.md a
// line as git stores it in the session file.
func TestAPastedStoredLineReadsBackAsTypedInAFreshClone(t *testing.T) {
	f := encryptedWithNow(t)
	pasted := storedLines(t, f.root, "HEAD", sessionFile)[0]
	f.append(nowFile, pasted+"\n")
	f.commit("a pasted line")
	f.git("push", "-q", "origin", "main")
	clone := filepath.Join(t.TempDir(), "clone")

	gitAt(t, f.root, "clone", "-q", "-b", "main", f.remote, clone)

	if got := read(t, filepath.Join(clone, nowFile)); got != keyNow+pasted+"\n" {
		t.Errorf("the clone's %s reads %q, want the pasted line as it was typed, %q", nowFile, got, keyNow+pasted+"\n")
	}
}

// TestAPastedStoredLineLeavesTheRecordOpenToItsChecks: the pasted line
// reads back as a line in stored form, under a key the machine holds; it is
// text, and the record isn't locked.
func TestAPastedStoredLineLeavesTheRecordOpenToItsChecks(t *testing.T) {
	f := encryptedWithNow(t)
	f.append(nowFile, storedLines(t, f.root, "HEAD", sessionFile)[0]+"\n")
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "a pasted line")

	if err != nil || out != "" {
		t.Errorf("git commit of a pasted stored line = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0 and nothing, the record open", code, stdout, stderr)
	}
}

func TestRenormalizing400FilesOf40LinesAfterAKeyChangeTakesUnderASecond(t *testing.T) {
	shipped := shippedLedger(t)
	e := newEncrypted(t)
	e.git("config", "--global", "filter.ledger.process", "'"+shipped+"' filter")
	for f := range 400 {
		var text strings.Builder
		for l := range 40 {
			fmt.Fprintf(&text, "File %d, line %d: a decision talked through, then written down as D%d.\n", f, l, f*40+l)
		}
		write(t, filepath.Join(e.root, ".ledger", "many", fmt.Sprintf("%03d.md", f)), text.String())
	}
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "many")
	changeKey(t, e.root)
	touchRecord(t, e.root)

	start := time.Now()
	e.git("add", "--renormalize", ".ledger")
	took := time.Since(start)

	if took >= time.Second {
		t.Errorf("git add --renormalize of 400 files of 40 lines took %v, want under a second", took)
	}
	if status := e.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after renormalizing = %q, want nothing changed", status)
	}
}

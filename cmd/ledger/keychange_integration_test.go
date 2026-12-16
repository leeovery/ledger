//go:build integration

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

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
func (m *machine) changeKey(root string) crypt.Key {
	m.t.Helper()
	key, err := crypt.NewKey(time.Now())
	if err != nil {
		m.t.Fatal(err)
	}
	m.addKey(root, key)
	return key
}

// addKey adds key to the ring the repository at root holds, rewriting
// lee's access file on the branch checked out, and commits that alone.
func (m *machine) addKey(root string, key crypt.Key) {
	m.t.Helper()
	cached, err := unlock.CacheIn(filepath.Join(root, ".git")).Read()
	if err != nil {
		m.t.Fatal(err)
	}
	ring, err := cached.Opening().Add(key)
	if err != nil {
		m.t.Fatal(err)
	}
	write(m.t, filepath.Join(root, ".ledger", "access", "lee"), string(lockFor(m.t, ring, m.leesRecipient())))
	m.gitAt(root, "add", ".ledger/access")
	m.gitAt(root, "commit", "-q", "-m", "a new project key")
}

// storedLines are the lines git stores of the file at path in rev.
func (m *machine) storedLines(root, rev, path string) []string {
	m.t.Helper()
	return strings.Split(strings.TrimSuffix(m.gitAt(root, "cat-file", "blob", rev+":"+path), "\n"), "\n")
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
	t.Parallel()
	f := encryptedWithNow(t)
	f.changeKey(f.root)
	touchRecord(t, f.root)

	status := f.gitAt(f.root, "status", "--porcelain")

	if status != "" {
		t.Errorf("git status after a key change and every file touched = %q, want nothing changed", status)
	}
}

func TestAfterAKeyChangeRenormalizingTheRecordStagesNothing(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	f.changeKey(f.root)

	f.gitAt(f.root, "add", "--renormalize", ".ledger")

	if staged := f.gitAt(f.root, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("git add --renormalize after a key change staged %q, want nothing", staged)
	}
}

func TestAfterAKeyChangeAnEditedLineAloneIsSealedAgainUnderTheNewKey(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	key := f.changeKey(f.root)
	before := f.storedLines(f.root, "HEAD", nowFile)

	replaceLine(t, filepath.Join(f.root, nowFile), "- two", "- two, edited")
	f.commit("an edit")

	after := f.storedLines(f.root, "HEAD", nowFile)
	if len(after) != len(before) || !strings.HasPrefix(after[3], "L1:"+string(key.ID())+":") {
		t.Fatalf("git stores %s as %q after an edit of line 4, want line 4 sealed with the new key, %s", nowFile, after, key.ID())
	}
	for i := range before {
		if i != 3 && after[i] != before[i] {
			t.Errorf("git stores line %d of %s as %q after an edit of line 4, want it as it was, %q", i+1, nowFile, after[i], before[i])
		}
	}
}

// TestAfterAKeyChangeALineAddedOrTakenOutAboveRepeatedLinesLeavesTheirCiphertext
// is now.md with a blank line sealed under each key: one added or taken out
// above them changes that line alone of what git stores.
func TestAfterAKeyChangeALineAddedOrTakenOutAboveRepeatedLinesLeavesTheirCiphertext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		edit  func(text string) string
		want  func(before []string) []string
		added int // the line added, sealed anew, -1 for none
	}{
		{
			"a blank line added at the top",
			func(text string) string { return "\n" + text },
			func(before []string) []string { return append([]string{""}, before...) },
			0,
		},
		{
			"the first blank line taken out",
			func(text string) string { return strings.Replace(text, "# Now\n\n", "# Now\n", 1) },
			func(before []string) []string { return slices.Delete(slices.Clone(before), 1, 2) },
			-1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := encryptedWithNow(t)
			f.changeKey(f.root)
			f.append(nowFile, "\n- four\n")
			f.commit("a point under the new key")
			before := f.storedLines(f.root, "HEAD", nowFile)
			if before[1] == before[6] {
				t.Fatalf("git stores the blank lines of %s as one ciphertext, %q, want one under each key", nowFile, before[1])
			}
			path := filepath.Join(f.root, nowFile)
			write(t, path, tt.edit(read(t, path)))

			f.commit("an edit above them")

			after, want := f.storedLines(f.root, "HEAD", nowFile), tt.want(before)
			if len(after) != len(want) {
				t.Fatalf("git stores %s as %q, want %d lines", nowFile, after, len(want))
			}
			for i := range want {
				if i != tt.added && after[i] != want[i] {
					t.Errorf("git stores line %d of %s as %q, want it as it was, %q", i+1, nowFile, after[i], want[i])
				}
			}
		})
	}
}

func TestAPlainMvAfterAKeyChangeKeepsEachLinesCiphertextAndGitSeesARename(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	spec, built := ".ledger/specs/spec.md", ".ledger/specs/built/spec.md"
	write(t, filepath.Join(f.root, spec), "# A spec\n\n- what it builds\n- and how\n- and why\n")
	f.commit("a spec")
	f.changeKey(f.root)
	before := f.storedLines(f.root, "HEAD", spec)
	if err := os.MkdirAll(filepath.Join(f.root, filepath.Dir(built)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.root, spec), filepath.Join(f.root, built)); err != nil {
		t.Fatal(err)
	}

	f.commit("the spec is built")

	if after := f.storedLines(f.root, "HEAD", built); !slices.Equal(after, before) {
		t.Errorf("git stores the moved spec as %q, want each line as it was, %q", after, before)
	}
	if got, want := f.gitAt(f.root, "show", "-M", "--name-status", "--format=", "HEAD"), "R100\t"+spec+"\t"+built+"\n"; got != want {
		t.Errorf("git show -M of the move = %q, want %q", got, want)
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
	f.changeKey(f.root)
	replaceLine(t, filepath.Join(f.root, nowFile), "- three", "- three, on main")
	f.commit("main's edit")
	touchRecord(t, f.root)
	return f
}

// fromEither checks that each line git stores of now.md at HEAD is one of
// those main or feature stored: none was sealed again.
func (m *machine) fromEither(root string, main, feature []string) {
	t := m.t
	t.Helper()
	for i, line := range m.storedLines(root, "HEAD", nowFile) {
		if !slices.Contains(main, line) && !slices.Contains(feature, line) {
			t.Errorf("git stores line %d of %s as %q, want main's or feature's ciphertext, never one sealed again", i+1, nowFile, line)
		}
	}
	if got, want := read(t, filepath.Join(root, nowFile)), "# Now\n\n- one, on feature\n- two\n- three, on main\n"; got != want {
		t.Errorf("%s reads %q, want %q", nowFile, got, want)
	}
	if status := m.gitAt(root, "status", "--porcelain"); status != "" {
		t.Errorf("git status = %q, want nothing changed", status)
	}
}

func TestARebaseAcrossAKeyChangeKeepsEachLinesCiphertext(t *testing.T) {
	t.Parallel()
	f := branchAcrossAKeyChange(t)
	main, feature := f.storedLines(f.root, "main", nowFile), f.storedLines(f.root, "feature", nowFile)
	f.git("checkout", "-q", "feature")
	touchRecord(t, f.root)

	f.git("rebase", "-q", "main")

	f.fromEither(f.root, main, feature)
	if changed := f.gitAt(f.root, "diff", "--name-only", "main", "HEAD"); changed != nowFile+"\n" {
		t.Errorf("the rebased branch differs from main in %q, want in %s alone", changed, nowFile)
	}
}

func TestACherryPickAcrossAKeyChangeKeepsEachLinesCiphertext(t *testing.T) {
	t.Parallel()
	f := branchAcrossAKeyChange(t)
	main, feature := f.storedLines(f.root, "main", nowFile), f.storedLines(f.root, "feature", nowFile)

	f.git("cherry-pick", "feature")

	f.fromEither(f.root, main, feature)
	if changed := f.gitAt(f.root, "diff", "--name-only", "HEAD~", "HEAD"); changed != nowFile+"\n" {
		t.Errorf("the picked commit changes %q, want %s alone", changed, nowFile)
	}
}

// TestACherryPickOfALineUnderAKeyOnlyAnotherBranchHoldsChecksOutPlain: a
// key made on side seals a line there; main picks that commit alone, the
// keys cache gone. Git names no commit for the pick, and neither the index
// nor HEAD locks the key; side's tip does.
func TestACherryPickOfALineUnderAKeyOnlyAnotherBranchHoldsChecksOutPlain(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	f.git("checkout", "-q", "-b", "side")
	key := f.changeKey(f.root)
	sides, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unlock.CacheIn(filepath.Join(f.root, ".git")).Add(t.Context(), unlock.MadeHere(sides)); err != nil {
		t.Fatal(err)
	}
	f.append(nowFile, "- four, on side\n")
	f.commit("side's line")
	if last := f.storedLines(f.root, "HEAD", nowFile)[5]; !strings.HasPrefix(last, "L1:"+string(key.ID())+":") {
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
	if status := f.gitAt(f.root, "status", "--porcelain"); status != "" {
		t.Errorf("git status after the pick = %q, want nothing changed", status)
	}
}

// TestAPastedStoredLineReadsBackAsTypedInAFreshClone pastes into now.md a
// line as git stores it in the session file.
func TestAPastedStoredLineReadsBackAsTypedInAFreshClone(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	pasted := f.storedLines(f.root, "HEAD", sessionFile)[0]
	f.append(nowFile, pasted+"\n")
	f.commit("a pasted line")
	f.git("push", "-q", "origin", "main")
	clone := filepath.Join(t.TempDir(), "clone")

	f.gitAt(f.root, "clone", "-q", "-b", "main", f.remote, clone)

	if got := read(t, filepath.Join(clone, nowFile)); got != keyNow+pasted+"\n" {
		t.Errorf("the clone's %s reads %q, want the pasted line as it was typed, %q", nowFile, got, keyNow+pasted+"\n")
	}
}

// TestAPastedStoredLineLeavesTheRecordOpenToItsChecks: the pasted line
// reads back as a line in stored form, under a key the machine holds; it is
// text, and the record isn't locked.
func TestAPastedStoredLineLeavesTheRecordOpenToItsChecks(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	f.append(nowFile, f.storedLines(f.root, "HEAD", sessionFile)[0]+"\n")
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "a pasted line")

	if err != nil || out != "" {
		t.Errorf("git commit of a pasted stored line = %v, %q; want the pre-commit check to pass, saying nothing", err, out)
	}
	if code, stdout, stderr := f.ledger("", "check", "--commit", "HEAD"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0 and nothing, the record open", code, stdout, stderr)
	}
}

// TestAPastedStoredLineAndTheLineItSealsTypedLaterEachReadBackAsTyped
// pastes into now.md the session file's stored line for "secret", then
// types "secret" below it, which seals to that same stored line: the
// pasted line keeps the ciphertext it was stored with, and reads back as
// it was pasted.
func TestAPastedStoredLineAndTheLineItSealsTypedLaterEachReadBackAsTyped(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	f.append(sessionFile, "secret\n")
	f.commit("a secret")
	session := f.storedLines(f.root, "HEAD", sessionFile)
	pasted := session[len(session)-1]
	f.append(nowFile, pasted+"\n")
	f.commit("a pasted line")
	f.append(nowFile, "secret\n")
	f.commit("the line it seals, typed")
	stored := f.storedLines(f.root, "HEAD", nowFile)
	if stored[len(stored)-1] != pasted {
		t.Fatalf("git stores the typed line as %q, want it sealed to the pasted line, %q", stored[len(stored)-1], pasted)
	}
	touchRecord(t, f.root)

	status := f.gitAt(f.root, "status", "--porcelain")

	if status != "" {
		t.Errorf("git status once every file is touched = %q, want nothing changed", status)
	}
	f.git("push", "-q", "origin", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	f.gitAt(f.root, "clone", "-q", "-b", "main", f.remote, clone)
	if got, want := read(t, filepath.Join(clone, nowFile)), keyNow+pasted+"\nsecret\n"; got != want {
		t.Errorf("the clone's %s reads %q, want %q, as it was pasted and typed", nowFile, got, want)
	}
}

// TestLinesLeftSealedAtCheckoutStayThoughTheirTextIsTypedAboveThem is a
// teammate's lines under a key lee's machine lacks, left sealed on disk;
// lee types the same text above them, and then the key arrives.
func TestLinesLeftSealedAtCheckoutStayThoughTheirTextIsTypedAboveThem(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	key, err := crypt.NewKey(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	theirs := sealedWith(t, key, "\nfoo\n")
	f.append(nowFile, theirs)
	f.commit("a teammate's lines")
	write(t, filepath.Join(f.root, nowFile), keyNow+"\nfoo\n"+theirs)
	f.addKey(f.root, key)

	f.commit("lee's lines, typed above them")

	stored := f.storedLines(f.root, "HEAD", nowFile)
	if got := strings.Join(stored[len(stored)-2:], "\n") + "\n"; got != theirs {
		t.Errorf("git stores the teammate's lines as %q, want them as they were, %q", got, theirs)
	}
	f.git("push", "-q", "origin", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	f.gitAt(f.root, "clone", "-q", "-b", "main", f.remote, clone)
	if got, want := read(t, filepath.Join(clone, nowFile)), keyNow+"\nfoo\n\nfoo\n"; got != want {
		t.Errorf("the clone's %s reads %q, want %q", nowFile, got, want)
	}
}

// TestACopyOfTheFilesOwnStoredLineStaysAsItIsWhateverIsStaged pastes into
// now.md its own first line as git stores it: it stays as it is, whether
// the index holds what HEAD does or more.
func TestACopyOfTheFilesOwnStoredLineStaysAsItIsWhateverIsStaged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		stage string // a line staged before the paste, "" for none
	}{
		{"the index as HEAD", ""},
		{"the index ahead of HEAD", "- four\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := encryptedWithNow(t)
			if tt.stage != "" {
				f.append(nowFile, tt.stage)
				f.git("add", nowFile)
			}
			own := f.storedLines(f.root, "HEAD", nowFile)[0]
			f.append(nowFile, own+"\n")

			f.git("add", nowFile)

			staged := f.storedLines(f.root, "", nowFile)
			if last := staged[len(staged)-1]; last != own {
				t.Errorf("git stores the copy of %s's own first line as %q, want it as it is, %q", nowFile, last, own)
			}
		})
	}
}

// TestABrokenAccessFileOnABranchStopsNoGitCommand is a record holding a
// line under a key no branch holds, as one quoted from another project, so
// each git command looks for its key at every branch tip; and a branch
// whose access file is garbage locked to lee's key.
func TestABrokenAccessFileOnABranchStopsNoGitCommand(t *testing.T) {
	t.Parallel()
	f := encryptedWithNow(t)
	quoted := sealedElsewhere(t, "from another project\n")
	f.append(nowFile, quoted)
	f.commit("a quoted line")
	f.git("checkout", "-q", "-b", "broken")
	write(t, filepath.Join(f.root, ".ledger", "access", "lee"), lockedGarbage(t, f.leesRecipient()))
	f.git("add", ".ledger/access")
	f.git("commit", "-q", "--no-verify", "-m", "a broken access file")
	f.git("checkout", "-q", "main")
	before := f.storedLines(f.root, "HEAD", nowFile)
	f.append(nowFile, "- four\n")

	added, addErr := f.gitMay("add", "-A")
	committed, commitErr := f.gitMay("commit", "-q", "-m", "a line past the broken branch")

	if addErr != nil || commitErr != nil {
		t.Fatalf("git add, then commit, past a broken branch = %v, %v; want both done\n%s%s", addErr, commitErr, added, committed)
	}
	if n := strings.Count(added, "a branch whose access files can't be opened"); n != 1 {
		t.Errorf("git add past a broken branch said %q, want the branch warned of once", added)
	}
	after := f.storedLines(f.root, "HEAD", nowFile)
	if len(after) != len(before)+1 || !slices.Equal(after[:len(before)], before) {
		t.Errorf("git stores %s as %q, want each line as it was, %q, and one more", nowFile, after, before)
	}
}

// sealedElsewhere is text sealed under a key made for it alone, as a line
// quoted from another project's record.
func sealedElsewhere(t *testing.T, text string) string {
	t.Helper()
	key, err := crypt.NewKey(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return sealedWith(t, key, text)
}

// sealedWith is text sealed under key.
func sealedWith(t *testing.T, key crypt.Key, text string) string {
	t.Helper()
	ring, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatal(err)
	}
	return string(stored)
}

// lockedGarbage is the text of an access file for recipient whose locked
// ring, once opened, isn't a ring.
func lockedGarbage(t *testing.T, recipient string) string {
	t.Helper()
	to, err := age.ParseHybridRecipient(recipient)
	if err != nil {
		t.Fatal(err)
	}
	var locked bytes.Buffer
	armored := armor.NewWriter(&locked)
	w, err := age.Encrypt(armored, to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("not a ring")); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), armored.Close()); err != nil {
		t.Fatal(err)
	}
	return "recipient: " + recipient + "\n" + locked.String()
}

// TestRenormalizing400FilesOf40LinesAfterAKeyChangeTakesUnderASecond runs
// alone, as it times the filter: the parallel tests start only once it has
// finished.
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
	e.changeKey(e.root)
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

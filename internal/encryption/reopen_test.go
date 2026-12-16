package encryption_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/filelock"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	nowPath = ".ledger/now.md"
	// checkOutNow checks now.md out of the index.
	checkOutNow = "checkout -- :(top,literal).ledger/now.md"
)

// checkingOut is git as w fakes it, where each checkout that succeeds
// writes each file it names afresh from the index, opened with ring, as
// the filter would.
type checkingOut struct {
	w    *world
	ring crypt.Ring
}

func (c checkingOut) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	res, err := c.w.git.Run(ctx, cmd)
	if err != nil || len(cmd.Args) == 0 || cmd.Args[0] != "checkout" {
		return res, err
	}
	_, named, _ := strings.Cut(strings.Join(cmd.Args, " "), " -- ")
	for p := range strings.FieldsSeq(named) {
		p = strings.TrimPrefix(p, ":(top,literal)")
		if err := os.WriteFile(filepath.Join(c.w.root, filepath.FromSlash(p)), c.ring.Open([]byte(c.w.index[p])), 0o644); err != nil {
			return git.Result{}, err
		}
	}
	return res, nil
}

// keysOpening is a machine's keys, as they find ring: the one that opens
// what they open.
type keysOpening struct {
	ring crypt.Ring
	err  error
}

func (k keysOpening) Opening(context.Context, string, []byte) (crypt.Ring, error) {
	return k.ring, k.err
}

// reopener is a Reopener for e, whose checkouts open what e's ring opens.
func (e *encryptedWorld) reopener() encryption.Reopener {
	e.git.Stdout(checkOutNow, "")
	return encryption.Reopener{Git: checkingOut{e.world, e.ring}}
}

// leaveSealed writes the file at path, from the root, on disk as the index
// holds it, as a checkout no key opened leaves it.
func (e *encryptedWorld) leaveSealed(t *testing.T, path string) string {
	t.Helper()
	text := e.index[path]
	writeFile(t, filepath.Join(e.root, filepath.FromSlash(path)), text)
	return text
}

func TestReopenChecksOutAgainAFileLeftSealedThatAKeyHereOpens(t *testing.T) {
	e := newEncryptedWorld(t)
	e.leaveSealed(t, nowPath)

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err != nil || !slices.Equal(got.CheckedOut, []string{nowPath}) || got.Edited != nil || got.Locked != nil {
		t.Fatalf("Reopen() = %+v, %v; want now.md checked out again, and nothing else", got, err)
	}
	if !slices.Contains(ran(e.git), checkOutNow) {
		t.Errorf("Reopen() ran %q, want %q", ran(e.git), checkOutNow)
	}
	if got := e.read(t, nowPath); got != "# Now\n" {
		t.Errorf("now.md after Reopen() reads %q, want it opened", got)
	}
}

// TestReopenJudgesALineLeftSealedByTheIndexNotByItsForm pastes, into a file
// open on disk, a line in stored form that a key here opens but the index
// doesn't hold: it is text, and checking the file out again would lose it.
func TestReopenJudgesALineLeftSealedByTheIndexNotByItsForm(t *testing.T) {
	e := newEncryptedWorld(t)
	pasted := "# Now\n" + sealed(t, e.ring, "pasted from git show\n")
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), pasted)

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err != nil || got.CheckedOut != nil || got.Edited != nil || got.Locked != nil {
		t.Errorf("Reopen() of a file holding a pasted stored line = %+v, %v; want nothing found", got, err)
	}
	if slices.ContainsFunc(ran(e.git), func(c string) bool { return strings.HasPrefix(c, "checkout ") }) {
		t.Errorf("Reopen() ran %q, want nothing checked out", ran(e.git))
	}
	if got := e.read(t, nowPath); got != pasted {
		t.Errorf("now.md after Reopen() reads %q, want it as it was, %q", got, pasted)
	}
}

func TestReopenLeavesAFileWithEditsOfItsOwnAndNamesIt(t *testing.T) {
	e := newEncryptedWorld(t)
	edited := e.leaveSealed(t, nowPath) + "an edit of the person's own\n"
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), edited)

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err != nil || got.CheckedOut != nil || !slices.Equal(got.Edited, []string{nowPath}) || got.Locked != nil {
		t.Errorf("Reopen() of a file left sealed with an edit = %+v, %v; want it named as edited", got, err)
	}
	if got := e.read(t, nowPath); got != edited {
		t.Errorf("now.md after Reopen() reads %q, want the edit kept, %q", got, edited)
	}
}

// TestReopenJudgesEachLineOfAFileOpenedInPart: the edit changes an opened
// line in place, so the file has as many lines as the index's.
func TestReopenJudgesEachLineOfAFileOpenedInPart(t *testing.T) {
	e := newEncryptedWorld(t)
	second := ringOf(t, made)
	both, err := e.ring.Merge(second)
	if err != nil {
		t.Fatal(err)
	}
	e.setIndex(map[string]string{nowPath: sealed(t, e.ring, "# Now\n") + sealed(t, second, "under the second key\n")})
	edited := "# Now, edited in place\n" + sealed(t, second, "under the second key\n")
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), edited)
	e.git.Stdout(checkOutNow, "")
	r := encryption.Reopener{Git: checkingOut{e.world, both}}

	got, err := r.Reopen(t.Context(), e.project(t), keysOpening{ring: both})

	if err != nil || got.CheckedOut != nil || !slices.Equal(got.Edited, []string{nowPath}) || got.Locked != nil {
		t.Errorf("Reopen() of a file opened in part, an opened line edited = %+v, %v; want it named as edited", got, err)
	}
	if got := e.read(t, nowPath); got != edited {
		t.Errorf("now.md after Reopen() reads %q, want the edit kept, %q", got, edited)
	}
}

// keysWhileEditing are keys that find ring, while the person edits a file,
// as during a slow search of the branch tips.
type keysWhileEditing struct {
	keysOpening
	edit func()
}

func (k keysWhileEditing) Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error) {
	k.edit()
	return k.keysOpening.Opening(ctx, commit, stored)
}

func TestReopenLeavesAFileEditedWhileTheKeysWereFoundAndNamesIt(t *testing.T) {
	e := newEncryptedWorld(t)
	edited := e.leaveSealed(t, nowPath) + "an edit made while the keys were found\n"
	keys := keysWhileEditing{keysOpening{ring: e.ring}, func() { writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), edited) }}

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keys)

	if err != nil || got.CheckedOut != nil || !slices.Equal(got.Edited, []string{nowPath}) || got.Locked != nil {
		t.Errorf("Reopen() of a file edited while the keys were found = %+v, %v; want it named as edited", got, err)
	}
	if got := e.read(t, nowPath); got != edited {
		t.Errorf("now.md after Reopen() reads %q, want the edit kept, %q", got, edited)
	}
	if slices.Contains(ran(e.git), checkOutNow) {
		t.Errorf("Reopen() ran %q, want now.md never checked out", ran(e.git))
	}
}

func TestReopenAsksGitNothingWhereNoFileHoldsALineInStoredForm(t *testing.T) {
	e := newEncryptedWorld(t)
	p := e.project(t)
	before := len(e.git.Ran())

	got, err := e.reopener().Reopen(t.Context(), p, keysOpening{err: errors.New("the keys were read")})

	if err != nil || got.CheckedOut != nil || got.Edited != nil || got.Locked != nil {
		t.Errorf("Reopen() of a record plain on disk = %+v, %v; want nothing found, and no keys read", got, err)
	}
	if asked := ran(e.git)[before:]; len(asked) != 0 {
		t.Errorf("Reopen() of a record plain on disk ran %q, want no git", asked)
	}
}

func TestReopenNamesAsLockedAFileLeftSealedThatNoKeyHereOpens(t *testing.T) {
	e := newEncryptedWorld(t)
	text := e.leaveSealed(t, nowPath)

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{})

	if err != nil || got.CheckedOut != nil || got.Edited != nil || !slices.Equal(got.Locked, []string{nowPath}) {
		t.Errorf("Reopen() with no key that opens now.md = %+v, %v; want it locked, nothing checked out", got, err)
	}
	if got := e.read(t, nowPath); got != text {
		t.Errorf("now.md after Reopen() reads %q, want it as it was", got)
	}
}

// TestReopenChecksOutAFileAKeyHereOpensInPartAndNamesItLockedStill: a line
// under a key the machine lacks stays sealed once checked out again.
func TestReopenChecksOutAFileAKeyHereOpensInPartAndNamesItLockedStill(t *testing.T) {
	e := newEncryptedWorld(t)
	other := ringOf(t, made)
	e.setIndex(map[string]string{nowPath: sealed(t, e.ring, "# Now\n") + sealed(t, other, "under a key the machine lacks\n")})
	e.leaveSealed(t, nowPath)

	got, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err != nil || !slices.Equal(got.CheckedOut, []string{nowPath}) || !slices.Equal(got.Locked, []string{nowPath}) {
		t.Errorf("Reopen() of a file a key here opens in part = %+v, %v; want it checked out again, and locked still", got, err)
	}
}

func TestReopenThatCantCheckOutPutsTheFilesBackAsTheyWere(t *testing.T) {
	e := newEncryptedWorld(t)
	text := e.leaveSealed(t, nowPath)
	r := e.reopener()
	e.git.Seed(checkOutNow, indexLocked, &gittest.ExitError{Code: 128})

	_, err := r.Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err == nil || !strings.HasPrefix(err.Error(), "check .ledger/now.md out again: ") {
		t.Errorf("Reopen() with the index locked = %v, want it failed, naming the file", err)
	}
	if got := e.read(t, nowPath); got != text {
		t.Errorf("now.md after Reopen() failed reads %q, want it put back as it was, %q", got, text)
	}
}

func TestReopenSaysWhichFileItCouldntFindTheKeysFor(t *testing.T) {
	e := newEncryptedWorld(t)
	e.leaveSealed(t, nowPath)
	broken := errors.New("LEDGER_KEY isn't a key")

	_, err := e.reopener().Reopen(t.Context(), e.project(t), keysOpening{err: broken})

	if !errors.Is(err, broken) || !strings.HasPrefix(err.Error(), "open .ledger/now.md: ") {
		t.Errorf("Reopen() with keys that can't be read = %v, want why, naming the file", err)
	}
}

func TestEditedErrorSaysHowToCheckTheFilesOutAgainByHand(t *testing.T) {
	err := &encryption.EditedError{Paths: []string{".ledger/now.md", ".ledger/record.jsonl"}}

	want := "copy your edits aside, then rm .ledger/now.md .ledger/record.jsonl && git checkout -- .ledger/now.md .ledger/record.jsonl, and make them again"
	if got := err.Fix(); got != want {
		t.Errorf("Fix() = %q, want %q", got, want)
	}
	if got := err.Error(); !strings.HasSuffix(got, ": .ledger/now.md, .ledger/record.jsonl") {
		t.Errorf("Error() = %q, want it to name each file", got)
	}
}

// ringOf is a ring of one new key made at when.
func ringOf(t *testing.T, when time.Time) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(when)
	if err != nil {
		t.Fatal(err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestReopenChecksOutAFileOpenedInPartOnceTheSecondKeyArrives: a checkout
// with the first key alone opened one line and left the other sealed, so
// the file differs from the index with no edit of the person's own.
func TestReopenChecksOutAFileOpenedInPartOnceTheSecondKeyArrives(t *testing.T) {
	e := newEncryptedWorld(t)
	second := ringOf(t, made)
	both, err := e.ring.Merge(second)
	if err != nil {
		t.Fatal(err)
	}
	stored := sealed(t, e.ring, "# Now\n") + sealed(t, second, "under the second key\n")
	e.setIndex(map[string]string{nowPath: stored})
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), string(e.ring.Open([]byte(stored))))
	e.git.Stdout(checkOutNow, "")
	r := encryption.Reopener{Git: checkingOut{e.world, both}}

	got, err := r.Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})
	if err != nil || got.CheckedOut != nil || got.Edited != nil || !slices.Equal(got.Locked, []string{nowPath}) {
		t.Fatalf("Reopen() with the first key alone = %+v, %v; want now.md locked, not edited", got, err)
	}
	got, err = r.Reopen(t.Context(), e.project(t), keysOpening{ring: both})

	if err != nil || !slices.Equal(got.CheckedOut, []string{nowPath}) || got.Edited != nil || got.Locked != nil {
		t.Errorf("Reopen() once the second key arrives = %+v, %v; want now.md checked out again", got, err)
	}
	if got := e.read(t, nowPath); got != "# Now\nunder the second key\n" {
		t.Errorf("now.md after Reopen() reads %q, want it opened whole", got)
	}
}

// TestReopenNamesAFileTheFilterLeftSealedAgain: the filter, a process of its
// own, finds no key, so the file checked out again is sealed still.
func TestReopenNamesAFileTheFilterLeftSealedAgain(t *testing.T) {
	e := newEncryptedWorld(t)
	e.leaveSealed(t, nowPath)
	e.git.Stdout(checkOutNow, "")
	r := encryption.Reopener{Git: checkingOut{e.world, crypt.Ring{}}}

	got, err := r.Reopen(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err != nil || got.CheckedOut != nil || !slices.Equal(got.StillSealed, []string{nowPath}) {
		t.Errorf("Reopen() whose checkout left now.md sealed = %+v, %v; want it still sealed, never said checked out", got, err)
	}
}

func TestReopenLeavesTheRecordToAnotherCommandReopeningIt(t *testing.T) {
	e := newEncryptedWorld(t)
	text := e.leaveSealed(t, nowPath)
	p := e.project(t)
	unlock, err := filelock.Take(t.Context(), filepath.Join(e.root, ".git", "ledger.reopen.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock() }()
	before := len(e.git.Ran())

	_, err = e.reopener().Reopen(t.Context(), p, keysOpening{ring: e.ring})

	if !errors.Is(err, encryption.ErrBusy) {
		t.Errorf("Reopen() while another holds the lock = %v, want ErrBusy", err)
	}
	if asked := ran(e.git)[before:]; len(asked) != 0 {
		t.Errorf("Reopen() while another holds the lock ran %q, want no git", asked)
	}
	if got := e.read(t, nowPath); got != text {
		t.Errorf("now.md after Reopen() reads %q, want it left to the other", got)
	}
}

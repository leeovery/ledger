package encryption_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/filelock"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/record"
)

// encryptedSettings are the settings of a record encrypted.
const encryptedSettings = settingsText + "encrypt = true\n"

// onAttributes are the record's attributes as ledger init and encrypt on
// leave them: the union lines, then the filter's.
func onAttributes() string {
	return string(attributes.Union()) + string(filter.Attributes())
}

// newOnWorld is an encrypted world as ledger encrypt on and a commit leave
// it, the record's attributes on disk and its record opened.
func newOnWorld(t *testing.T) *encryptedWorld {
	t.Helper()
	e := newEncryptedWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger", ".gitattributes"), onAttributes())
	return e
}

// disabler is a Disabler for e, git faked as e fakes it, whose checkouts
// open what e's ring opens.
func (e *encryptedWorld) disabler() encryption.Disabler {
	return encryption.Disabler{Git: staging{e.world}, Reopener: e.reopener()}
}

func TestDisableTakesTheFiltersLinesOutCutsEachAccessFileAndTurnsTheSettingOff(t *testing.T) {
	e := newOnWorld(t)
	sam := newIdentity(t).Recipient().String()
	e.lock(t, samID, sam)

	got, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})
	if err != nil {
		t.Fatalf("Disable() error = %v", err)
	}

	if !slices.Equal(got.Cut, []record.Person{leeID, samID}) {
		t.Errorf("Disable() cut %q, want Lee's and Sam's", got.Cut)
	}
	if got, want := e.read(t, ".ledger/.gitattributes"), string(attributes.Union()); got != want {
		t.Errorf(".ledger/.gitattributes after Disable() reads %q, want the union lines alone, %q", got, want)
	}
	for who, recipient := range map[string]string{leeID: e.lee.Recipient(), samID: sam} {
		if got, want := e.read(t, ".ledger/access/"+who), "recipient: "+recipient+"\n"; got != want {
			t.Errorf("access/%s after Disable() reads %q, want its recipient line alone", who, got)
		}
	}
	if got, want := e.read(t, ".ledger.toml"), settingsText+"encrypt = false\n"; got != want {
		t.Errorf(".ledger.toml after Disable() reads %q, want %q", got, want)
	}
	staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") })
	if want := []string{stageAttrs, renormalize, stageSettings}; !slices.Equal(staged, want) {
		t.Errorf("Disable() staged with %q, want %q: the attributes first, then .ledger again, then the settings", staged, want)
	}
}

func TestDisableLeavesEachRequestForAccessAsItIs(t *testing.T) {
	e := newOnWorld(t)
	asking := newIdentity(t).Recipient().String()
	e.ask(t, asking)

	got, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})
	if err != nil {
		t.Fatalf("Disable() error = %v", err)
	}

	if !slices.Equal(got.Cut, []record.Person{leeID}) {
		t.Errorf("Disable() cut %q, want Lee's alone", got.Cut)
	}
	if request := e.read(t, ".ledger/access/"+samID+".request"); request != "recipient: "+asking+"\n" {
		t.Errorf("Sam's request after Disable() reads %q, want it as it was", request)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("access/%s after Disable(): %v, want no access file for Sam's request", samID, err)
	}
	if slices.ContainsFunc(ran(e.git), func(c string) bool { return strings.Contains(c, samID) }) {
		t.Errorf("Disable() ran %q, want nothing staged of Sam's request", ran(e.git))
	}
}

func TestDisableChecksOutAgainWhatAKeyHereOpensFirst(t *testing.T) {
	e := newOnWorld(t)
	e.leaveSealed(t, nowPath)

	if _, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring}); err != nil {
		t.Fatalf("Disable() with now.md left sealed, a key here opening it = %v; want it turned off", err)
	}

	if got := e.read(t, nowPath); got != "# Now\n" {
		t.Errorf("now.md after Disable() reads %q, want it opened before the record is staged plain", got)
	}
	commands := ran(e.git)
	if i, j := slices.Index(commands, checkOutNow), slices.Index(commands, renormalize); i < 0 || i > j {
		t.Errorf("Disable() ran %q, want now.md checked out again before .ledger is staged", commands)
	}
}

// refusesOff checks that Disable, the machine holding keys, refuses e's
// record with want, and the fix wantFix, and writes nothing.
func refusesOff(t *testing.T, e *encryptedWorld, keys encryption.Keyring, want, wantFix string) {
	t.Helper()
	settingsBefore, accessBefore := e.read(t, ".ledger.toml"), e.read(t, ".ledger/access/"+leeID)

	_, err := e.disabler().Disable(t.Context(), e.project(t), keys)

	fixer, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	if !ok || !strings.HasPrefix(err.Error(), want) || fixer.Fix() != wantFix {
		t.Errorf("Disable() = %v; want %q, fix %q", err, want, wantFix)
	}
	if got := e.read(t, ".ledger.toml"); got != settingsBefore {
		t.Errorf(".ledger.toml after Disable() refused reads %q, want it as it was", got)
	}
	if got := e.read(t, ".ledger/access/"+leeID); got != accessBefore {
		t.Errorf("Lee's access file after Disable() refused reads %q, want it as it was", got)
	}
	if got := ran(e.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "add ") }) {
		t.Errorf("Disable() refused ran %q, want nothing staged", got)
	}
}

func TestDisableRefusesARecordNotEncrypted(t *testing.T) {
	e := newOnWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger.toml"), settingsText)

	refusesOff(t, e, keysOpening{ring: e.ring}, "encryption is already off: .ledger.toml doesn't set encrypt = true", "")
}

func TestDisableTakesOutTheFiltersLinesAloneLeavingEveryOther(t *testing.T) {
	tests := []struct {
		name, attributes, want string
	}{
		{"a line of someone's own beside them", onAttributes() + "*.md diff=markdown\n", string(attributes.Union()) + "*.md diff=markdown\n"},
		{"the filter's lines first", string(filter.Attributes()) + string(attributes.Union()), string(attributes.Union())},
		{"the filter's lines alone, as a record from before the union lines", string(filter.Attributes()), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newOnWorld(t)
			writeFile(t, filepath.Join(e.root, ".ledger", ".gitattributes"), tt.attributes)

			if _, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring}); err != nil {
				t.Fatalf("Disable() = %v", err)
			}

			if got := e.read(t, ".ledger/.gitattributes"); got != tt.want {
				t.Errorf(".ledger/.gitattributes after Disable() reads %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDisableRefusesAFileInTheAccessFolderThatIsntAnAccessFile(t *testing.T) {
	e := newOnWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID), "not an access file\n")

	refusesOff(t, e, keysOpening{ring: e.ring}, ".ledger/access/"+kimID+" isn't an access file: ", "move it out of .ledger/access, then run the command again")
}

func TestDisableRefusesARecordLockedHere(t *testing.T) {
	e := newOnWorld(t)
	e.leaveSealed(t, nowPath)

	refusesOff(t, e, keysOpening{},
		"the record is locked on this machine: no key here opens lines a checkout left sealed in .ledger/now.md, and turning encryption off would store them sealed",
		access.GetAccess)
}

func TestDisableRefusesAFileLeftSealedWithEditsOfThePersonsOwn(t *testing.T) {
	e := newOnWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), e.index[nowPath]+"an edit\n")

	refusesOff(t, e, keysOpening{ring: e.ring},
		"lines a checkout left sealed are still on disk in .ledger/now.md, beside edits of your own, and turning encryption off would store them sealed",
		"copy your edits aside, then rm .ledger/now.md && git checkout -- .ledger/now.md, and make them again; then ledger encrypt off")
}

func TestDisableRefusingNamesWhatItCheckedOutAgainFirst(t *testing.T) {
	e := newOnWorld(t)
	const editedPath = ".ledger/record.jsonl"
	e.setIndex(map[string]string{nowPath: e.index[nowPath], editedPath: sealed(t, e.ring, "{}\n"), ".ledger/access/" + leeID: e.index[".ledger/access/"+leeID]})
	e.leaveSealed(t, nowPath)
	writeFile(t, filepath.Join(e.root, ".ledger", "record.jsonl"), e.index[editedPath]+"an edit\n")

	got, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err == nil || !strings.Contains(err.Error(), "beside edits of your own") || !slices.Equal(got.CheckedOut, []string{nowPath}) {
		t.Errorf("Disable() of now.md left sealed and record.jsonl edited = %+v, %v; want refused, naming now.md checked out again", got, err)
	}
	if got := e.read(t, nowPath); got != "# Now\n" {
		t.Errorf("now.md after Disable() refused reads %q, want it checked out again, opened", got)
	}
}

func TestDisableThatFailsNamesWhatItCheckedOutAgain(t *testing.T) {
	e := newOnWorld(t)
	e.leaveSealed(t, nowPath)
	e.git.Seed(renormalize, indexLocked, &gittest.ExitError{Code: 128})

	got, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})

	if err == nil || !slices.Equal(got.CheckedOut, []string{nowPath}) {
		t.Errorf("Disable() failing once it checked now.md out again = %+v, %v; want it failed, naming now.md", got, err)
	}
	if got := e.read(t, nowPath); got != "# Now\n" {
		t.Errorf("now.md after Disable() failed reads %q, want it opened still: checking out again is never undone", got)
	}
}

func TestDisableThatFailsPutsBackWhatItWroteAndCanBeRunAgain(t *testing.T) {
	tests := []struct {
		name       string
		fail       string // the git command that fails, if one does
		lockAccess bool   // whether .ledger/access can't be written, so the access files can't
		lockRoot   bool   // whether the repository's root can't be written, so the settings can't
		staged     bool   // whether it staged anything before it failed, so the index is put back
	}{
		{name: "staging the attributes", fail: stageAttrs},
		{name: "writing an access file", lockAccess: true, staged: true},
		{name: "staging the record again", fail: renormalize, staged: true},
		{name: "writing the settings", lockRoot: true, staged: true},
		{name: "staging the settings", fail: stageSettings, staged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newOnWorld(t)
			before, accessBefore := e.listing(t, listStaged), e.read(t, ".ledger/access/"+leeID)
			if tt.fail != "" {
				e.git.Seed(tt.fail, indexLocked, &gittest.ExitError{Code: 128})
			}
			if tt.lockAccess {
				lockDir(t, filepath.Join(e.root, ".ledger", "access"))
			}
			if tt.lockRoot {
				lockRoot(t, e.root)
			}

			_, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.Contains(err.Error(), "so encryption stays on") || !strings.HasSuffix(fixer.Fix(), "run ledger encrypt off again") {
				t.Fatalf("Disable() failing at %s = %v; want encryption on, and the fix to run it again", tt.name, err)
			}
			if got := e.read(t, ".ledger/.gitattributes"); got != onAttributes() {
				t.Errorf(".ledger/.gitattributes after Disable() failed at %s reads %q, want it put back", tt.name, got)
			}
			if got := e.read(t, ".ledger/access/"+leeID); got != accessBefore {
				t.Errorf("Lee's access file after Disable() failed at %s reads %q, want it put back, locking the ring", tt.name, got)
			}
			if got := e.read(t, ".ledger.toml"); got != encryptedSettings {
				t.Errorf(".ledger.toml after Disable() failed at %s reads %q, want it as it was", tt.name, got)
			}
			if got, ok := putBackWith(e.git); ok != tt.staged || ok && !strings.HasSuffix(got, before) {
				t.Errorf("Disable() failing at %s put the index back with %q, %t; want %t, ending in what the index held before, %q", tt.name, got, ok, tt.staged, before)
			}

			unlockDir(t, filepath.Join(e.root, ".ledger", "access"))
			unlockRoot(t, e.root)
			if tt.fail != "" {
				e.git.Stdout(tt.fail, "")
			}
			if _, err := e.disabler().Disable(t.Context(), e.project(t), keysOpening{ring: e.ring}); err != nil {
				t.Errorf("Disable() again, once %s can be done = %v, want encryption off", tt.name, err)
			}
		})
	}
}

func TestDisableInterruptedStillPutsBackWhatItWrote(t *testing.T) {
	e := newOnWorld(t)
	before := e.listing(t, listStaged)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d := e.disabler()
	d.Git = interrupting{next: d.Git, at: renormalize, cancel: cancel}

	_, err := d.Disable(ctx, e.project(t), keysOpening{ring: e.ring})

	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "so encryption stays on") {
		t.Fatalf("Disable() interrupted at the renormalize = %v; want it interrupted, encryption on", err)
	}
	if got := e.read(t, ".ledger/.gitattributes"); got != onAttributes() {
		t.Errorf(".ledger/.gitattributes after Disable() was interrupted reads %q, want it put back", got)
	}
	if got, ok := putBackWith(e.git); !ok || !strings.HasSuffix(got, before) {
		t.Errorf("Disable() interrupted put the index back with %q, %t; want it put back all the same", got, ok)
	}
}

// lockDir takes writing away from the folder dir, so no file can be made
// there; unlockDir gives it back.
func lockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unlockDir(t, dir) })
}

func unlockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Error(err)
	}
}

func TestDisableRefusesAFileTheFilterLeftSealedWhenCheckedOutAgain(t *testing.T) {
	e := newOnWorld(t)
	e.leaveSealed(t, nowPath)
	d := e.disabler()
	d.Reopener = encryption.Reopener{Git: checkingOut{e.world, crypt.Ring{}}}
	settingsBefore := e.read(t, ".ledger.toml")

	_, err := d.Disable(t.Context(), e.project(t), keysOpening{ring: e.ring})

	want := "checked out again, but the filter git runs left sealed lines a key here opens: .ledger/now.md, and turning encryption off would store them sealed"
	if err == nil || err.Error() != want {
		t.Errorf("Disable() whose checkout left now.md sealed = %v, want %q", err, want)
	}
	if got := e.read(t, ".ledger.toml"); got != settingsBefore {
		t.Errorf(".ledger.toml after Disable() refused reads %q, want it as it was", got)
	}
	if got := ran(e.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "add ") }) {
		t.Errorf("Disable() refused ran %q, want nothing staged", got)
	}
}

func TestDisableRefusesAFileOfTheRecordAMergeLeftUnmerged(t *testing.T) {
	e := newOnWorld(t)
	e.git.Stdout(listUnmerged, "100644 0badc0de 1\t.ledger/now.md\x00100644 0badc0de 2\t.ledger/now.md\x00100644 0badc0de 2\tREADME.md\x00")

	refusesOff(t, e, keysOpening{ring: e.ring},
		"a merge left files of the record unmerged, which turning encryption off would store before the merge is resolved: .ledger/now.md",
		"resolve the merge and commit it, then ledger encrypt off")
}

func TestDisableRefusesAFileGitTracksGoneFromDisk(t *testing.T) {
	e := newOnWorld(t)
	e.git.Stdout(listDeleted, ".ledger/specs/old.md\x00")

	refusesOff(t, e, keysOpening{ring: e.ring},
		"git tracks files of the record gone from disk, which staging .ledger/ again would stop at: .ledger/specs/old.md",
		"restore them with git restore .ledger/specs/old.md, or stage their removal with git rm .ledger/specs/old.md, then ledger encrypt off")
}

func TestDisableRefusesWhileAnotherCommandReopensTheRecord(t *testing.T) {
	e := newOnWorld(t)
	e.leaveSealed(t, nowPath)
	unlock, err := filelock.Take(t.Context(), filepath.Join(e.root, ".git", "ledger.reopen.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock() }()

	refusesOff(t, e, keysOpening{ring: e.ring},
		"another ledger command is checking out again what a checkout left sealed",
		"once it has finished, run ledger encrypt off again")
}

// TestDisableTurnsOffARecordOpenedInPartOnceTheSecondKeyArrives: the line
// a checkout opened with the first key is no edit of the person's own, so
// once the second key is here the file is checked out again, not refused.
func TestDisableTurnsOffARecordOpenedInPartOnceTheSecondKeyArrives(t *testing.T) {
	e := newOnWorld(t)
	second := ringOf(t, made)
	both, err := e.ring.Merge(second)
	if err != nil {
		t.Fatal(err)
	}
	stored := sealed(t, e.ring, "# Now\n") + sealed(t, second, "under the second key\n")
	e.setIndex(map[string]string{nowPath: stored, ".ledger/access/" + leeID: e.index[".ledger/access/"+leeID]})
	writeFile(t, filepath.Join(e.root, ".ledger", "now.md"), string(e.ring.Open([]byte(stored))))
	d := e.disabler()
	d.Reopener = encryption.Reopener{Git: checkingOut{e.world, both}}

	got, err := d.Disable(t.Context(), e.project(t), keysOpening{ring: both})

	if err != nil || !slices.Equal(got.CheckedOut, []string{nowPath}) {
		t.Fatalf("Disable() of now.md opened in part, the second key here = %+v, %v; want it checked out again and encryption off", got, err)
	}
	if got := e.read(t, nowPath); got != "# Now\nunder the second key\n" {
		t.Errorf("now.md after Disable() reads %q, want it opened whole before it was staged", got)
	}
}

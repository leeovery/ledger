package filter_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/project"
)

// keyMade is a ring of one new key, made at when.
func keyMade(t *testing.T, when time.Time) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(when)
	if err != nil {
		t.Fatalf("NewKey() error = %v", err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		t.Fatalf("NewRing() error = %v", err)
	}
	return r
}

func mergeRings(t *testing.T, rings ...crypt.Ring) crypt.Ring {
	t.Helper()
	var all crypt.Ring
	for _, r := range rings {
		var err error
		if all, err = all.Merge(r); err != nil {
			t.Fatalf("Merge(%v) error = %v", r, err)
		}
	}
	return all
}

func clean(t *testing.T, r *filter.Record, path, plain string) string {
	t.Helper()
	out, err := r.Clean(t.Context(), filter.File{Path: path, Content: []byte(plain)})
	if err != nil {
		t.Fatalf("Clean(%q) error = %v", plain, err)
	}
	return string(out)
}

func smudge(t *testing.T, r *filter.Record, path, stored string) string {
	t.Helper()
	out, err := r.Smudge(t.Context(), filter.File{Path: path, Content: []byte(stored)})
	if err != nil {
		t.Fatalf("Smudge(%q) error = %v", stored, err)
	}
	return string(out)
}

// threeKeys are rings of one key each, made an hour apart, and the ring of
// all three.
func threeKeys(t *testing.T) (first, second, third, all crypt.Ring) {
	t.Helper()
	when := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	first, second, third = keyMade(t, when), keyMade(t, when.Add(time.Hour)), keyMade(t, when.Add(2*time.Hour))
	return first, second, third, mergeRings(t, first, second, third)
}

func TestCleanKeepsEachLinesCiphertextFromWhatTheProcessCheckedOutFirst(t *testing.T) {
	checkedOut, indexed, committed, ring := threeKeys(t)
	tests := []struct {
		name     string
		smudged  string   // what the process last checked out of the file, as stored
		versions []string // what git holds of it, as Stored gives it
		want     string
	}{
		{
			"what the process checked out, before what git holds",
			sealed(t, checkedOut, "x\n"), []string{sealed(t, indexed, "x\n"), sealed(t, committed, "x\n")},
			sealed(t, checkedOut, "x\n"),
		},
		{
			"a line the checkout lacks, from the first version git holds with it",
			sealed(t, checkedOut, "y\n"), []string{sealed(t, indexed, "x\n"), sealed(t, committed, "x\n")},
			sealed(t, indexed, "x\n"),
		},
		{
			"a line from each, where none holds the file whole",
			sealed(t, checkedOut, "x\n"), []string{sealed(t, indexed, "y\n"), sealed(t, committed, "z")},
			sealed(t, checkedOut, "x\n") + sealed(t, indexed, "y\n") + sealed(t, committed, "z"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := &filter.Record{Keys: &fakeKeyring{ring: ring}, Stored: fakeStored{".ledger/now.md": tt.versions}, Warn: func(error) {}}
			smudge(t, record, ".ledger/now.md", tt.smudged)
			plain := string(ring.Open([]byte(tt.want)))

			got := clean(t, record, ".ledger/now.md", plain)

			if got != tt.want {
				t.Errorf("Clean(%q) = %q, want %q", plain, got, tt.want)
			}
		})
	}
}

func TestCleanKeepsEachLinesCiphertextFromWhatGitHoldsInTheOrderStoredGivesIt(t *testing.T) {
	_, indexed, committed, ring := threeKeys(t)
	stored := fakeStored{".ledger/now.md": {sealed(t, indexed, "x\n"), sealed(t, committed, "x\ny\n")}}
	record := &filter.Record{Keys: &fakeKeyring{ring: ring}, Stored: stored, Warn: func(error) {}}

	got := clean(t, record, ".ledger/now.md", "x\ny\n")

	if want := sealed(t, indexed, "x\n") + sealed(t, committed, "y\n"); got != want {
		t.Errorf("Clean(x, y) = %q, want x as the index holds it, then y as HEAD does, %q", got, want)
	}
}

func TestCleanKeepsTheCiphertextOfLinesUnderAKeyThatOnlyOpens(t *testing.T) {
	ours := keyMade(t, time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	branchs := keyMade(t, time.Date(2036, 12, 1, 9, 0, 0, 0, time.UTC))
	record := &filter.Record{
		Keys:   &fakeKeyring{ring: ours, found: branchs},
		Stored: fakeStored{".ledger/now.md": {sealed(t, branchs, "picked\n")}},
		Warn:   func(error) {},
	}

	got := clean(t, record, ".ledger/now.md", "picked\nnew\n")

	if want := sealed(t, branchs, "picked\n") + sealed(t, ours, "new\n"); got != want {
		t.Errorf("Clean() = %q, want the picked line kept under the branch's key, and the new one sealed with ours, %q", got, want)
	}
}

func TestCleanKeepsAStoredLineTheStoredVersionHolds(t *testing.T) {
	ring := newRing(t)
	stored := sealed(t, ring, "checked out before its key arrived\n")
	record := &filter.Record{Keys: &fakeKeyring{ring: ring}, Stored: fakeStored{".ledger/now.md": {stored}}, Warn: func(error) {}}

	if got := clean(t, record, ".ledger/now.md", stored); got != stored {
		t.Errorf("Clean(%q), the index holding it = %q, want it as it is", stored, got)
	}
}

func TestAPastedStoredLineChecksOutAsItWasTyped(t *testing.T) {
	ring := newRing(t)
	pasted := sealed(t, ring, "secret\n")
	record := newRecord(&fakeKeyring{ring: ring})

	stored := clean(t, record, ".ledger/now.md", "before\n"+pasted)

	if got := smudge(t, newRecord(&fakeKeyring{ring: ring}), ".ledger/now.md", stored); got != "before\n"+pasted {
		t.Errorf("Smudge(Clean(%q)) = %q, want it back as it was typed", "before\n"+pasted, got)
	}
}

// failingStored is a Stored that can't read what git stored.
type failingStored struct{ err error }

func (s failingStored) Versions(context.Context, string) ([][]byte, error) { return nil, s.err }

func (s failingStored) InIndex(context.Context, string) (bool, error) { return false, s.err }

func (s failingStored) Gone(context.Context) ([][]byte, error) { return nil, s.err }

// outsideIndex is a fakeStored whose files the index doesn't hold merged.
type outsideIndex struct{ fakeStored }

func (outsideIndex) InIndex(context.Context, string) (bool, error) { return false, nil }

// storedAndGone is a fakeStored with files gone from the work tree: Gone
// gives what git stored of them, and fails with err.
type storedAndGone struct {
	fakeStored
	gone []string
	err  error
}

func (s storedAndGone) Gone(context.Context) ([][]byte, error) {
	gone := make([][]byte, len(s.gone))
	for i, g := range s.gone {
		gone[i] = []byte(g)
	}
	return gone, s.err
}

func TestACleanThatCantReadWhatGitStoredFails(t *testing.T) {
	broken := errors.New("git ls-files failed")
	tests := []struct {
		name   string
		stored filter.Stored
	}{
		{"of the file", failingStored{err: broken}},
		{"of files gone from the work tree", storedAndGone{fakeStored: fakeStored{}, err: broken}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := &filter.Record{Keys: &fakeKeyring{ring: newRing(t)}, Stored: tt.stored, Warn: func(error) {}}

			_, err := record.Clean(t.Context(), filter.File{Path: ".ledger/now.md", Content: []byte("x\n")})

			if !errors.Is(err, broken) {
				t.Errorf("Clean() with git failing = %v, want its error", err)
			}
		})
	}
}

// TestCleanOfAFileGitStoresNothingOfKeepsTheCiphertextOfOneMovedThere is a
// file moved with plain mv, after a key change: git stores nothing at its
// new path, and still holds it at the old one, gone from the work tree.
func TestCleanOfAFileGitStoresNothingOfKeepsTheCiphertextOfOneMovedThere(t *testing.T) {
	older, newer, _, _ := threeKeys(t)
	ring := mergeRings(t, older, newer)
	moved := sealed(t, older, "# Spec\n\nbuilt\n")
	tests := []struct {
		name   string
		stored fakeStored
		want   string
	}{
		{"where git stores nothing of it", fakeStored{}, moved},
		{"where git stores a version of it, never", fakeStored{".ledger/specs/built/spec.md": {sealed(t, newer, "older\n")}}, sealed(t, newer, "# Spec\n\nbuilt\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := &filter.Record{Keys: &fakeKeyring{ring: ring}, Stored: storedAndGone{fakeStored: tt.stored, gone: []string{moved}}, Warn: func(error) {}}

			if got := clean(t, record, ".ledger/specs/built/spec.md", "# Spec\n\nbuilt\n"); got != tt.want {
				t.Errorf("Clean() of a file moved = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestACleanWhoseKeysCantAllBeFoundSealsWithThoseFoundAndWarnsOnce is a
// fetched branch whose access file is broken: each clean keeps what the
// keys found keep, and seals with the key that may seal, and the process
// warns once, with the checkouts.
func TestACleanWhoseKeysCantAllBeFoundSealsWithThoseFoundAndWarnsOnce(t *testing.T) {
	ring := newRing(t)
	broken := errors.New("the access file on a branch is broken")
	var warned []error
	record := &filter.Record{
		Keys:   &fakeKeyring{ring: ring, openErr: broken},
		Stored: fakeStored{".ledger/now.md": {sealed(t, ring, "kept\n")}},
		Warn:   func(err error) { warned = append(warned, err) },
	}

	got := clean(t, record, ".ledger/now.md", "kept\nnew\n")
	again := clean(t, record, ".ledger/log.md", "more\n")
	smudge(t, record, ".ledger/now.md", got)

	if want := sealed(t, ring, "kept\nnew\n"); got != want {
		t.Errorf("Clean() = %q, want %q", got, want)
	}
	if want := sealed(t, ring, "more\n"); again != want {
		t.Errorf("Clean() of another file = %q, want %q", again, want)
	}
	if len(warned) != 1 || !errors.Is(warned[0], broken) {
		t.Fatalf("the process warned %v, want the keyring's error once", warned)
	}
	if _, ok := errors.AsType[*filter.UnopenedError](warned[0]); !ok {
		t.Errorf("Clean() warned %v, want an *UnopenedError", warned[0])
	}
}

func TestACleanWhoseKeysCantAllBeFoundStillRefusesAPlainLineWithNoKeyThatSeals(t *testing.T) {
	found := newRing(t)
	record := &filter.Record{
		Keys:   &fakeKeyring{found: found, openErr: errors.New("the access file on a branch is broken")},
		Stored: fakeStored{".ledger/now.md": {sealed(t, found, "kept\n")}},
		Warn:   func(error) {},
	}

	unchanged := clean(t, record, ".ledger/now.md", "kept\n")
	_, err := record.Clean(t.Context(), filter.File{Path: ".ledger/now.md", Content: []byte("kept\nnew\n")})

	if want := sealed(t, found, "kept\n"); unchanged != want {
		t.Errorf("Clean() of a line git holds = %q, want its ciphertext kept, %q", unchanged, want)
	}
	if _, ok := errors.AsType[*filter.LockedError](err); !ok {
		t.Errorf("Clean() of a new line with no key that seals error = %v, want a *LockedError", err)
	}
}

// TestALockedCleanSaysHowToGetGitWorkingAgainOnlyWhereTheIndexHoldsTheFile pins
// that the steps come before how access comes, whichever way it does.
func TestALockedCleanSaysHowToGetGitWorkingAgainOnlyWhereTheIndexHoldsTheFile(t *testing.T) {
	older := project.AccessFix{Older: true}
	tests := []struct {
		name   string
		path   string
		keys   *fakeKeyring
		stored filter.Stored
		access project.AccessFix
		want   string
	}{
		{
			"a file the index holds", ".ledger/now.md", &fakeKeyring{}, fakeStored{".ledger/now.md": {"L1:0badc0de:AAAA\n"}}, project.AccessFix{},
			"copy your edits aside, then rm .ledger/now.md && git checkout -- .ledger/now.md, so git works here again, " +
				"and make them again once the record opens on this machine; " + access.GetAccess,
		},
		{
			"a file the index holds, its name quoted", ".ledger/my notes.md", &fakeKeyring{}, fakeStored{".ledger/my notes.md": {"L1:0badc0de:AAAA\n"}}, project.AccessFix{},
			"copy your edits aside, then rm '.ledger/my notes.md' && git checkout -- '.ledger/my notes.md', so git works here again, " +
				"and make them again once the record opens on this machine; " + access.GetAccess,
		},
		{
			"a file the index holds, of an older record", ".ledger/now.md", &fakeKeyring{}, fakeStored{".ledger/now.md": {"L1:0badc0de:AAAA\n"}}, older,
			"copy your edits aside, then rm .ledger/now.md && git checkout -- .ledger/now.md, so git works here again, " +
				"and make them again once the record opens on this machine; " + older.Fix(),
		},
		{
			"a new file, git storing another", ".ledger/new.md", &fakeKeyring{}, fakeStored{".ledger/now.md": {"L1:0badc0de:AAAA\n"}}, project.AccessFix{},
			access.GetAccess,
		},
		{
			"a file git stores, unmerged or in HEAD alone", ".ledger/now.md", &fakeKeyring{}, outsideIndex{fakeStored{".ledger/now.md": {"L1:0badc0de:AAAA\n"}}}, project.AccessFix{},
			access.GetAccess,
		},
		{
			"a file, the index unreadable", ".ledger/now.md", &fakeKeyring{}, failingStored{err: errors.New("git ls-files failed")}, project.AccessFix{},
			access.GetAccess,
		},
		{
			"a file the index holds, a key made here unstaged", ".ledger/now.md", &fakeKeyring{unstaged: true}, fakeStored{".ledger/now.md": {"plain\n"}}, project.AccessFix{},
			"stage the access file ledger encrypt on wrote first, with git add .ledger/access, then add again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := &filter.Record{Keys: tt.keys, Stored: tt.stored, AccessFix: tt.access, Warn: func(error) {}}

			_, err := record.Clean(t.Context(), filter.File{Path: tt.path, Content: []byte("a plain line\n")})

			locked, ok := errors.AsType[*filter.LockedError](err)
			if !ok {
				t.Fatalf("Clean(%s) with no key that seals error = %v, want a *LockedError", tt.path, err)
			}
			if got := locked.Fix(); got != tt.want {
				t.Errorf("Clean(%s) refused with the fix %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestACleanOnAMachineWithNoKeysReadsNothingGitStored(t *testing.T) {
	stored := "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"
	record := &filter.Record{Keys: &fakeKeyring{}, Stored: failingStored{err: errors.New("git was asked")}, Warn: func(error) {}}

	if got := clean(t, record, ".ledger/now.md", stored); got != stored {
		t.Errorf("Clean(%q) with no keys = %q, want it as it is", stored, got)
	}
}

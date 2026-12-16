package filter_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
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

func TestACleanThatCantReadWhatGitStoredFails(t *testing.T) {
	broken := errors.New("git ls-files failed")
	record := &filter.Record{Keys: &fakeKeyring{ring: newRing(t)}, Stored: failingStored{err: broken}, Warn: func(error) {}}

	_, err := record.Clean(t.Context(), filter.File{Path: ".ledger/now.md", Content: []byte("x\n")})

	if !errors.Is(err, broken) {
		t.Errorf("Clean() with git failing = %v, want its error", err)
	}
}

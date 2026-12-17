package encryption_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestRevokeTakesTheAccessFileAndTheRequestBesideItAndMakesANewKey(t *testing.T) {
	e := newEncryptedWorld(t)
	e.answered(t)
	kim := newIdentity(t)
	e.lock(t, kimID, kim.Recipient().String())

	got, err := e.access().Revoke(t.Context(), e.project(t), e.held(), sam)
	if err != nil {
		t.Fatalf("Revoke(Sam) error = %v", err)
	}

	for _, name := range []string{samID, samID + ".request"} {
		if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf(".ledger/access/%s after Revoke(Sam): %v, want it gone", name, err)
		}
	}
	if !slices.Equal(got.Locked, []record.Holder{leeID, kimID}) || got.Removed != samID || !got.Answered || got.Declined || got.Key == "" {
		t.Errorf("Revoke(Sam) = %+v, want a new key, Lee and Kim locked again, and Sam's access file removed with the request beside it", got)
	}
	if ring := e.opens(t, kimID, kim); !slices.Equal(keyIDs(ring), append(keyIDs(e.ring), got.Key)) {
		t.Errorf("Kim's key opens %v after Revoke(Sam), want the old ring and the new key", keyIDs(ring))
	}
}

func TestRevokeTakesARequestNeverGrantedAndMakesANewKey(t *testing.T) {
	e := newEncryptedWorld(t)
	e.ask(t, newIdentity(t).Recipient().String())

	got, err := e.access().Revoke(t.Context(), e.project(t), e.held(), sam)
	if err != nil {
		t.Fatalf("Revoke(Sam) error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID+".request")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sam's request after Revoke(Sam): %v, want it gone", err)
	}
	if got.Removed != samID || !got.Declined || got.Answered || got.Key == "" || !slices.Equal(got.Locked, []record.Holder{leeID}) {
		t.Errorf("Revoke(Sam) = %+v, want Sam's request removed, declined, a new key, and Lee locked again", got)
	}
}

func TestRevokeOfOneWithNeitherAccessNorARequestMakesANewKey(t *testing.T) {
	e := newEncryptedWorld(t)

	got, err := e.access().Revoke(t.Context(), e.project(t), e.held(), sam)

	if err != nil || got.Removed != "" || got.Key == "" || !slices.Equal(got.Locked, []record.Holder{leeID}) {
		t.Errorf("Revoke(Sam), Sam holding nothing = %+v, %v; want a new key, Lee locked again, and nothing removed", got, err)
	}
}

func TestRevokeRefusesTheLastAccessFileAndWritesNothing(t *testing.T) {
	e := newEncryptedWorld(t)
	before := e.accessFiles(t)

	_, err := e.access().Revoke(t.Context(), e.project(t), e.held(), record.Named[record.Person]{ID: leeID, Name: "Lee"})

	if want := "Lee holds the only access file, and taking it away would lock everyone out of the record"; err == nil || err.Error() != want {
		t.Errorf("Revoke(Lee), the only access file = %v, want %q", err, want)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
		t.Errorf("Revoke(Lee), refused, changed .ledger/access, or ran %q; want nothing changed", ran(e.git))
	}
}

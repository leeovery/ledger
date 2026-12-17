package encryption_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// kim is Kim as the people list them.
var kim = record.Named[record.Person]{ID: kimID, Name: "Kim"}

// kimsRefused is how a change of access refuses Kim's file, named path,
// Kim having left: the one rule, that someone who has left holds no
// access file and no request (D3nyz2).
func kimsRefused(path, kind string) (why, fix string) {
	return path + " is " + kind + ": Kim left the project on 2026-12-17, and only the people still on it join or hold access",
		"take it out with ledger access remove Kim, which makes a new project key on an encrypted record, so their key opens nothing recorded after; then run the command again"
}

// A grant on a branch cut before Kim left, merged after, leaves Kim's
// access file beside the mark: no change of access locks a new ring for it.
func TestEveryChangeOfAccessRefusesTheAccessFileOrRequestOfOneWhoHasLeft(t *testing.T) {
	revoke := func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Revoke(ctx, p, held, sam)
		return err
	}
	changes := map[string]act{"add": add("Sam", newIdentity(t).Recipient().String()), "remove": remove("Sam"), "rotate": rotate, "revoke": revoke}
	files := map[string]string{"an access file": kimID, "a request for access": kimID + ".request"}
	for change, act := range changes {
		for kind, name := range files {
			t.Run(change+" beside "+kind, func(t *testing.T) {
				e := newEncryptedWorld(t)
				e.lock(t, samID, newIdentity(t).Recipient().String())
				if change == "add" {
					removeFile(t, filepath.Join(e.root, ".ledger", "access", samID))
				}
				e.kimLeft(t)
				writeFile(t, filepath.Join(e.root, ".ledger", "access", name), "recipient: "+newIdentity(t).Recipient().String()+"\n")
				if kind == "an access file" {
					e.lock(t, name, newIdentity(t).Recipient().String())
				}
				before := e.accessFiles(t)

				err := act(t.Context(), e.access(), e.project(t), e.held())

				why, fix := kimsRefused(".ledger/access/"+name, kind)
				if err == nil || err.Error() != why || fixOf(err) != fix {
					t.Errorf("%s = %v, fix %q; want %q, fix %q", change, err, fixOf(err), why, fix)
				}
				if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
					t.Errorf("%s, refused, changed .ledger/access, or ran %q; want nothing changed", change, ran(e.git))
				}
			})
		}
	}
}

// Encryption turned off keeps each access file cut to its public key; one
// of someone who has left gets no new ring when it is turned on again.
func TestEnableRefusesTheKeptAccessFileOfOneWhoHasLeft(t *testing.T) {
	w := newWorld(t)
	w.turnedOff(t)
	lee := w.newKey(t, "lee")
	w.keep(t, leeID, lee.Recipient())
	w.keep(t, kimID, newIdentity(t).Recipient().String())
	w.kimLeft(t)

	_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

	why, fix := kimsRefused(".ledger/access/"+kimID, "an access file")
	if err == nil || err.Error() != why || fixOf(err) != fix {
		t.Errorf("Enable(), Kim's access file kept, Kim having left = %v, fix %q; want %q, fix %q", err, fixOf(err), why, fix)
	}
}

func TestRemoveTakesTheRequestAloneOfOneWhoHasLeftAndMakesANewKey(t *testing.T) {
	e := newEncryptedWorld(t)
	e.kimLeft(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID+".request"), "recipient: "+newIdentity(t).Recipient().String()+"\n")

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Kim")

	if err != nil || got.Removed != kimID || !got.Declined || got.Key == "" || !slices.Equal(got.Locked, []record.Person{leeID}) {
		t.Errorf("Remove(Kim), Kim's request alone, Kim having left = %+v, %v; want the request removed, a new key, and Lee locked again", got, err)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", kimID+".request")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Kim's request after Remove(Kim): %v, want it gone", err)
	}
}

func TestRemoveOfOneWhoHasLeftHoldingNothingIsRefused(t *testing.T) {
	e := newEncryptedWorld(t)
	e.kimLeft(t)
	before := e.accessFiles(t)

	_, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Kim")

	if want := "Kim has no access to take away: there's neither .ledger/access/" + kimID + " nor .ledger/access/" + kimID + ".request"; err == nil || err.Error() != want {
		t.Errorf("Remove(Kim), Kim holding nothing = %v, want %q", err, want)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
		t.Errorf("Remove(Kim), refused, changed .ledger/access, or ran %q; want nothing changed", ran(e.git))
	}
}

// On a record kept plain, leaving takes the files encryption turned off
// kept, so turning it on again locks nothing for them; it makes no key, as
// no ring locks anything until then.
func TestRevokeAndRemoveOnAPlainRecordTakeTheKeptFilesMakingNoKey(t *testing.T) {
	takes := map[string]func(encryption.Access, *world) (encryption.Changed, error){
		"revoke": func(a encryption.Access, w *world) (encryption.Changed, error) {
			return a.Revoke(t.Context(), w.project(t), nil, kim)
		},
		"remove": func(a encryption.Access, w *world) (encryption.Changed, error) {
			w.kimLeft(t)
			return a.Remove(t.Context(), w.project(t), nil, "Kim")
		},
	}
	for name, take := range takes {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.turnedOff(t)
			w.git.Stdout(stageAccess, "")
			w.keep(t, leeID, newIdentity(t).Recipient().String())
			w.keep(t, kimID, newIdentity(t).Recipient().String())
			w.keep(t, kimID+".request", newIdentity(t).Recipient().String())

			got, err := take(encryption.Access{Git: staging{w}, Now: func() time.Time { return made }}, w)

			if err != nil || got.Removed != kimID || !got.Answered || got.Key != "" || len(got.Locked) != 0 {
				t.Errorf("%s(Kim) on a plain record = %+v, %v; want Kim's access file and request removed, and no key made", name, got, err)
			}
			for _, file := range []string{kimID, kimID + ".request"} {
				if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access", file)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf(".ledger/access/%s after %s(Kim): %v, want it gone", file, name, err)
				}
			}
			if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access", leeID)); err != nil {
				t.Errorf("Lee's access file after %s(Kim): %v, want it kept", name, err)
			}
		})
	}
}

func TestRevokeOnAPlainRecordHoldingNothingOfTheirsChangesNothing(t *testing.T) {
	w := newWorld(t)

	got, err := encryption.Access{Git: staging{w}, Now: func() time.Time { return made }}.Revoke(t.Context(), w.project(t), nil, kim)

	if err != nil || got.Any() || adds(w.git) {
		t.Errorf("Revoke(Kim) on a plain record with no access files = %+v, %v, running %q; want nothing changed", got, err, ran(w.git))
	}
}

func TestWaitingLeavesOutTheRequestOfOneWhoHasLeftWhichListShows(t *testing.T) {
	e := newEncryptedWorld(t)
	e.ask(t, newIdentity(t).Recipient().String())
	e.kimLeft(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID+".request"), "recipient: "+newIdentity(t).Recipient().String()+"\n")

	waiting, err := e.access().Waiting(t.Context(), e.project(t))
	if want := []record.Person{samID}; err != nil || !slices.Equal(waiting, want) {
		t.Errorf("Waiting() = %v, %v; want %v: Kim has left", waiting, err, want)
	}
	listed, err := e.access().List(t.Context(), e.project(t))
	if err != nil || len(listed) != 3 || listed[1].Person != kimID {
		t.Errorf("List() = %+v, %v; want Lee's, Kim's and Sam's, Kim's shown until taken away", listed, err)
	}
}

// removeFile removes the file at path.
func removeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

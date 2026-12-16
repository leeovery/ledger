package encryption_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/record"
)

// The people of the encrypted worlds these tests ask for access in, by id.
const (
	leeID = "p4tq8n"
	samID = "p8nbdy"
)

// stageSamsRequest is how Sam's access file, named for Sam's id, is staged.
const stageSamsRequest = "add -- :(top,literal).ledger/access/" + samID

// newPeopleWorld is an encrypted world whose people are Lee and Sam, by id,
// at this Ledger's format, Lee's key in the keys folder and the ring locked
// for it.
func newPeopleWorld(t *testing.T) *encryptedWorld {
	t.Helper()
	e := newEncryptedWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger.toml"), fmt.Sprintf(
		"format = %d\nencrypt = true\n\n[[people]]\nid = %q\nname = \"Lee\"\n\n[[people]]\nid = %q\nname = \"Sam\"\n",
		record.Format, leeID, samID))
	e.git.Stdout(stageSamsRequest, "")
	return e
}

// asked is a recipient that notes it was asked, giving key.
func asked(key string, was *bool) func() (string, error) {
	return func() (string, error) {
		*was = true
		return key, nil
	}
}

func TestRequestWritesThePersonsAccessFileHoldingOnlyTheirPublicKeyAndStagesIt(t *testing.T) {
	e := newPeopleWorld(t)
	e.keys = nil
	sam := newIdentity(t).Recipient().String()
	var was bool

	got, err := e.access().Request(t.Context(), e.project(t), e.held(), samID, asked(sam, &was))

	if err != nil || got != encryption.RequestedMade || !was {
		t.Fatalf("Request(Sam) = %v, %v, asked %v; want the request made, the key asked for", got, err, was)
	}
	if text := e.read(t, ".ledger/access/"+samID); text != "recipient: "+sam+"\n" {
		t.Errorf("access/%s reads %q, want only Sam's public key", samID, text)
	}
	if !slices.Contains(ran(e.git), stageSamsRequest) {
		t.Errorf("Request(Sam) ran %q, want %q", ran(e.git), stageSamsRequest)
	}
}

func TestRequestWritesNothingAndAsksNoKeyWhereNoneIsNeeded(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, e *encryptedWorld)
		want    encryption.Requested
	}{
		{
			name:    "a key here opens the record",
			arrange: func(*testing.T, *encryptedWorld) {},
			want:    encryption.RequestedHeld,
		},
		{
			name: "the person has asked already",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.keys = nil
				writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), "recipient: "+newIdentity(t).Recipient().String()+"\n")
			},
			want: encryption.RequestedAlready,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			tt.arrange(t, e)
			before := e.accessFiles(t)
			var was bool

			got, err := e.access().Request(t.Context(), e.project(t), e.held(), samID, asked("age1pq1x", &was))

			if err != nil || got != tt.want || was {
				t.Errorf("Request(Sam) = %v, %v, asked %v; want %v, no key asked for", got, err, was, tt.want)
			}
			if after := e.accessFiles(t); len(after) != len(before) || adds(e.git) {
				t.Errorf("Request(Sam) changed .ledger/access, or staged it: %d files, want %d", len(after), len(before))
			}
		})
	}
}

func TestGrantLocksTheRingForTheKeyThePersonsRequestHolds(t *testing.T) {
	e := newPeopleWorld(t)
	sam := newIdentity(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), "recipient: "+sam.Recipient().String()+"\n")

	got, err := e.access().Grant(t.Context(), e.project(t), e.held(), record.Named[record.Person]{ID: samID, Name: "Sam"})
	if err != nil {
		t.Fatalf("Grant(Sam) error = %v", err)
	}

	if ring := e.opens(t, samID, sam); !slices.Equal(keyIDs(ring), keyIDs(e.ring)) {
		t.Errorf("Sam's key opens %v, want the ring as it was, %v", keyIDs(ring), keyIDs(e.ring))
	}
	if !slices.Equal(got.Locked, []string{samID}) || !slices.Contains(ran(e.git), stageSamsRequest) {
		t.Errorf("Grant(Sam) = %+v, ran %q; want Sam's file locked and staged", got, ran(e.git))
	}
}

func TestGrantRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, e *encryptedWorld)
		want    string
	}{
		{
			name:    "Sam hasn't asked",
			arrange: func(*testing.T, *encryptedWorld) {},
			want:    "Sam hasn't asked for access: there's no .ledger/access/" + samID,
		},
		{
			name: "Sam has access",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.lock(t, samID, newIdentity(t).Recipient().String())
			},
			want: "Sam has access already: .ledger/access/" + samID + " locks the ring",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			tt.arrange(t, e)
			before := e.accessFiles(t)

			_, err := e.access().Grant(t.Context(), e.project(t), e.held(), record.Named[record.Person]{ID: samID, Name: "Sam"})

			if err == nil || err.Error() != tt.want {
				t.Errorf("Grant(Sam) error = %v, want %q", err, tt.want)
			}
			if after := e.accessFiles(t); len(after) != len(before) || adds(e.git) {
				t.Errorf("Grant(Sam) that was refused changed .ledger/access, or staged it")
			}
		})
	}
}

func TestWaitingNamesEachPersonWhoseAccessFileAsksAndNoOneElse(t *testing.T) {
	e := newPeopleWorld(t)
	asking := "recipient: " + newIdentity(t).Recipient().String() + "\n"
	writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), asking)
	// A file named for a key, not a person, as access add NAME KEY writes.
	writeFile(t, filepath.Join(e.root, ".ledger", "access", "laptop"), asking)
	if err := os.Remove(filepath.Join(e.root, ".ledger", "access", "lee")); err != nil {
		t.Fatal(err)
	}
	e.lock(t, leeID, e.lee.Recipient())

	got, err := e.access().Waiting(e.project(t))

	if want := []record.Person{samID}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Waiting() = %v, %v; want %v: Sam asks, Lee has access, and laptop is no person", got, err, want)
	}
}

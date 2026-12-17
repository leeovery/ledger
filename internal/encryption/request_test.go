package encryption_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/record"
)

func fixOf(err error) string {
	if f, ok := errors.AsType[interface {
		error
		Fix() string
	}](err); ok {
		return f.Fix()
	}
	return ""
}

// stageSamsRequest is how Sam's request is staged, and stageSamsGrant how
// granting it stages it and Sam's access file, as git mv does.
const (
	stageSamsRequest = "add -- :(top,literal).ledger/access/" + samID + ".request"
	stageSamsGrant   = "add -- :(top,literal).ledger/access/" + samID + ".request :(top,literal).ledger/access/" + samID
)

// sam is Sam, by id and name.
var sam = record.Named[record.Person]{ID: samID, Name: "Sam"}

// ask writes Sam's request, holding recipient alone, as join leaves it.
func (e *encryptedWorld) ask(t *testing.T, recipient string) {
	t.Helper()
	writeFile(t, filepath.Join(e.root, ".ledger", "access", samID+".request"), "recipient: "+recipient+"\n")
}

func TestRequestWritesThePersonsRequestHoldingOnlyTheirPublicKeyAndStagesIt(t *testing.T) {
	e := newEncryptedWorld(t)
	e.git.Stdout(stageSamsRequest, "")
	key := newIdentity(t).Recipient().String()

	if err := e.access().Request(t.Context(), e.project(t), samID, key); err != nil {
		t.Fatalf("Request(Sam) error = %v", err)
	}

	if text := e.read(t, ".ledger/access/"+samID+".request"); text != "recipient: "+key+"\n" {
		t.Errorf("access/%s.request reads %q, want only Sam's public key", samID, text)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("access/%s after Request(Sam): %v, want no access file", samID, err)
	}
	if !slices.Contains(ran(e.git), stageSamsRequest) {
		t.Errorf("Request(Sam) ran %q, want %q", ran(e.git), stageSamsRequest)
	}
}

func TestAskingFindsWhetherARequestIsNeededAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, e *encryptedWorld) keys.Held // the keys the machine holds
		want    encryption.Requested
	}{
		{
			name:    "a key here opens the record",
			arrange: func(_ *testing.T, e *encryptedWorld) keys.Held { return keys.Held{Keys: []keys.Key{e.lee}} },
			want:    encryption.RequestedHeld,
		},
		{
			name: "the person's access file is for a key here",
			arrange: func(t *testing.T, e *encryptedWorld) keys.Held {
				t.Helper()
				k := e.newKey(t, "laptop")
				writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), "recipient: "+k.Recipient()+"\n")
				return keys.Held{Keys: []keys.Key{k}}
			},
			want: encryption.RequestedHeld,
		},
		{
			name: "the person has asked already, with a key here",
			arrange: func(t *testing.T, e *encryptedWorld) keys.Held {
				t.Helper()
				k := e.newKey(t, "laptop")
				e.ask(t, k.Recipient())
				return keys.Held{Keys: []keys.Key{k}}
			},
			want: encryption.RequestedAlready,
		},
		{
			name: "the person has asked already, in a merge that left access files in conflict",
			arrange: func(t *testing.T, e *encryptedWorld) keys.Held {
				t.Helper()
				k := e.newKey(t, "laptop")
				e.ask(t, k.Recipient())
				e.accessInConflict(t)
				return keys.Held{Keys: []keys.Key{k}}
			},
			want: encryption.RequestedAlready,
		},
		{
			name: "the person has neither, though another has asked",
			arrange: func(t *testing.T, e *encryptedWorld) keys.Held {
				t.Helper()
				writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID+".request"), "recipient: "+newIdentity(t).Recipient().String()+"\n")
				return keys.Held{}
			},
			want: encryption.RequestedNeeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			held := tt.arrange(t, e)
			before := e.accessFiles(t)

			got, err := e.access().Asking(t.Context(), e.project(t), held, sam)

			if err != nil || got != tt.want {
				t.Errorf("Asking(Sam) = %v, %v; want %v", got, err, tt.want)
			}
			if after := e.accessFiles(t); !maps.Equal(after, before) || adds(e.git) {
				t.Errorf("Asking(Sam) changed .ledger/access, or staged it: %d files, want the %d as they were", len(after), len(before))
			}
		})
	}
}

func TestAskingRefusesAPersonWhoseAccessFileOrRequestIsForAKeyElsewhere(t *testing.T) {
	const fix = "bring that key to this machine, into your keys folder, as each person keeps one key; ledger key list on the other machine names it"
	tests := []struct {
		name    string
		arrange func(t *testing.T, e *encryptedWorld)
		want    string
	}{
		{
			name: "an access file locking the ring",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.lock(t, samID, newIdentity(t).Recipient().String())
			},
			want: "Sam has access already: .ledger/access/" + samID + " locks the ring for a key on another machine, and no key here opens it",
		},
		{
			name: "a request",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.ask(t, newIdentity(t).Recipient().String())
			},
			want: "Sam has asked for access already, from another machine: .ledger/access/" + samID + ".request holds the public key of a key there, and no key here is it",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			tt.arrange(t, e)

			_, err := e.access().Asking(t.Context(), e.project(t), keys.Held{Keys: []keys.Key{e.newKey(t, "laptop")}}, sam)

			if err == nil || err.Error() != tt.want || fixOf(err) != fix {
				t.Errorf("Asking(Sam) = %v, fix %q; want %q, fix %q", err, fixOf(err), tt.want, fix)
			}
		})
	}
}

func TestGrantRenamesTheRequestToTheAccessFileLockingTheRingForItsKey(t *testing.T) {
	e := newEncryptedWorld(t)
	e.git.Stdout(stageSamsGrant, "")
	sam := newIdentity(t)
	e.ask(t, sam.Recipient().String())

	got, err := e.access().Grant(t.Context(), e.project(t), e.held(), "Sam")
	if err != nil {
		t.Fatalf("Grant(Sam) error = %v", err)
	}

	if ring := e.opens(t, samID, sam); !slices.Equal(keyIDs(ring), keyIDs(e.ring)) {
		t.Errorf("Sam's key opens %v, want the ring as it was, %v", keyIDs(ring), keyIDs(e.ring))
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID+".request")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sam's request after Grant(Sam): %v, want it gone, renamed to the access file", err)
	}
	if !slices.Equal(got.Locked, []record.Holder{samID}) || !got.Granted || !slices.Contains(ran(e.git), stageSamsGrant) {
		t.Errorf("Grant(Sam) = %+v, ran %q; want Sam's request granted, and both its paths staged", got, ran(e.git))
	}
}

func TestGrantRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		who     string
		arrange func(t *testing.T, e *encryptedWorld)
		want    string
		wantFix string
	}{
		{
			name:    "Sam hasn't asked",
			who:     "Sam",
			arrange: func(*testing.T, *encryptedWorld) {},
			want:    "Sam hasn't asked for access: there's no .ledger/access/" + samID + ".request",
			wantFix: "Sam joins with ledger join --name Sam on their own machine, which asks for it, and commits and pushes; or give their public key, with ledger access add Sam KEY",
		},
		{
			name: "Sam has access",
			who:  "Sam",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.lock(t, samID, newIdentity(t).Recipient().String())
			},
			want: "Sam has access already: .ledger/access/" + samID + " is theirs, and a person keeps one access file",
		},
		{
			name:    "Claude",
			who:     "claude",
			arrange: func(*testing.T, *encryptedWorld) {},
			want:    "no access is given to Claude, who works in a person's session, with their key",
		},
		{
			name:    "someone not yet one of the people",
			who:     "Pat",
			arrange: func(*testing.T, *encryptedWorld) {},
			want:    "Pat isn't one of the people, and access is given only to one of them",
			wantFix: "Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			tt.arrange(t, e)
			before := e.accessFiles(t)

			_, err := e.access().Grant(t.Context(), e.project(t), e.held(), tt.who)

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Grant(%s) = %v, fix %q; want %q, fix %q", tt.who, err, fixOf(err), tt.want, tt.wantFix)
			}
			if after := e.accessFiles(t); !maps.Equal(after, before) || adds(e.git) {
				t.Errorf("Grant(%s) that was refused changed .ledger/access, or staged it", tt.who)
			}
		})
	}
}

func TestWaitingNamesEachPersonWithARequestAndNoOneElse(t *testing.T) {
	e := newEncryptedWorld(t)
	e.ask(t, newIdentity(t).Recipient().String())
	e.lock(t, kimID, newIdentity(t).Recipient().String())

	got, err := e.access().Waiting(e.project(t))

	if want := []record.Person{samID}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Waiting() = %v, %v; want %v: Sam asks, and Lee and Kim have access", got, err, want)
	}
}

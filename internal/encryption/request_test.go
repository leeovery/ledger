package encryption_test

import (
	"errors"
	"fmt"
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
	writeFile(t, filepath.Join(e.root, ".ledger.toml"), fmt.Sprintf("format = %d\nencrypt = true\n", record.Format))
	writeFile(t, filepath.Join(e.root, ".ledger", "people.toml"), fmt.Sprintf(
		"people = [\n  { id = %q, name = \"Lee\" },\n  { id = %q, name = \"Sam\" },\n]\n", leeID, samID))
	e.git.Stdout(stageSamsRequest, "")
	return e
}

// sam is Sam, by id and name.
var sam = record.Named[record.Person]{ID: samID, Name: "Sam"}

func TestRequestWritesThePersonsAccessFileHoldingOnlyTheirPublicKeyAndStagesIt(t *testing.T) {
	e := newPeopleWorld(t)
	key := newIdentity(t).Recipient().String()

	if err := e.access().Request(t.Context(), e.project(t), samID, key); err != nil {
		t.Fatalf("Request(Sam) error = %v", err)
	}

	if text := e.read(t, ".ledger/access/"+samID); text != "recipient: "+key+"\n" {
		t.Errorf("access/%s reads %q, want only Sam's public key", samID, text)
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
			name: "the person has asked already, with a key here",
			arrange: func(t *testing.T, e *encryptedWorld) keys.Held {
				t.Helper()
				k := e.newKey(t, "laptop")
				writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), "recipient: "+k.Recipient()+"\n")
				return keys.Held{Keys: []keys.Key{k}}
			},
			want: encryption.RequestedAlready,
		},
		{
			name:    "the person has no access file",
			arrange: func(*testing.T, *encryptedWorld) keys.Held { return keys.Held{} },
			want:    encryption.RequestedNeeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			held := tt.arrange(t, e)
			before := e.accessFiles(t)

			got, err := e.access().Asking(e.project(t), held, sam)

			if err != nil || got != tt.want {
				t.Errorf("Asking(Sam) = %v, %v; want %v", got, err, tt.want)
			}
			if after := e.accessFiles(t); len(after) != len(before) || adds(e.git) {
				t.Errorf("Asking(Sam) changed .ledger/access, or staged it: %d files, want %d", len(after), len(before))
			}
		})
	}
}

func TestAskingRefusesAPersonWhoseAccessFileIsForAKeyElsewhere(t *testing.T) {
	const fix = "bring that key to this machine, into your keys folder, as each person keeps one key and one access file; ledger key list on the other machine names it"
	tests := []struct {
		name    string
		arrange func(t *testing.T, e *encryptedWorld)
		want    string
	}{
		{
			name: "locking the ring",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				e.lock(t, samID, newIdentity(t).Recipient().String())
			},
			want: "Sam has access already: .ledger/access/" + samID + " locks the ring for a key on another machine, and no key here opens it",
		},
		{
			name: "asking for access",
			arrange: func(t *testing.T, e *encryptedWorld) {
				t.Helper()
				writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), "recipient: "+newIdentity(t).Recipient().String()+"\n")
			},
			want: "Sam has asked for access already, from another machine: .ledger/access/" + samID + " holds the public key of a key there, and no key here is it",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			tt.arrange(t, e)

			_, err := e.access().Asking(e.project(t), keys.Held{Keys: []keys.Key{e.newKey(t, "laptop")}}, sam)

			if err == nil || err.Error() != tt.want || fixOf(err) != fix {
				t.Errorf("Asking(Sam) = %v, fix %q; want %q, fix %q", err, fixOf(err), tt.want, fix)
			}
		})
	}
}

func TestNamedForFindsAFileNamedForThePersonHoldingAKeyHere(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]bool // the access files there, by name: whether a key here is theirs
		want  string
	}{
		{"named for them, for a key here", map[string]bool{"sam": true}, "sam"},
		{"named for them, for a key elsewhere", map[string]bool{"sam": false}, ""},
		{"named by their id already", map[string]bool{"sam": true, samID: true}, ""},
		{"none named for them", map[string]bool{"desk": true}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			k := e.newKey(t, "laptop")
			for name, here := range tt.files {
				recipient := newIdentity(t).Recipient().String()
				if here {
					recipient = k.Recipient()
				}
				writeFile(t, filepath.Join(e.root, ".ledger", "access", name), "recipient: "+recipient+"\n")
			}

			got, err := e.access().NamedFor(e.project(t), keys.Held{Keys: []keys.Key{k}}, sam)

			if err != nil || got != tt.want {
				t.Errorf("NamedFor(Sam) = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestRenameNamesTheFileByThePersonsIDAndStagesBoth(t *testing.T) {
	e := newPeopleWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", "Sam"), "recipient: age1pq1x\n")
	e.git.Stdout("add -- :(top,literal).ledger/access/Sam :(top,literal).ledger/access/"+samID, "")

	if err := e.access().Rename(t.Context(), e.project(t), "Sam", samID); err != nil {
		t.Fatalf("Rename() error = %v", err)
	}

	if got := e.read(t, ".ledger/access/"+samID); got != "recipient: age1pq1x\n" {
		t.Errorf("access/%s reads %q, want what access/Sam held", samID, got)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", "Sam")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("access/Sam after Rename(): %v, want it gone", err)
	}
}

func TestFileOfIsThePersonsFileByIDThenByName(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{"by id", []string{"Sam", samID}, samID},
		{"by name, given before they joined", []string{"sam"}, "sam"},
		{"neither", []string{"desk"}, samID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newPeopleWorld(t)
			for _, f := range tt.files {
				writeFile(t, filepath.Join(e.root, ".ledger", "access", f), "recipient: "+newIdentity(t).Recipient().String()+"\n")
			}

			if got, err := e.access().FileOf(e.project(t), sam); err != nil || got != tt.want {
				t.Errorf("FileOf(Sam) = %q, %v; want %q", got, err, tt.want)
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

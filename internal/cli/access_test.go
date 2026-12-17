package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/access"
)

// accessListJSON is what access list --json prints, as a script reads it.
type accessListJSON struct {
	AccessFiles []accessFileJSON `json:"access_files"`
}

type accessFileJSON struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	LocksRing bool   `json:"locks_ring"`
}

func TestAccessListAsJSONGivesEachFilesNamePublicKeyAndWhetherItLocksTheRing(t *testing.T) {
	l := encryptedAndSetUp(t)
	leesKey, daliasKey := publicKey(t), publicKey(t)
	locked, err := access.Lock(ringOf(t), leesKey)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
	write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+daliasKey+"\n")

	code, stdout, stderr := l.run(t.Context(), "", "access", "list", "--json")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger access list --json = %d, stderr %q; want 0 and nothing", code, stderr)
	}
	got := decodeJSON[accessListJSON](t, stdout).AccessFiles
	want := []accessFileJSON{
		{Name: lee, PublicKey: leesKey, LocksRing: true},
		{Name: dalia + ".request", PublicKey: daliasKey, LocksRing: false},
	}
	if len(got) != len(want) {
		t.Fatalf("ledger access list --json gives %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ledger access list --json gives access file %d as %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAccessListAsJSONGivesNoAccessFilesWhereThereAreNone(t *testing.T) {
	l := encryptedAndSetUp(t)

	code, stdout, stderr := l.run(t.Context(), "", "access", "list", "--json")

	if want := `{"access_files":[]}` + "\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list --json with no access files = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestAccessListAsJSONRefusesARecordThatIsntEncryptedAsJSON(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "access", "list", "--json")

	want := `{"error":{"kind":"failed","message":"the record isn't encrypted: .ledger.toml doesn't set encrypt = true","fix":"turn encryption on first, with ledger encrypt on"}}` + "\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("ledger access list --json, not encrypted = %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, want)
	}
}

func TestAccessListNamesEachPersonsFileByTheirNameMarkingARequest(t *testing.T) {
	l := encryptedAndSetUp(t)
	key := publicKey(t)
	locked, err := access.Lock(ringOf(t), key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
	write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+key+"\n")

	code, stdout, stderr := l.run(t.Context(), "", "access", "list")

	want := "Lee " + key + "\nDalia " + key + " (a request for access, which only ledger access add NAME grants)\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestAccessListRefusesAFileNamedForNoOne(t *testing.T) {
	l := encryptedAndSetUp(t)
	write(t, filepath.Join(l.root, ".ledger", "access", "build"), "recipient: "+publicKey(t)+"\n")

	code, stdout, stderr := l.run(t.Context(), "", "access", "list")

	want := "ledger: .ledger/access/build names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request\n" +
		"fix: take it out with git rm .ledger/access/build, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them; then run the command again\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger access list with access/build = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func TestAccessAddRefusesClaudeAContactAndSomeoneNotOneOfThePeopleAndWritesNothing(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"Claude, by name", []string{"claude"}, "ledger: no access is given to Claude, who works in a person's session, with their key\n"},
		{"Claude, with a key", []string{"Claude", "age1pq1x"}, "ledger: no access is given to Claude, who works in a person's session, with their key\n"},
		{"a contact, by name", []string{"counsel"}, "ledger: counsel is a contact, outside Ledger, who holds no access: give it to one of the people\n"},
		{"a contact, with a key", []string{"Counsel", "age1pq1x"}, "ledger: Counsel is a contact, outside Ledger, who holds no access: give it to one of the people\n"},
		{
			"someone not yet one of the people, with a key", []string{"Pat", "age1pq1x"},
			"ledger: Pat isn't one of the people, and access is given only to one of them\n" +
				"fix: Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := encryptedAndSetUp(t)

			code, stdout, stderr := l.run(t.Context(), "", append([]string{"access", "add"}, tt.args...)...)

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger access add %v = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, tt.want)
			}
			if files, _ := os.ReadDir(filepath.Join(l.root, ".ledger", "access")); len(files) != 0 {
				t.Errorf("ledger access add %v that was refused wrote %d access files", tt.args, len(files))
			}
		})
	}
}

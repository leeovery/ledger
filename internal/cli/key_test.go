package cli_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/keys"
)

func TestKeyListGivesEachKeysNameAndPublicKeyAndSaysWhatItSkipped(t *testing.T) {
	l := newLedger(t)
	laptop, err := l.keys.New("laptop")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(string(l.keys), "notes.txt"), "not a key\n")
	given, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	l.given = keys.Given(given.String())

	code, stdout, stderr := l.run(t.Context(), "", "key", "list")

	want := "laptop " + laptop.Recipient() + "\nLEDGER_KEY " + given.Recipient().String() + "\n"
	if code != 0 || stdout != want {
		t.Errorf("ledger key list = %d, stdout %q; want 0 and %q", code, stdout, want)
	}
	if !strings.HasPrefix(stderr, "ledger: skipped notes.txt in the keys folder, "+string(l.keys)+": ") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("ledger key list said %q on stderr, want notes.txt named as skipped, with why", stderr)
	}
}

func TestKeyListSaysWhereThereIsNoKey(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "key", "list")

	want := "ledger: there's no key in the keys folder, " + string(l.keys) + ": make one with ledger key new NAME\n"
	if code != 0 || stdout != "" || stderr != want {
		t.Errorf("ledger key list with no keys = %d, stdout %q, stderr %q; want 0, nothing and %q", code, stdout, stderr, want)
	}
}

// keyListJSON is what key list --json prints, as a script reads it.
type keyListJSON struct {
	Keys []struct {
		Name      string `json:"name"`
		PublicKey string `json:"public_key"`
	} `json:"keys"`
}

func TestKeyListAsJSONGivesEachKeysNameAndPublicKey(t *testing.T) {
	l := newLedger(t)
	laptop, err := l.keys.New("laptop")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(string(l.keys), "notes.txt"), "not a key\n")
	given, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	l.given = keys.Given(given.String())

	code, stdout, stderr := l.run(t.Context(), "", "key", "list", "--json")

	if code != 0 || !strings.HasPrefix(stderr, "ledger: skipped notes.txt in the keys folder, ") {
		t.Fatalf("ledger key list --json = %d, stderr %q; want 0 and notes.txt named as skipped", code, stderr)
	}
	got := decodeJSON[keyListJSON](t, stdout)
	var names, public []string
	for _, k := range got.Keys {
		names, public = append(names, k.Name), append(public, k.PublicKey)
	}
	if want := []string{"laptop", "LEDGER_KEY"}; !slices.Equal(names, want) {
		t.Errorf("ledger key list --json names %q, want %q", names, want)
	}
	if want := []string{laptop.Recipient(), given.Recipient().String()}; !slices.Equal(public, want) {
		t.Errorf("ledger key list --json gives the public keys %q, want %q", public, want)
	}
}

func TestKeyListAsJSONGivesNoKeysForAnEmptyKeysFolder(t *testing.T) {
	l := newLedger(t)
	if err := os.MkdirAll(string(l.keys), 0o700); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := l.run(t.Context(), "", "key", "list", "--json")

	wantErr := "ledger: there's no key in the keys folder, " + string(l.keys) + ": make one with ledger key new NAME\n"
	if want := `{"keys":[]}` + "\n"; code != 0 || stdout != want || stderr != wantErr {
		t.Errorf("ledger key list --json with no keys = %d, stdout %q, stderr %q; want 0, %q and %q", code, stdout, stderr, want, wantErr)
	}
}

func TestKeyNewMakesAKeyAndSetsTheMachineUp(t *testing.T) {
	l := newLedger(t)
	process := "'" + l.binary + "' filter"
	l.git.Exit(globalRead, 1)
	for key, value := range map[string]string{"filter.ledger.process": process, "filter.ledger.required": "true", "diff.ledger.textconv": "cat"} {
		l.git.Stdout("config --global --replace-all "+key+" "+value, "")
	}

	code, stdout, stderr := l.run(t.Context(), "", "key", "new", "laptop")

	held, err := l.keys.Read("")
	if err != nil || len(held.Keys) != 1 || held.Keys[0].Name() != "laptop" {
		t.Fatalf("the keys folder holds %v, %v; want laptop", held.Keys, err)
	}
	want := "made the key laptop, at " + filepath.Join(string(l.keys), "laptop") + "\n" +
		"its public key, to give to whoever gives you access to a record:\n" +
		held.Keys[0].Recipient() + "\n" +
		"keep a copy of the key itself somewhere safe: a password manager is a good place for it\n" +
		"set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger key new laptop = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestKeyNewMakesNoKeyWhereGitWouldRunAnotherLedgersFilter(t *testing.T) {
	l := newLedger(t)
	l.binary = ""

	code, stdout, stderr := l.run(t.Context(), "", "key", "new", "laptop")

	want := "ledger: ledger isn't on the PATH, so the filter Ledger sets in the global git config would have nothing to call, and it set nothing there\n" +
		"fix: put ledger on the PATH, then run the command again\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger key new with no ledger on the PATH = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(string(l.keys)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the keys folder after a refused key new: %v, want none made", err)
	}
}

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
	given := newIdentity(t)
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

// newIdentity is a new key.
func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// publicKey is the public half of a new key.
func publicKey(t *testing.T) string {
	t.Helper()
	return newIdentity(t).Recipient().String()
}

// keyListJSON is what key list --json prints, as a script reads it.
type keyListJSON struct {
	Keys []keyJSON `json:"keys"`
}

type keyJSON struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
}

// errorJSON is the document a command prints for its failure with --json.
type errorJSON struct {
	Error struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
		Fix     string `json:"fix"`
	} `json:"error"`
}

func TestKeyListAsJSONGivesEachKeysNameAndPublicKey(t *testing.T) {
	l := newLedger(t)
	laptop, err := l.keys.New("laptop")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(string(l.keys), "notes.txt"), "not a key\n")
	given := newIdentity(t)
	l.given = keys.Given(given.String())

	code, stdout, stderr := l.run(t.Context(), "", "key", "list", "--json")

	if code != 0 || !strings.HasPrefix(stderr, "ledger: skipped notes.txt in the keys folder, ") {
		t.Fatalf("ledger key list --json = %d, stderr %q; want 0 and notes.txt named as skipped", code, stderr)
	}
	got := decodeJSON[keyListJSON](t, stdout).Keys
	want := []keyJSON{
		{Name: "laptop", PublicKey: laptop.Recipient()},
		{Name: "LEDGER_KEY", PublicKey: given.Recipient().String()},
	}
	if !slices.Equal(got, want) {
		t.Errorf("ledger key list --json gives %+v, want %+v", got, want)
	}
}

func TestKeyListAsJSONRefusesALedgerKeyThatIsntAKeyAsJSON(t *testing.T) {
	l := newLedger(t)
	l.given = keys.Given("not a key")

	code, stdout, stderr := l.run(t.Context(), "", "key", "list", "--json")

	if code != 1 || stderr != "" {
		t.Fatalf("ledger key list --json with a bad LEDGER_KEY = %d, stderr %q; want 1 and nothing", code, stderr)
	}
	got := decodeJSON[errorJSON](t, stdout).Error
	wantMessage := "LEDGER_KEY isn't a key Ledger can use: "
	wantFix := "set LEDGER_KEY to the whole of a key file ledger key new made, or unset it"
	if got.Kind != "failed" || !strings.HasPrefix(got.Message, wantMessage) || got.Fix != wantFix {
		t.Errorf("ledger key list --json with a bad LEDGER_KEY gives %+v; want kind failed, a message starting %q and the fix %q", got, wantMessage, wantFix)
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

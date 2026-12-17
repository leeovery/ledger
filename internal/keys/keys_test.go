package keys_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/keys"
)

// classicKey is an age key that isn't post-quantum, made for these tests.
const classicKey = "AGE-SECRET-KEY-17XNWJR5LAT3JA08QLGZZQWW0VPYZULUV5Q23JFYRUSCV44LHTPPQ6WZET5"

// secretPart is a stretch of the key text's secret, well past the prefix
// every key of its kind shares.
func secretPart(key string) string { return key[30:60] }

func newKey(t *testing.T, f keys.Folder, name string) keys.Key {
	t.Helper()
	k, err := f.New(name)
	if err != nil {
		t.Fatalf("New(%q) error = %v", name, err)
	}
	return k
}

func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatalf("GenerateHybridIdentity() error = %v", err)
	}
	return id
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func names(held []keys.Key) []string {
	var out []string
	for _, k := range held {
		out = append(out, k.Name())
	}
	return out
}

func recipients(held []keys.Key) []string {
	var out []string
	for _, k := range held {
		out = append(out, k.Recipient())
	}
	return out
}

func TestReadGivesEveryKeyInTheFolderThenTheExtraOne(t *testing.T) {
	f := keys.Folder(t.TempDir())
	bob, alice := newKey(t, f, "bob"), newKey(t, f, "alice")
	extra := newIdentity(t)

	got, err := f.Read(keys.Given(extra.String()))

	if err != nil {
		t.Fatalf("Read(an extra key) error = %v", err)
	}
	if want := []string{"alice", "bob", ""}; !slices.Equal(names(got.Keys), want) {
		t.Errorf("Read(an extra key) names %q, want %q", names(got.Keys), want)
	}
	if want := []string{alice.Recipient(), bob.Recipient(), extra.Recipient().String()}; !slices.Equal(recipients(got.Keys), want) {
		t.Errorf("Read(an extra key) gave other keys than alice, bob and the extra one")
	}
}

func TestReadPassesOverDotFilesAndFolders(t *testing.T) {
	dir := t.TempDir()
	f := keys.Folder(dir)
	newKey(t, f, "alice")
	writeFile(t, filepath.Join(dir, ".DS_Store"), "not a key")
	if err := os.Mkdir(filepath.Join(dir, "old"), 0o700); err != nil {
		t.Fatal(err)
	}

	got, err := f.Read("")

	if want := []string{"alice"}; err != nil || !slices.Equal(names(got.Keys), want) || len(got.Skipped) != 0 {
		t.Errorf("Read() = %q, skipping %+v, %v; want %q, skipping nothing", names(got.Keys), got.Skipped, err, want)
	}
}

func TestReadOfAFolderThatDoesntExist(t *testing.T) {
	f := keys.Folder(filepath.Join(t.TempDir(), "keys"))
	extra := newIdentity(t)
	tests := []struct {
		name  string
		extra keys.Given
		want  []string
	}{
		{"gives no keys", "", nil},
		{"gives the extra key alone", keys.Given(extra.String()), []string{extra.Recipient().String()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.Read(tt.extra)

			if err != nil || !slices.Equal(recipients(got.Keys), tt.want) {
				t.Errorf("Read() of a missing folder = %d keys, %v; want %d", len(got.Keys), err, len(tt.want))
			}
		})
	}
}

func TestReadReadsAKeyFileWithComments(t *testing.T) {
	dir := t.TempDir()
	id := newIdentity(t)
	writeFile(t, filepath.Join(dir, "laptop"), "# created: 2026-12-15T21:00:00Z\n# public key: "+id.Recipient().String()+"\n"+id.String()+"\n")

	got, err := keys.Folder(dir).Read("")

	if want := []string{id.Recipient().String()}; err != nil || !slices.Equal(recipients(got.Keys), want) {
		t.Errorf("Read() of a key file with comments = %d keys, %v; want its key", len(got.Keys), err)
	}
}

func TestReadSkipsAFileThatIsntOneKeyAndKeepsTheOthers(t *testing.T) {
	one, two := newIdentity(t).String(), newIdentity(t).String()
	tests := []struct {
		name string
		file string
		text string
	}{
		{"a readme", "README", "# My keys\nThe laptop's key is " + one + "\n"},
		{"an editor's backup", "laptop~", one[:len(one)/2] + "\n"},
		{"a classic key", "old", classicKey + "\n"},
		{"two keys", "both", one + "\n" + two + "\n"},
		{"a key cut short", "cut", one[:len(one)-10] + "\n"},
		{"an empty file", "empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			f := keys.Folder(dir)
			good := newKey(t, f, "laptop")
			writeFile(t, filepath.Join(dir, tt.file), tt.text)

			got, err := f.Read("")

			if err != nil || !slices.Equal(recipients(got.Keys), []string{good.Recipient()}) {
				t.Fatalf("Read() beside %s = %q, %v; want laptop's key", tt.name, names(got.Keys), err)
			}
			if len(got.Skipped) != 1 || got.Skipped[0].Name != tt.file || got.Skipped[0].Err == nil {
				t.Fatalf("Read() beside %s skipped %+v, want %s and why", tt.name, got.Skipped, tt.file)
			}
			if why := got.Skipped[0].Err.Error(); strings.Contains(why, secretPart(one)) || strings.Contains(why, secretPart(classicKey)) || strings.Contains(why, "My keys") {
				t.Errorf("Read() beside %s gave the reason %q, want the file kept out of it", tt.name, why)
			}
		})
	}
}

func TestReadSkipsALinkToAFolder(t *testing.T) {
	dir := t.TempDir()
	f := keys.Folder(dir)
	good := newKey(t, f, "laptop")
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "elsewhere")); err != nil {
		t.Fatal(err)
	}

	got, err := f.Read("")

	if err != nil || !slices.Equal(recipients(got.Keys), []string{good.Recipient()}) {
		t.Fatalf("Read() beside a link to a folder = %q, %v; want laptop's key", names(got.Keys), err)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Name != "elsewhere" || got.Skipped[0].Err == nil {
		t.Errorf("Read() beside a link to a folder skipped %+v, want elsewhere and why", got.Skipped)
	}
}

func TestReadSkipsAFileItCantRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 0000")
	}
	dir := t.TempDir()
	f := keys.Folder(dir)
	good, locked := newKey(t, f, "laptop"), newKey(t, f, "locked")
	if err := os.Chmod(filepath.Join(dir, "locked"), 0); err != nil {
		t.Fatal(err)
	}

	got, err := f.Read("")

	if err != nil || !slices.Equal(recipients(got.Keys), []string{good.Recipient()}) {
		t.Fatalf("Read() beside a file it can't read = %q, %v; want laptop's key", names(got.Keys), err)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Name != "locked" || !errors.Is(got.Skipped[0].Err, fs.ErrPermission) {
		t.Errorf("Read() beside a file it can't read skipped %+v, want locked, for its permissions", got.Skipped)
	}
	if strings.Contains(got.Skipped[0].Err.Error(), secretPart(locked.Identity().String())) {
		t.Errorf("Read() gave the reason %q, want the key kept out of it", got.Skipped[0].Err)
	}
}

func TestReadTrimsTheExtraKey(t *testing.T) {
	extra := newIdentity(t)
	text := " \t" + extra.String() + "\n\n"

	got, err := keys.Folder(t.TempDir()).Read(keys.Given(text))

	if want := []string{extra.Recipient().String()}; err != nil || !slices.Equal(recipients(got.Keys), want) {
		t.Errorf("Read(the extra key between spaces) = %d keys, %v; want it", len(got.Keys), err)
	}
}

func TestReadRefusesAnExtraKeyThatIsntOne(t *testing.T) {
	_, err := keys.Folder(t.TempDir()).Read(classicKey)

	if _, ok := errors.AsType[*keys.GivenError](err); !ok || strings.Contains(err.Error(), secretPart(classicKey)) {
		t.Errorf("Read(a classic key) error = %v, want a *GivenError, the secret kept out", err)
	}
}

func TestNewWritesAKeyItsOwnerAloneCanRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ledger", "keys")
	f := keys.Folder(dir)

	k := newKey(t, f, "laptop")

	if info, err := os.Stat(filepath.Join(dir, "laptop")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("New(laptop) wrote a file of mode %v, %v; want 0600", info.Mode().Perm(), err)
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("New(laptop) made a folder of mode %v, %v; want 0700", info.Mode().Perm(), err)
	}
	if !strings.HasPrefix(k.Recipient(), "age1pq1") || k.Identity().Recipient().String() != k.Recipient() {
		t.Errorf("New(laptop) gave the public key %.20q…, want an age post-quantum key, age1pq1…", k.Recipient())
	}
	got, err := f.Read("")
	if want := []string{k.Recipient()}; err != nil || !slices.Equal(recipients(got.Keys), want) {
		t.Errorf("Read() after New(laptop) = %q, %v; want its key", names(got.Keys), err)
	}
}

func TestNewRefusesANameAKeyAlreadyHas(t *testing.T) {
	dir := t.TempDir()
	f := keys.Folder(dir)
	first := newKey(t, f, "laptop")

	_, err := f.New("laptop")

	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("New(laptop) a second time error = %v, want fs.ErrExist", err)
	}
	if got, err := f.Read(""); err != nil || !slices.Equal(recipients(got.Keys), []string{first.Recipient()}) {
		t.Errorf("after New(laptop) a second time the folder holds %q, %v; want the first key alone", names(got.Keys), err)
	}
}

func TestNewRefusesANameThatCantBeAKeyFile(t *testing.T) {
	tests := []struct {
		name string
		key  string
	}{
		{"an empty name", ""},
		{"a name starting with a dot", ".hidden"},
		{"a name holding a slash", "work/laptop"},
		{"a name leaving the folder", "../laptop"},
		{"a name holding a space", "my laptop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			_, err := keys.Folder(dir).New(tt.key)

			if err == nil {
				t.Errorf("New(%q) succeeded, want refused", tt.key)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 0 {
				t.Errorf("New(%q) left %d entries in the folder, want none", tt.key, len(entries))
			}
		})
	}
}

func TestAGivenKeyNeverPrintsItself(t *testing.T) {
	given := keys.Given(newIdentity(t).String())
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("read", "key", given)

	for _, shown := range []string{fmt.Sprint(given), fmt.Sprintf("%v %+v %#v %s %q %x", given, given, given, given, given, given), logged.String()} {
		if strings.Contains(shown, secretPart(string(given))) {
			t.Errorf("a given key printed as %q, want its text kept out", shown)
		}
	}
}

func TestHeldIdentitiesOpenWhatEachKeyHeldOpens(t *testing.T) {
	f := keys.Folder(t.TempDir())
	newKey(t, f, "laptop")
	extra := newIdentity(t)
	held, err := f.Read(keys.Given(extra.String()))
	if err != nil {
		t.Fatal(err)
	}
	var sealed bytes.Buffer
	w, err := age.Encrypt(&sealed, extra.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("secret")); err != nil || w.Close() != nil {
		t.Fatal(err)
	}

	if _, err := age.Decrypt(&sealed, held.Identities()...); err != nil || len(held.Identities()) != 2 {
		t.Errorf("Identities() = %d keys, opening a file for the extra key: %v; want both keys, and it opened", len(held.Identities()), err)
	}
}

func TestMadeReportsWhetherTheFolderIsThere(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"a folder", root, true},
		{"nothing", filepath.Join(root, "keys"), false},
		{"a file", file, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keys.Folder(tt.path).Made(); got != tt.want {
				t.Errorf("Made() of %s = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

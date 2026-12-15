package keys_test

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

// classicKey is an age key that isn't post-quantum, made for these tests.
const classicKey = "AGE-SECRET-KEY-17XNWJR5LAT3JA08QLGZZQWW0VPYZULUV5Q23JFYRUSCV44LHTPPQ6WZET5"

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

	got, err := f.Read(extra.String())

	if err != nil {
		t.Fatalf("Read(an extra key) error = %v", err)
	}
	if want := []string{"alice", "bob", ""}; !slices.Equal(names(got), want) {
		t.Errorf("Read(an extra key) names %q, want %q", names(got), want)
	}
	if want := []string{alice.Recipient(), bob.Recipient(), extra.Recipient().String()}; !slices.Equal(recipients(got), want) {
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

	if want := []string{"alice"}; err != nil || !slices.Equal(names(got), want) {
		t.Errorf("Read() = %q, %v; want %q", names(got), err, want)
	}
}

func TestReadOfAFolderThatDoesntExist(t *testing.T) {
	f := keys.Folder(filepath.Join(t.TempDir(), "keys"))
	extra := newIdentity(t)
	tests := []struct {
		name  string
		extra string
		want  []string
	}{
		{"gives no keys", "", nil},
		{"gives the extra key alone", extra.String(), []string{extra.Recipient().String()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.Read(tt.extra)

			if err != nil || !slices.Equal(recipients(got), tt.want) {
				t.Errorf("Read() of a missing folder = %d keys, %v; want %d", len(got), err, len(tt.want))
			}
		})
	}
}

func TestReadReadsAKeyFileWithComments(t *testing.T) {
	dir := t.TempDir()
	id := newIdentity(t)
	writeFile(t, filepath.Join(dir, "laptop"), "# created: 2026-12-15T21:00:00Z\n# public key: "+id.Recipient().String()+"\n"+id.String()+"\n")

	got, err := keys.Folder(dir).Read("")

	if want := []string{id.Recipient().String()}; err != nil || !slices.Equal(recipients(got), want) {
		t.Errorf("Read() of a key file with comments = %d keys, %v; want its key", len(got), err)
	}
}

func TestReadRefusesAFileThatIsntOneKey(t *testing.T) {
	one, two := newIdentity(t).String(), newIdentity(t).String()
	tests := []struct {
		name string
		text string
	}{
		{"a classic key", classicKey + "\n"},
		{"two keys", one + "\n" + two + "\n"},
		{"a key cut short", one[:len(one)-10] + "\n"},
		{"an empty file", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "broken"), tt.text)

			_, err := keys.Folder(dir).Read("")

			if err == nil {
				t.Fatalf("Read() of %s succeeded, want refused", tt.name)
			}
			if tt.text != "" && strings.Contains(err.Error(), strings.TrimSpace(tt.text)) {
				t.Errorf("Read() of %s error = %q, want the secret kept out", tt.name, err)
			}
		})
	}
}

func TestReadRefusesAnExtraKeyThatIsntOne(t *testing.T) {
	_, err := keys.Folder(t.TempDir()).Read(classicKey)

	if err == nil || strings.Contains(err.Error(), classicKey) {
		t.Errorf("Read(a classic key) error = %v, want refused, the secret kept out", err)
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
	if want := []string{k.Recipient()}; err != nil || !slices.Equal(recipients(got), want) {
		t.Errorf("Read() after New(laptop) = %q, %v; want its key", names(got), err)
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
	if got, err := f.Read(""); err != nil || !slices.Equal(recipients(got), []string{first.Recipient()}) {
		t.Errorf("after New(laptop) a second time the folder holds %q, %v; want the first key alone", names(got), err)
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

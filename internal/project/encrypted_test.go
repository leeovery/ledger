package project

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/settings"
)

// fakeOpener notes each commit it was asked to open a tree of, and each
// file, and says the tree stayed sealed at locked. It opens a file with
// ring.
type fakeOpener struct {
	asked  []string
	files  []string
	locked Lock
	ring   crypt.Ring
}

func (f *fakeOpener) OpenTree(_ context.Context, commit string, t git.Tree) (git.Tree, Lock, error) {
	f.asked = append(f.asked, commit)
	return t, f.locked, nil
}

func (f *fakeOpener) OpenFile(_ context.Context, path string, stored []byte) ([]byte, Lock, error) {
	f.files = append(f.files, path)
	opened, left, _ := f.ring.Opened(stored)
	return opened, Lock{File: path, Left: left}, nil
}

// lockedAt is a lock of line 1 of the log.
var lockedAt = Lock{File: LogPath, Line: 1, Key: "0badc0de"}

func TestOpenedAsksTheKeysOfAProjectThatKeepsItsRecordEncrypted(t *testing.T) {
	keys := &fakeOpener{locked: lockedAt}
	p := Project{Settings: settings.Settings{Encrypt: true}}

	_, lock, err := p.Opened(t.Context(), keys, "c0ffee", git.Tree{})

	if err != nil || lock != lockedAt || !slices.Equal(keys.asked, []string{"c0ffee"}) {
		t.Errorf("Opened() of an encrypted record = locked at %+v, %v, asking the keys of %q; want what the keys say of c0ffee", lock, err, keys.asked)
	}
}

func TestOpenedNeverAsksTheKeysOfAProjectThatDoesntEncrypt(t *testing.T) {
	keys := &fakeOpener{locked: lockedAt}
	p := Project{Settings: settings.Settings{}}

	_, lock, err := p.Opened(t.Context(), keys, "c0ffee", git.Tree{})

	if err != nil || lock.Locked() || len(keys.asked) != 0 {
		t.Errorf("Opened() of a plain record = locked at %+v, %v, asking the keys of %q; want it as git holds it, never locked, the keys never asked", lock, err, keys.asked)
	}
}

// treeHolding is a commit's tree holding files, read whole.
func treeHolding(t *testing.T, files map[string]string) git.Tree {
	t.Helper()
	const commit = "c0ffee"
	tree, err := git.Repo{Runner: gittest.New().Tree(commit, files)}.CommitTree(t.Context(), commit, []string{"."}, func(string) bool { return true })
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}
	return tree
}

func TestOpenedAsksTheKeysOfATreeWhoseOwnSettingsEncryptAndSaysWhereItStaysLocked(t *testing.T) {
	keys := &fakeOpener{locked: lockedAt}
	turnedOff := Project{Settings: settings.Settings{}}
	tree := treeHolding(t, map[string]string{settings.File: "format = 4\nowner = \"Lee\"\nencrypt = true\n"})

	_, lock, err := turnedOff.Opened(t.Context(), keys, "c0ffee", tree)

	if err != nil || lock != lockedAt || !slices.Equal(keys.asked, []string{"c0ffee"}) {
		t.Errorf("Opened() of a commit encrypted, by a project that no longer is = locked at %+v, %v, asking the keys of %q; "+
			"want it opened with c0ffee's keys, and locked where the keys leave a line sealed", lock, err, keys.asked)
	}
}

func TestOpenedNeverAsksTheKeysOfATreeWhoseOwnSettingsDontEncrypt(t *testing.T) {
	keys := &fakeOpener{}
	tree := treeHolding(t, map[string]string{settings.File: "format = 4\nowner = \"Lee\"\nencrypt = false\n"})

	_, _, err := Project{}.Opened(t.Context(), keys, "c0ffee", tree)

	if err != nil || len(keys.asked) != 0 {
		t.Errorf("Opened() of a plain commit = %v, asking the keys of %q; want them never asked", err, keys.asked)
	}
}

// ringOf is a ring of one new key.
func ringOf(t *testing.T) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// sealedBy is text sealed under ring.
func sealedBy(t *testing.T, ring crypt.Ring, text string) string {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// encryptedProject is a project whose record is kept encrypted, opened from
// root, holding its files as on disk.
func encryptedProject(t *testing.T, files map[string]string) Project {
	t.Helper()
	root := newProject(t, "format = 4\nowner = \"Lee\"\nencrypt = true\n")
	for f, text := range files {
		write(t, filepath.Join(root, filepath.FromSlash(f)), text)
	}
	p, err := Open(t.Context(), repoAt(root), 4)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// keyOf is the id of ring's newest key.
func keyOf(t *testing.T, ring crypt.Ring) crypt.KeyID {
	t.Helper()
	k, ok := ring.Newest()
	if !ok {
		t.Fatal("the ring holds no key")
	}
	return k.ID()
}

func TestLockOnDiskNamesTheFirstLineNoKeyOpensOfTheFilesInOrder(t *testing.T) {
	ours, theirs := ringOf(t), ringOf(t)
	p := encryptedProject(t, map[string]string{
		".ledger/now.md":       sealedBy(t, ours, "# Now\n") + sealedBy(t, theirs, "- a thread\n"),
		".ledger/record.jsonl": sealedBy(t, theirs, "{}\n"),
		".ledger/product.md":   "# Product\n",
	})

	lock, err := p.LockOnDisk(t.Context(), &fakeOpener{ring: ours})

	want := Lock{File: ".ledger/now.md", Line: 2, Key: keyOf(t, theirs)}
	if err != nil || lock != want {
		t.Errorf("LockOnDisk() = %+v, %v; want %+v", lock, err, want)
	}
}

func TestLockOnDiskOpensOnlyFilesHoldingAStoredLine(t *testing.T) {
	ours := ringOf(t)
	p := encryptedProject(t, map[string]string{
		".ledger/now.md":       "# Now\n",
		".ledger/record.jsonl": sealedBy(t, ours, "{}\n"),
	})
	keys := &fakeOpener{ring: ours}

	lock, err := p.LockOnDisk(t.Context(), keys)

	if err != nil || lock.Locked() || !slices.Equal(keys.files, []string{LogPath}) {
		t.Errorf("LockOnDisk() = %+v, %v, opening %q; want none locked, only the log opened", lock, err, keys.files)
	}
}

func TestLockOnDiskOfAProjectThatDoesntEncryptAsksNoKeys(t *testing.T) {
	root := newProject(t, "format = 4\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "now.md"), "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n")
	p, err := Open(t.Context(), repoAt(root), 4)
	if err != nil {
		t.Fatal(err)
	}
	keys := &fakeOpener{}

	lock, err := p.LockOnDisk(t.Context(), keys)

	if err != nil || lock.Locked() || len(keys.files) != 0 {
		t.Errorf("LockOnDisk() of a plain record = %+v, %v, opening %q; want none, the keys never asked", lock, err, keys.files)
	}
}

func TestLockWhereNamesTheFileTheLineAndTheKey(t *testing.T) {
	want := ".ledger/record.jsonl:1 is sealed with key 0badc0de, which no key here opens"
	if got := lockedAt.Where(); got != want {
		t.Errorf("Where() = %q, want %q", got, want)
	}
}

func TestALoaderWithKeysReadsTheLogAsFarAsTheyOpenIt(t *testing.T) {
	ours, theirs := ringOf(t), ringOf(t)
	first := `{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"ipad","title":"first","text":"x"}` + "\n"
	second := strings.Replace(strings.Replace(first, "D1", "D2", 1), "first", "second", 1)
	p := encryptedProject(t, map[string]string{
		LogPath: sealedBy(t, ours, first) + sealedBy(t, theirs, second),
	})

	state, err := p.WithKeys(&fakeOpener{ring: ours}).Loader().Load(t.Context())

	if err != nil {
		t.Fatalf("Load() with keys that open D1 alone error = %v; want the record replayed as far as D1", err)
	}
	if _, err := state.History("D1"); err != nil {
		t.Errorf("History(D1) error = %v, want D1, which the keys open", err)
	}
	if _, err := state.History("D2"); err == nil {
		t.Error("History(D2) found D2, which no key opens; want the log read only up to it")
	}
}

func TestALoaderReadsALineASealedCopyOfMatchesAsOneEntry(t *testing.T) {
	ours, before := ringOf(t), ringOf(t)
	both, err := ours.Merge(before)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"type":"decision","id":"D7k2mx","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"ipad","title":"t","text":"x"}` + "\n"
	tests := []struct {
		name string
		log  string
	}{
		{"its plain twin", sealedBy(t, ours, line) + line},
		{"a copy sealed alike, as git's union rule keeps", sealedBy(t, ours, line) + sealedBy(t, ours, line)},
		{"a copy sealed under an earlier key", sealedBy(t, before, line) + sealedBy(t, ours, line)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := encryptedProject(t, map[string]string{LogPath: tt.log})

			state, err := p.WithKeys(&fakeOpener{ring: both}).Loader().Load(t.Context())

			if err != nil {
				t.Fatalf("Load() of a sealed line and %s error = %v; want one entry", tt.name, err)
			}
			if got := len(state.Lines()); got != 1 {
				t.Errorf("Load() of a sealed line and %s = %d entries, want 1", tt.name, got)
			}
		})
	}
}

func TestALoaderWithoutKeysReadsTheLogAsItIsOnDisk(t *testing.T) {
	ours := ringOf(t)
	p := encryptedProject(t, map[string]string{LogPath: sealedBy(t, ours, "{}\n")})

	if _, err := p.Loader().Load(t.Context()); err == nil {
		t.Error("Load() without keys of a sealed log = nil error; want it read as on disk, and refused")
	}
}

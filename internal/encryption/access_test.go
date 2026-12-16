package encryption_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/unlock"
)

const (
	stageAccess = "add -- :(top,literal).ledger/access"
	stageSam    = "add -- :(top,literal).ledger/access/sam"
	// classicRecipient is an age public key that isn't post-quantum.
	classicRecipient = "age1gjnq09s8lsqhele6mqmsshm7kltfaajd0s0mx8jcwk838rtfrefske7jp5"
)

// encryptedWorld is a world whose record is encrypted, its ring of one
// project key locked for lee's key in the keys folder: what ledger encrypt
// on leaves.
type encryptedWorld struct {
	*world
	lee  keys.Key
	ring crypt.Ring
	// keys are the keys the machine holds: lee's, unless a test says not.
	keys []age.Identity
}

func newEncryptedWorld(t *testing.T) *encryptedWorld {
	t.Helper()
	w := newWorld(t)
	writeFile(t, filepath.Join(w.root, ".ledger.toml"), settingsText+"encrypt = true\n")
	w.git.Stdout(stageAccess, "").Stdout(stageSam, "")
	key, err := crypt.NewKey(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	e := &encryptedWorld{world: w, lee: w.newKey(t, "lee"), ring: ring}
	e.keys = []age.Identity{e.lee.Identity()}
	e.lock(t, "lee", e.lee.Recipient())
	return e
}

// lock writes the access file name, locking the ring for recipient.
func (e *encryptedWorld) lock(t *testing.T, name, recipient string) {
	t.Helper()
	f, err := access.Lock(e.ring, recipient)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(e.root, ".ledger", "access", name), string(f.Encode()))
}

// access is an Access for e, git faked as e fakes it, its clock at made.
func (e *encryptedWorld) access() encryption.Access {
	return encryption.Access{Git: staging{e.world}, Now: func() time.Time { return made }}
}

// made is when a project key the tests' Access makes is made: a day after
// the ring's own.
var made = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

// held is the keys the machine holds.
func (e *encryptedWorld) held() []age.Identity { return e.keys }

// opens is the ring the access file name locks, opened with id.
func (e *encryptedWorld) opens(t *testing.T, name string, id age.Identity) crypt.Ring {
	t.Helper()
	f, err := access.Parse([]byte(e.read(t, ".ledger/access/"+name)))
	if err != nil {
		t.Fatalf("access/%s: %v", name, err)
	}
	ring, err := f.Open(id)
	if err != nil {
		t.Fatalf("access/%s doesn't open: %v", name, err)
	}
	return ring
}

// newIdentity is a key of someone else's, as ledger key new makes one.
func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func keyIDs(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

// cached is what e's repository's keys cache holds.
func (e *encryptedWorld) cached(t *testing.T) unlock.Rings {
	t.Helper()
	r, err := unlock.CacheIn(filepath.Join(e.root, ".git")).Read()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// adds reports whether fake ran a git add.
func adds(fake *gittest.Runner) bool {
	return slices.ContainsFunc(ran(fake), func(c string) bool { return strings.HasPrefix(c, "add ") })
}

func TestAddLocksTheRingForTheKeyGivenAndStagesItAlone(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t)

	got, err := e.access().Add(t.Context(), e.project(t), e.held(), "sam", sam.Recipient().String())
	if err != nil {
		t.Fatalf("Add(sam) error = %v", err)
	}

	if ring := e.opens(t, "sam", sam); !slices.Equal(keyIDs(ring), keyIDs(e.ring)) {
		t.Errorf("sam's key opens %v, want the ring as it was, %v", ring, e.ring)
	}
	if want := (encryption.Changed{Locked: []string{"sam"}}); got.Key != "" || !slices.Equal(got.Locked, want.Locked) || got.Removed != "" {
		t.Errorf("Add(sam) = %+v, want %+v", got, want)
	}
	staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") })
	if !slices.Equal(staged, []string{stageSam}) {
		t.Errorf("Add(sam) staged with %q, want %q alone", staged, stageSam)
	}
	if cached := e.cached(t); len(cached.Opening().Keys()) != 0 {
		t.Errorf("the cache after Add(sam) holds %v, want no key added", cached.Opening())
	}
}

func TestRotateAddsANewKeyToTheRingAndLocksItForEveryAccessFile(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t)
	e.lock(t, "sam", sam.Recipient().String())

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}

	want := append(keyIDs(e.ring), got.Key)
	for name, id := range map[string]age.Identity{"lee": e.lee.Identity(), "sam": sam} {
		if ring := e.opens(t, name, id); !slices.Equal(keyIDs(ring), want) {
			t.Errorf("%s's key opens %v after Rotate(), want the old ring and the new key, %v", name, keyIDs(ring), want)
		}
	}
	if !slices.Equal(got.Locked, []string{"lee", "sam"}) || got.Removed != "" {
		t.Errorf("Rotate() = %+v, want lee and sam locked again, none removed", got)
	}
	if staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") }); !slices.Equal(staged, []string{stageAccess}) {
		t.Errorf("Rotate() staged with %q, want %q", staged, stageAccess)
	}
	if newest, ok := e.cached(t).Made().Newest(); !ok || newest.ID() != got.Key || !newest.Made().Equal(made) {
		t.Errorf("the cache marks %v made here after Rotate(), want the new key %s alone", e.cached(t).Made(), got.Key)
	}
}

func TestRemoveTakesTheFileAwayAndLocksANewRingForEveryoneLeft(t *testing.T) {
	e := newEncryptedWorld(t)
	sam, desk := newIdentity(t), newIdentity(t)
	e.lock(t, "sam", sam.Recipient().String())
	e.lock(t, "desk", desk.Recipient().String())

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "sam")
	if err != nil {
		t.Fatalf("Remove(sam) error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", "sam")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("access/sam after Remove(sam): %v, want it gone", err)
	}
	want := append(keyIDs(e.ring), got.Key)
	for name, id := range map[string]age.Identity{"lee": e.lee.Identity(), "desk": desk} {
		if ring := e.opens(t, name, id); !slices.Equal(keyIDs(ring), want) {
			t.Errorf("%s's key opens %v after Remove(sam), want the old ring and the new key, %v", name, keyIDs(ring), want)
		}
	}
	if !slices.Equal(got.Locked, []string{"desk", "lee"}) || got.Removed != "sam" {
		t.Errorf("Remove(sam) = %+v, want desk and lee locked again, sam removed", got)
	}
	if staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") }); !slices.Equal(staged, []string{stageAccess}) {
		t.Errorf("Remove(sam) staged with %q, want %q, staging sam's file gone too", staged, stageAccess)
	}
}

func TestAChangeOfAccessLocksTheRingForAFileKeepingOnlyItsPublicKey(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", "sam"), "recipient: "+sam.Recipient().String()+"\n")

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}

	if ring := e.opens(t, "sam", sam); !slices.Equal(keyIDs(ring), append(keyIDs(e.ring), got.Key)) {
		t.Errorf("sam's key opens %v after Rotate(), want the new ring", keyIDs(ring))
	}
}

func TestTheChangesOfAccessRefuseAndWriteNothing(t *testing.T) {
	other := newIdentity(t)
	tests := []struct {
		name     string
		plain    bool              // whether the record isn't encrypted
		files    map[string]string // more files in .ledger/access, by name
		stranger bool              // whether the machine holds another's key, not lee's
		act      act
		want     string
		wantFix  string
	}{
		{
			name: "adding a name a key can't take",
			act:  add("../sam", other.Recipient().String()),
			want: `a key can't be named "../sam": a name is letters, digits, dots, hyphens and underscores, starting with a letter or digit`,
		},
		{
			name:    "adding a name an access file has already",
			act:     add("lee", other.Recipient().String()),
			want:    "there's an access file named lee already",
			wantFix: "give the key another name, or take lee's away first with ledger access remove lee",
		},
		{
			name:    "adding a key that isn't post-quantum",
			act:     add("sam", classicRecipient),
			want:    "can't give that key access: the public key isn't an age post-quantum key, which starts age1pq1",
			wantFix: "give the public key ledger key new or ledger key list printed, whole",
		},
		{
			name:    "adding where the record isn't encrypted",
			plain:   true,
			act:     add("sam", other.Recipient().String()),
			want:    "the record isn't encrypted: .ledger.toml doesn't set encrypt = true",
			wantFix: "turn encryption on first, with ledger encrypt on",
		},
		{
			name:     "adding where the record is locked",
			stranger: true,
			act:      add("sam", other.Recipient().String()),
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:    "removing the last access file",
			act:     remove("lee"),
			want:    "lee's is the only access file, and taking it away would lock everyone out of the record",
			wantFix: "give another key access first, with ledger access add NAME KEY",
		},
		{
			name: "removing a name no access file has",
			act:  remove("sam"),
			want: "there's no access file named sam: there's lee",
		},
		{
			name:     "removing where the record is locked",
			files:    map[string]string{"desk": "recipient: " + other.Recipient().String() + "\n"},
			stranger: true,
			act:      remove("desk"),
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:    "rotating where the record isn't encrypted",
			plain:   true,
			act:     rotate,
			want:    "the record isn't encrypted: .ledger.toml doesn't set encrypt = true",
			wantFix: "turn encryption on first, with ledger encrypt on",
		},
		{
			name:     "rotating where the record is locked",
			stranger: true,
			act:      rotate,
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:    "rotating with a file in access that isn't an access file",
			files:   map[string]string{"notes.txt": "who has access\n"},
			act:     rotate,
			want:    ".ledger/access/notes.txt isn't an access file: the first line isn't \"recipient: \" and a public key",
			wantFix: "move it out of .ledger/access, then run the command again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			if tt.plain {
				writeFile(t, filepath.Join(e.root, ".ledger.toml"), settingsText)
			}
			for name, text := range tt.files {
				writeFile(t, filepath.Join(e.root, ".ledger", "access", name), text)
			}
			held := e.held()
			if tt.stranger {
				held = []age.Identity{other}
			}
			before := e.read(t, ".ledger/access/lee")

			err := tt.act(t.Context(), e.access(), e.project(t), held)

			fix := ""
			if f, ok := errors.AsType[interface {
				error
				Fix() string
			}](err); ok {
				fix = f.Fix()
			}
			if err == nil || err.Error() != tt.want || fix != tt.wantFix {
				t.Errorf("%s = %v, fix %q; want %q, fix %q", tt.name, err, fix, tt.want, tt.wantFix)
			}
			if got := e.read(t, ".ledger/access/lee"); got != before {
				t.Errorf("%s, refused, rewrote access/lee", tt.name)
			}
			if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", "sam")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s, refused, wrote access/sam: %v", tt.name, err)
			}
			if adds(e.git) {
				t.Errorf("%s, refused, ran %q; want nothing staged", tt.name, ran(e.git))
			}
			if cached := e.cached(t); len(cached.Opening().Keys()) != 0 {
				t.Errorf("%s, refused, left %v in the cache", tt.name, cached.Opening())
			}
		})
	}
}

// act is a change of access, made with a machine's keys, held.
type act func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error

func add(name, recipient string) act {
	return func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Add(ctx, p, held, name, recipient)
		return err
	}
}

func remove(name string) act {
	return func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Remove(ctx, p, held, name)
		return err
	}
}

func rotate(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
	_, err := a.Rotate(ctx, p, held)
	return err
}

// accessFiles is each file in e's .ledger/access, by name, and its text.
func (e *encryptedWorld) accessFiles(t *testing.T) map[string]string {
	t.Helper()
	dir := filepath.Join(e.root, ".ledger", "access")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]string)
	for _, f := range entries {
		out[f.Name()] = e.read(t, ".ledger/access/"+f.Name())
	}
	return out
}

func TestAChangeOfAccessThatFailsPutsBackWhatItWrote(t *testing.T) {
	stageDesk := "add -- :(top,literal).ledger/access/desk"
	tests := []struct {
		name    string
		fail    string // the git command that fails, if one does
		locked  bool   // whether .ledger/access can't be written
		act     act
		command string
	}{
		{name: "adding, staging", fail: stageDesk, act: add("desk", newIdentity(t).Recipient().String()), command: "ledger access add"},
		{name: "adding, writing", locked: true, act: add("desk", newIdentity(t).Recipient().String()), command: "ledger access add"},
		{name: "removing, staging", fail: stageAccess, act: remove("sam"), command: "ledger access remove"},
		{name: "removing, writing", locked: true, act: remove("sam"), command: "ledger access remove"},
		{name: "rotating, staging", fail: stageAccess, act: rotate, command: "ledger access rotate"},
		{name: "rotating, writing", locked: true, act: rotate, command: "ledger access rotate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, "sam", newIdentity(t).Recipient().String())
			before := e.accessFiles(t)
			if tt.fail != "" {
				e.git.Seed(tt.fail, indexLocked, &gittest.ExitError{Code: 128})
			}
			if tt.locked {
				lockFolder(t, filepath.Join(e.root, ".ledger", "access"))
			}

			err := tt.act(t.Context(), e.access(), e.project(t), e.held())

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.Contains(err.Error(), "so access stays as it was") || !strings.HasSuffix(fixer.Fix(), "run "+tt.command+" again") {
				t.Fatalf("%s failing = %v; want access as it was, and the fix to run %s again", tt.name, err, tt.command)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) {
				t.Errorf("%s failing left .ledger/access holding %d files, want the %d before, each as it was", tt.name, len(got), len(before))
			}
			if cached := e.cached(t); len(cached.Opening().Keys()) != 0 {
				t.Errorf("%s failing left %v in the cache, want the key it made taken out", tt.name, cached.Opening())
			}
		})
	}
}

// lockFolder takes writing away from dir, so no file can be made or
// removed there, until the test ends.
func lockFolder(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
}

func TestAChangeOfAccessInterruptedStillPutsBackWhatItWrote(t *testing.T) {
	e := newEncryptedWorld(t)
	e.lock(t, "sam", newIdentity(t).Recipient().String())
	before := e.accessFiles(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := e.access()
	a.Git = interrupting{next: a.Git, at: stageAccess, cancel: cancel}

	_, err := a.Remove(ctx, e.project(t), e.held(), "sam")

	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "so access stays as it was") {
		t.Fatalf("Remove(sam) interrupted at staging = %v; want it interrupted, access as it was", err)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) {
		t.Errorf("Remove(sam) interrupted left .ledger/access holding %d files, want the %d before, each as it was", len(got), len(before))
	}
	if cached := e.cached(t); len(cached.Opening().Keys()) != 0 {
		t.Errorf("Remove(sam) interrupted left %v in the cache, want the key it made taken out", cached.Opening())
	}
}

func TestListNamesEachAccessFileAndItsPublicKey(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t).Recipient().String()
	writeFile(t, filepath.Join(e.root, ".ledger", "access", "sam"), "recipient: "+sam+"\n")

	got, err := e.access().List(e.project(t))

	want := []encryption.Holder{{Name: "lee", Recipient: e.lee.Recipient(), Locked: true}, {Name: "sam", Recipient: sam}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List() = %+v, %v; want %+v, sam's marked as locking no ring", got, err, want)
	}
}

func TestListRefusesARecordThatIsntEncrypted(t *testing.T) {
	e := newEncryptedWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger.toml"), settingsText)

	got, err := e.access().List(e.project(t))

	if want := "the record isn't encrypted: .ledger.toml doesn't set encrypt = true"; err == nil || err.Error() != want {
		t.Errorf("List() = %+v, %v; want %q", got, err, want)
	}
}

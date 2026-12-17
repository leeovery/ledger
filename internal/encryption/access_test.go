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
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/unlock"
)

const (
	listAccess  = "ls-files --stage --full-name -z -- :(top,literal).ledger/access"
	stageAccess = "add -- :(top,literal).ledger/access"
	stageSam    = "add -- :(top,literal).ledger/access/" + samID
	// classicRecipient is an age public key that isn't post-quantum.
	classicRecipient = "age1gjnq09s8lsqhele6mqmsshm7kltfaajd0s0mx8jcwk838rtfrefske7jp5"
)

// encryptedWorld is a world whose record is encrypted, its ring of one
// project key locked for lee's key in the keys folder, in Lee's access
// file: what ledger encrypt on leaves.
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
	e.lock(t, leeID, e.lee.Recipient())
	committed := map[string]string{".ledger/now.md": sealed(t, ring, "# Now\n"), ".ledger/access/" + leeID: e.read(t, ".ledger/access/"+leeID)}
	// HEAD and main, the default branch, are one commit, and there's no remote.
	w.git.Stdout(headCommit, "head\n").Stdout(mainCommit, "head\n").Stdout(commitHead, "head\n").Stdout("remote", "").Tree("head", committed)
	w.setIndex(committed)
	return e
}

// headCommit, mainCommit and commitHead ask git for the commit HEAD, main
// and the commit head name.
const (
	headCommit = "rev-parse --verify --quiet --end-of-options HEAD^{commit}"
	mainCommit = "rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}"
	commitHead = "rev-parse --verify --quiet --end-of-options head^{commit}"
)

// sealed is text sealed under ring, as git stores it.
func sealed(t *testing.T, ring crypt.Ring, text string) string {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// lock writes the file named name in .ledger/access, locking the ring for
// recipient.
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

// keysAdded are the keys e's repository's keys cache marks made here, or
// holds beyond the ring the access files lock, which it may find there.
func (e *encryptedWorld) keysAdded(t *testing.T) []crypt.KeyID {
	t.Helper()
	cached := e.cached(t)
	added := keyIDs(cached.Made())
	for _, id := range keyIDs(cached.Opening()) {
		if !slices.Contains(keyIDs(e.ring), id) && !slices.Contains(added, id) {
			added = append(added, id)
		}
	}
	return added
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

func TestAddLocksTheRingForTheKeyGivenInThePersonsAccessFileAndStagesItAlone(t *testing.T) {
	for _, who := range []string{"Sam", "sam", samID} {
		t.Run(who, func(t *testing.T) {
			e := newEncryptedWorld(t)
			sam := newIdentity(t)

			got, err := e.access().Add(t.Context(), e.project(t), e.held(), who, sam.Recipient().String())
			if err != nil {
				t.Fatalf("Add(%s) error = %v", who, err)
			}

			if ring := e.opens(t, samID, sam); !slices.Equal(keyIDs(ring), keyIDs(e.ring)) {
				t.Errorf("Sam's key opens %v, want the ring as it was, %v", ring, e.ring)
			}
			if want := []record.Person{samID}; got.Key != "" || !slices.Equal(got.Locked, want) || got.Removed != "" || got.Granted {
				t.Errorf("Add(%s) = %+v, want Sam's access file locked alone", who, got)
			}
			staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") })
			if !slices.Equal(staged, []string{stageSam}) {
				t.Errorf("Add(%s) staged with %q, want %q alone", who, staged, stageSam)
			}
			if added := e.keysAdded(t); len(added) != 0 {
				t.Errorf("the cache after Add(%s) holds %v more, want no key added", who, added)
			}
		})
	}
}

func TestRotateAddsANewKeyToTheRingAndLocksItForEveryAccessFile(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t)
	e.lock(t, samID, sam.Recipient().String())

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}

	want := append(keyIDs(e.ring), got.Key)
	for who, id := range map[string]age.Identity{leeID: e.lee.Identity(), samID: sam} {
		if ring := e.opens(t, who, id); !slices.Equal(keyIDs(ring), want) {
			t.Errorf("%s's key opens %v after Rotate(), want the old ring and the new key, %v", who, keyIDs(ring), want)
		}
	}
	if !slices.Equal(got.Locked, []record.Person{leeID, samID}) || got.Removed != "" {
		t.Errorf("Rotate() = %+v, want Lee and Sam locked again, none removed", got)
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
	sam, kim := newIdentity(t), newIdentity(t)
	e.lock(t, samID, sam.Recipient().String())
	e.lock(t, kimID, kim.Recipient().String())

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Sam")
	if err != nil {
		t.Fatalf("Remove(Sam) error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sam's access file after Remove(Sam): %v, want it gone", err)
	}
	want := append(keyIDs(e.ring), got.Key)
	for who, id := range map[string]age.Identity{leeID: e.lee.Identity(), kimID: kim} {
		if ring := e.opens(t, who, id); !slices.Equal(keyIDs(ring), want) {
			t.Errorf("%s's key opens %v after Remove(Sam), want the old ring and the new key, %v", who, keyIDs(ring), want)
		}
	}
	if !slices.Equal(got.Locked, []record.Person{leeID, kimID}) || got.Removed != samID || got.Answered {
		t.Errorf("Remove(Sam) = %+v, want Lee and Kim locked again, Sam removed, and no request with Sam's access file", got)
	}
	if staged := slices.DeleteFunc(ran(e.git), func(c string) bool { return !strings.HasPrefix(c, "add ") }); !slices.Equal(staged, []string{stageAccess}) {
		t.Errorf("Remove(Sam) staged with %q, want %q, staging Sam's file gone too", staged, stageAccess)
	}
}

func TestRemoveTakesAwayTheAccessOfOneWhoHasLeft(t *testing.T) {
	e := newEncryptedWorld(t)
	e.kimLeft(t)
	e.lock(t, kimID, newIdentity(t).Recipient().String())

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Kim")

	if err != nil || got.Removed != kimID || !slices.Equal(got.Locked, []record.Person{leeID}) {
		t.Errorf("Remove(Kim), Kim having left = %+v, %v; want Kim's access file removed, and Lee locked again", got, err)
	}
}

func TestRemoveOfANameNoOneGoesBySaysToNameOneOfThePeople(t *testing.T) {
	e := newEncryptedWorld(t)

	_, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Dana")

	want, wantFix := "Dana isn't one of the people, so has no access to take away", "name one of the people, by their name or their id, as .ledger/people.toml lists them"
	if err == nil || err.Error() != want || fixOf(err) != wantFix {
		t.Errorf("Remove(Dana) = %v, fix %q; want %q, fix %q", err, fixOf(err), want, wantFix)
	}
}

func TestTheAccessFileOfAnIDThePeopleDontListRefusesEveryChangeOfAccessNamingLeave(t *testing.T) {
	for name, act := range map[string]act{"rotate": rotate, "add": add("Sam", newIdentity(t).Recipient().String()), "remove another": remove("Lee"), "remove it": remove("p9zzzz")} {
		t.Run(name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, "p9zzzz", newIdentity(t).Recipient().String())

			err := act(t.Context(), e.access(), e.project(t), e.held())

			if want := "put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9zzzz"; !strings.Contains(fixOf(err), want) {
				t.Errorf("%s with p9zzzz's access file here = %v, fix %q; want the fix naming %q", name, err, fixOf(err), want)
			}
		})
	}
}

func TestAddAndGrantRefuseOneWhoHasLeft(t *testing.T) {
	grant := func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Grant(ctx, p, held, "Kim")
		return err
	}
	for name, act := range map[string]act{"add": add("Kim", newIdentity(t).Recipient().String()), "grant": grant} {
		t.Run(name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.kimLeft(t)
			writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID+".request"), "recipient: "+newIdentity(t).Recipient().String()+"\n")
			before := e.accessFiles(t)

			err := act(t.Context(), e.access(), e.project(t), e.held())

			want := "Kim left the project on 2026-12-17, and only the people still on it join or hold access"
			wantFix := "if Kim is back on the project, take left = 2026-12-17 off their line in .ledger/people.toml, commit it and push; then they join again with ledger join --name Kim"
			if err == nil || err.Error() != want || fixOf(err) != wantFix {
				t.Errorf("%s Kim, Kim having left = %v, fix %q; want %q, fix %q", name, err, fixOf(err), want, wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("%s Kim, refused, changed .ledger/access, or ran %q; want nothing changed", name, ran(e.git))
			}
		})
	}
}

// kimLeft marks Kim, in e's people file, as having left on 17 Dec.
func (w *world) kimLeft(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".ledger", "people.toml"), strings.Replace(peopleText, `name = "Kim" }`, `name = "Kim", left = 2026-12-17 }`, 1))
}

func TestAChangeOfAccessLeavesARequestForAccessUngranted(t *testing.T) {
	for _, change := range []string{"rotate", "remove"} {
		t.Run(change, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, kimID, newIdentity(t).Recipient().String())
			asking := newIdentity(t).Recipient().String()
			e.ask(t, asking)
			request := "recipient: " + asking + "\n"

			var got encryption.Changed
			var err error
			if change == "rotate" {
				got, err = e.access().Rotate(t.Context(), e.project(t), e.held())
			} else {
				got, err = e.access().Remove(t.Context(), e.project(t), e.held(), "Kim")
			}
			if err != nil {
				t.Fatalf("%s error = %v", change, err)
			}

			if after := e.read(t, ".ledger/access/"+samID+".request"); after != request || slices.Contains(got.Locked, samID) {
				t.Errorf("Sam's request after %s reads %q, locked %q; want the request as it was, as only a grant gives access", change, after, got.Locked)
			}
			if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("access/%s after %s: %v, want no access file for Sam", samID, change, err)
			}
		})
	}
}

func TestRemoveSealsWithTheNewKeyWhereTheRingHoldsAKeyDatedAhead(t *testing.T) {
	e := newEncryptedWorld(t)
	ahead, err := crypt.NewKey(made.AddDate(10, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if e.ring, err = e.ring.Add(ahead); err != nil {
		t.Fatal(err)
	}
	e.lock(t, leeID, e.lee.Recipient())
	e.lock(t, samID, newIdentity(t).Recipient().String())

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Sam")
	if err != nil {
		t.Fatalf("Remove(Sam) error = %v", err)
	}

	newest, _ := e.opens(t, leeID, e.lee.Identity()).Newest()
	if newest.ID() != got.Key || !newest.Made().Equal(ahead.Made().Add(time.Nanosecond)) {
		t.Errorf("the newest key lee's file locks after Remove(sam) is %s, made %v; want the new key, %s, made just after the key dated ahead, %v", newest.ID(), newest.Made(), got.Key, ahead.Made())
	}
}

func TestRemoveDatesTheNewKeyPastEveryKeyTheMachineKnows(t *testing.T) {
	for _, knownBy := range []string{"the default branch", "the cache"} {
		t.Run(knownBy, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, samID, newIdentity(t).Recipient().String())
			ahead, err := crypt.NewKey(made.AddDate(10, 0, 0))
			if err != nil {
				t.Fatal(err)
			}
			aheadOnly, err := crypt.NewRing(ahead)
			if err != nil {
				t.Fatal(err)
			}
			if knownBy == "the cache" {
				if _, err := unlock.CacheIn(filepath.Join(e.root, ".git")).Add(t.Context(), unlock.Opens(aheadOnly)); err != nil {
					t.Fatal(err)
				}
			} else {
				both, err := e.ring.Merge(aheadOnly)
				if err != nil {
					t.Fatal(err)
				}
				e.git.Tree("head", map[string]string{".ledger/now.md": sealed(t, e.ring, "# Now\n"), ".ledger/access/" + leeID: string(lockFor(t, both, e.lee.Recipient()))})
			}

			got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Sam")
			if err != nil {
				t.Fatalf("Remove(Sam) error = %v", err)
			}

			newest, _ := e.opens(t, leeID, e.lee.Identity()).Newest()
			if newest.ID() != got.Key || !newest.Made().After(ahead.Made()) {
				t.Errorf("the new key %s, after Remove(Sam), was made %v; want it after %s, which %s holds, made %v, so it seals", got.Key, newest.Made(), ahead.ID(), knownBy, ahead.Made())
			}
		})
	}
}

// lockFor is an access file locking ring for recipient, as it is stored.
func lockFor(t *testing.T, ring crypt.Ring, recipient string) []byte {
	t.Helper()
	f, err := access.Lock(ring, recipient)
	if err != nil {
		t.Fatal(err)
	}
	return f.Encode()
}

// answered is a request of Sam's beside Sam's access file, as a request
// and access given by key on two branches leave them once merged.
func (e *encryptedWorld) answered(t *testing.T) (sam *age.HybridIdentity, request string) {
	t.Helper()
	sam = newIdentity(t)
	e.lock(t, samID, sam.Recipient().String())
	e.ask(t, sam.Recipient().String())
	return sam, e.read(t, ".ledger/access/"+samID+".request")
}

func TestTheChangesOfAccessPassOverARequestBesideItsPersonsAccessFile(t *testing.T) {
	for _, change := range []string{"list", "rotate", "add by key", "grant", "waiting"} {
		t.Run(change, func(t *testing.T) {
			e := newEncryptedWorld(t)
			_, request := e.answered(t)
			a, p := e.access(), e.project(t)

			var err error
			switch change {
			case "list":
				var got []encryption.Holder
				got, err = a.List(t.Context(), p)
				if slices.ContainsFunc(got, func(h encryption.Holder) bool { return h.Request }) {
					t.Errorf("List() = %+v, want Sam's access file alone, the request passed over", got)
				}
			case "rotate":
				_, err = a.Rotate(t.Context(), p, e.held())
			case "add by key":
				_, err = a.Add(t.Context(), p, e.held(), "Sam", newIdentity(t).Recipient().String())
			case "grant":
				_, err = a.Grant(t.Context(), p, e.held(), "Sam")
			case "waiting":
				var got []record.Person
				got, err = a.Waiting(t.Context(), p)
				if len(got) != 0 {
					t.Errorf("Waiting() = %v, want no one: Sam has access", got)
				}
			}

			if err != nil && !strings.HasPrefix(err.Error(), "Sam has access already") {
				t.Errorf("%s with Sam's access file and request = %v; want the request passed over", change, err)
			}
			if got := e.read(t, ".ledger/access/"+samID+".request"); got != request {
				t.Errorf("Sam's request after %s reads %q, want it as it was", change, got)
			}
		})
	}
}

func TestRemoveTakesOutTheRequestBesideTheAccessFileItRemoves(t *testing.T) {
	e := newEncryptedWorld(t)
	e.answered(t)

	got, err := e.access().Remove(t.Context(), e.project(t), e.held(), "Sam")
	if err != nil {
		t.Fatalf("Remove(Sam) error = %v", err)
	}

	for _, name := range []string{samID, samID + ".request"} {
		if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("access/%s after Remove(Sam): %v, want it gone, so Sam asks for nothing", name, err)
		}
	}
	if waiting, err := e.access().Waiting(t.Context(), e.project(t)); err != nil || len(waiting) != 0 || got.Removed != samID || !got.Answered {
		t.Errorf("Remove(Sam) = %+v, then Waiting() = %v, %v; want Sam removed, the request with it, and no one waiting", got, waiting, err)
	}
}

func TestAddWritesNothingWhereAFileIsAtItsPathWhenItWrites(t *testing.T) {
	e := newEncryptedWorld(t)
	a := e.access()
	a.Git = appearing{next: a.Git, at: listAccess, file: filepath.Join(e.root, ".ledger", "access", samID)}

	_, err := a.Add(t.Context(), e.project(t), e.held(), "Sam", newIdentity(t).Recipient().String())

	if !errors.Is(err, fs.ErrExist) || !strings.Contains(err.Error(), "so access stays as it was") {
		t.Errorf("Add(Sam), a file appearing at its path = %v; want it refused, access as it was", err)
	}
	if got := e.read(t, ".ledger/access/"+samID); got != "someone else's\n" {
		t.Errorf("Sam's access file after Add(Sam) reads %q, want the file that appeared left as it was", got)
	}
	if adds(e.git) {
		t.Errorf("Add(Sam), a file appearing at its path, ran %q; want nothing staged", ran(e.git))
	}
}

// appearing is git as next runs it, where a file appears as it is asked
// to run at, as one another program writes would.
type appearing struct {
	next git.Runner
	at   string
	file string
}

func (r appearing) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	if strings.Join(cmd.Args, " ") == r.at {
		if err := os.WriteFile(r.file, []byte("someone else's\n"), 0o644); err != nil {
			return git.Result{}, err
		}
	}
	return r.next.Run(ctx, cmd)
}

func TestTheChangesOfAccessRefuseARingLackingAKeyTheRecordIsSealedWith(t *testing.T) {
	tests := []struct {
		name  string
		where string // "HEAD" or "the index"
		// knownBy is where the machine knows the key from: "the cache", "the
		// default branch", or "" for nowhere.
		knownBy string
		act     act
	}{
		{"adding, a key the index seals with", "the index", "", add("Sam", newIdentity(t).Recipient().String())},
		{"removing, a key HEAD seals with", "HEAD", "", remove("Lee")},
		{"rotating, a key HEAD seals with", "HEAD", "", rotate},
		{"rotating, a key the index seals with", "the index", "", rotate},
		{"rotating, a key the index seals with, in the cache", "the index", "the cache", rotate},
		{"removing, a key HEAD seals with, on the default branch", "HEAD", "the default branch", remove("Lee")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, kimID, newIdentity(t).Recipient().String())
			later, err := crypt.NewKey(made)
			if err != nil {
				t.Fatal(err)
			}
			laterOnly, err := crypt.NewRing(later)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{".ledger/now.md": sealed(t, e.ring, "# Now\n"), ".ledger/later.md": sealed(t, laterOnly, "written after a key change\n")}
			switch tt.knownBy {
			case "the cache":
				if _, err := unlock.CacheIn(filepath.Join(e.root, ".git")).Add(t.Context(), unlock.Opens(laterOnly)); err != nil {
					t.Fatal(err)
				}
			case "the default branch":
				both, err := e.ring.Merge(laterOnly)
				if err != nil {
					t.Fatal(err)
				}
				files[".ledger/access/"+leeID] = string(lockFor(t, both, e.lee.Recipient()))
			}
			if tt.where == "HEAD" {
				e.git.Tree("head", files)
			} else {
				e.setIndex(files)
			}
			before := e.accessFiles(t)

			err = tt.act(t.Context(), e.access(), e.project(t), e.held())

			want := "the ring your key opens lacks the project keys " + string(later.ID()) + ", which lines of the record are sealed with, so locking it again would lock everyone out of those lines"
			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			wantFix := "ask someone whose access file holds " + string(later.ID()) + " to make this change"
			if tt.knownBy != "" {
				wantFix = "merge the default branch into this one, so its access files hold " + string(later.ID()) + ", then run this again"
			}
			if !ok || err.Error() != want || fixer.Fix() != wantFix {
				t.Errorf("%s = %v; want %q, and the fix %q", tt.name, err, want, wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("%s, refused, changed .ledger/access or staged, ran %q", tt.name, ran(e.git))
			}
		})
	}
}

func TestTheChangesOfAccessRefuseAndWriteNothing(t *testing.T) {
	other := newIdentity(t)
	request := "recipient: " + other.Recipient().String() + "\n"
	tests := []struct {
		name     string
		settings string            // .ledger.toml, where it isn't the encrypted world's
		files    map[string]string // more files in .ledger/access, by name
		stranger bool              // whether the machine holds another's key, not lee's
		act      act
		want     string
		wantFix  string
	}{
		{
			name: "adding for Claude",
			act:  add("Claude", other.Recipient().String()),
			want: "no access is given to Claude, who works in a person's session, with their key",
		},
		{
			name: "adding for a contact",
			act:  add("Counsel", other.Recipient().String()),
			want: "Counsel is a contact, outside Ledger, who holds no access: give it to one of the people",
		},
		{
			name:    "adding for someone not yet one of the people",
			act:     add("Pat", other.Recipient().String()),
			want:    "Pat isn't one of the people, and access is given only to one of them",
			wantFix: "Pat joins first, on their own machine, with ledger join --name NAME, which asks for access; then grant it with ledger access add NAME",
		},
		{
			name: "adding for one of the people who has an access file already",
			act:  add("LEE", other.Recipient().String()),
			want: "Lee has access already: .ledger/access/" + leeID + " is theirs, and a person keeps one access file",
		},
		{
			name:    "adding for one of the people who has asked",
			files:   map[string]string{samID + ".request": request},
			act:     add("Sam", other.Recipient().String()),
			want:    "Sam has asked for access already, in .ledger/access/" + samID + ".request, with the public key of their own key",
			wantFix: "grant it, with ledger access add Sam",
		},
		{
			name:    "adding a key that isn't post-quantum",
			act:     add("Sam", classicRecipient),
			want:    "can't give that key access: the public key isn't an age post-quantum key, which starts age1pq1",
			wantFix: "give the public key ledger key new or ledger key list printed, whole",
		},
		{
			name:     "adding where the record isn't encrypted",
			settings: settingsText,
			act:      add("Sam", other.Recipient().String()),
			want:     "the record isn't encrypted: .ledger.toml doesn't set encrypt = true",
			wantFix:  "turn encryption on first, with ledger encrypt on",
		},
		{
			name:     "adding where the record is locked",
			stranger: true,
			act:      add("Sam", other.Recipient().String()),
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:    "removing the last access file",
			act:     remove("Lee"),
			want:    "Lee's is the only access file, and taking it away would lock everyone out of the record",
			wantFix: "give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY",
		},
		{
			name:    "removing the last access file, a request beside it",
			files:   map[string]string{samID + ".request": request},
			act:     remove("Lee"),
			want:    "Lee's is the only access file, and taking it away would lock everyone out of the record",
			wantFix: "give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY",
		},
		{
			name: "removing one of the people with no access",
			act:  remove("Sam"),
			want: "Sam has no access to take away: there's no .ledger/access/" + samID,
		},
		{
			name:    "removing one of the people who has only asked",
			files:   map[string]string{samID + ".request": request},
			act:     remove("Sam"),
			want:    "Sam has no access to take away: .ledger/access/" + samID + ".request asks for it, and gives none until granted",
			wantFix: "to turn the request down, take it out with git rm .ledger/access/" + samID + ".request",
		},
		{
			name:    "removing someone not one of the people",
			act:     remove("laptop"),
			want:    "laptop isn't one of the people, so has no access to take away",
			wantFix: "name one of the people, by their name or their id, as .ledger/people.toml lists them",
		},
		{
			name:     "removing where the record is locked",
			files:    map[string]string{kimID: request},
			stranger: true,
			act:      remove("Kim"),
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:     "rotating where the record isn't encrypted",
			settings: settingsText,
			act:      rotate,
			want:     "the record isn't encrypted: .ledger.toml doesn't set encrypt = true",
			wantFix:  "turn encryption on first, with ledger encrypt on",
		},
		{
			name:     "rotating where the record is locked",
			stranger: true,
			act:      rotate,
			want:     "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:  access.GetAccess,
		},
		{
			name:     "rotating a record of a format before access files by person",
			settings: "format = 6\nowner = \"Lee\"\nencrypt = true\n",
			act:      rotate,
			want:     "the record is format 6, whose access files are named for keys, and from format 7 each is named by its person's id",
			wantFix:  "run ledger migrate, which names them so, then run the command again",
		},
		{
			name:  "rotating with a file in access named for no one",
			files: map[string]string{"desk": request},
			act:   rotate,
			want:  ".ledger/access/desk names no one: an access file is named by the id of one of the people, and a request by their id and .request",
			wantFix: "take it out with git rm .ledger/access/desk, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them; " +
				"then run the command again",
		},
		{
			name:  "rotating with a request holding a ring",
			files: map[string]string{samID + ".request": lockedFor(t, other)},
			act:   rotate,
			want:  ".ledger/access/" + samID + ".request holds a ring, and a request holds only a public key, as nothing locks the ring for a request",
			wantFix: "take it out with git rm .ledger/access/" + samID + ".request, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it is for asks again with ledger join, for someone with access to grant them; " +
				"then run the command again",
		},
		{
			name:    "rotating with a person's access file that isn't one",
			files:   map[string]string{kimID: "who has access\n"},
			act:     rotate,
			want:    ".ledger/access/" + kimID + " isn't an access file: the first line isn't \"recipient: \" and a public key",
			wantFix: "move it out of .ledger/access; then run the command again",
		},
		{
			name:    "rotating with a person's request that isn't one",
			files:   map[string]string{kimID + ".request": "please\n"},
			act:     rotate,
			want:    ".ledger/access/" + kimID + ".request isn't a request for access: the first line isn't \"recipient: \" and a public key",
			wantFix: "move it out of .ledger/access; then run the command again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			if tt.settings != "" {
				writeFile(t, filepath.Join(e.root, ".ledger.toml"), tt.settings)
			}
			for name, text := range tt.files {
				writeFile(t, filepath.Join(e.root, ".ledger", "access", name), text)
			}
			held := e.held()
			if tt.stranger {
				held = []age.Identity{other}
			}
			before := e.accessFiles(t)

			err := tt.act(t.Context(), e.access(), e.project(t), held)

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("%s = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), tt.want, tt.wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) {
				t.Errorf("%s, refused, changed .ledger/access: %d files, want the %d as they were", tt.name, len(got), len(before))
			}
			if adds(e.git) {
				t.Errorf("%s, refused, ran %q; want nothing staged", tt.name, ran(e.git))
			}
			if added := e.keysAdded(t); len(added) != 0 {
				t.Errorf("%s, refused, left %v in the cache", tt.name, added)
			}
		})
	}
}

// lockedFor is an access file locking a ring of its own for id's key.
func lockedFor(t *testing.T, id *age.HybridIdentity) string {
	t.Helper()
	key, err := crypt.NewKey(made)
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(lockFor(t, ring, id.Recipient().String()))
}

// act is a change of access, made with a machine's keys, held.
type act func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error

func add(who, recipient string) act {
	return func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Add(ctx, p, held, who, recipient)
		return err
	}
}

func remove(who string) act {
	return func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Remove(ctx, p, held, who)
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
	stageKim := "add -- :(top,literal).ledger/access/" + kimID
	tests := []struct {
		name    string
		fail    string // the git add that changes the index, then fails, if one does
		locked  bool   // whether .ledger/access can't be written
		act     act
		command string
	}{
		{name: "adding, staging", fail: stageKim, act: add("Kim", newIdentity(t).Recipient().String()), command: "ledger access add"},
		{name: "adding, writing", locked: true, act: add("Kim", newIdentity(t).Recipient().String()), command: "ledger access add"},
		{name: "removing, staging", fail: stageAccess, act: remove("Sam"), command: "ledger access remove"},
		{name: "removing, writing", locked: true, act: remove("Sam"), command: "ledger access remove"},
		{name: "rotating, staging", fail: stageAccess, act: rotate, command: "ledger access rotate"},
		{name: "rotating, writing", locked: true, act: rotate, command: "ledger access rotate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.lock(t, samID, newIdentity(t).Recipient().String())
			before, indexed := e.accessFiles(t), e.listing(t, listAccess)
			a := e.access()
			if tt.fail != "" {
				a.Git = stagesThenFails{e.world, tt.fail}
			}
			if tt.locked {
				lockFolder(t, filepath.Join(e.root, ".ledger", "access"))
			}

			err := tt.act(t.Context(), a, e.project(t), e.held())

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
			if got, ok := putBackWith(e.git); ok != (tt.fail != "") || ok && !strings.HasSuffix(got, indexed) {
				t.Errorf("%s failing put the index back with %q, %t; want %t, ending in what it held before, %q", tt.name, got, ok, tt.fail != "", indexed)
			}
			if added := e.keysAdded(t); len(added) != 0 {
				t.Errorf("%s failing left %v in the cache, want the key it made taken out", tt.name, added)
			}
		})
	}
}

// stagesThenFails is git as w fakes it, but for the add at, which changes
// the index, then fails, as a git add stopped once it wrote the index
// would.
type stagesThenFails struct {
	w  *world
	at string
}

func (s stagesThenFails) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	if strings.Join(cmd.Args, " ") != s.at {
		return staging{s.w}.Run(ctx, cmd)
	}
	s.w.index[".ledger/access/staged"] = "staged\n"
	s.w.git.Index(s.w.index)
	return indexLocked, &gittest.ExitError{Code: 128}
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
	e.lock(t, samID, newIdentity(t).Recipient().String())
	before := e.accessFiles(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := e.access()
	a.Git = interrupting{next: a.Git, at: stageAccess, cancel: cancel}

	_, err := a.Remove(ctx, e.project(t), e.held(), "Sam")

	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "so access stays as it was") {
		t.Fatalf("Remove(Sam) interrupted at staging = %v; want it interrupted, access as it was", err)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) {
		t.Errorf("Remove(Sam) interrupted left .ledger/access holding %d files, want the %d before, each as it was", len(got), len(before))
	}
	if added := e.keysAdded(t); len(added) != 0 {
		t.Errorf("Remove(Sam) interrupted left %v in the cache, want the key it made taken out", added)
	}
}

func TestListNamesEachAccessFileAndRequestAndItsPublicKeyPassingOverDotfiles(t *testing.T) {
	e := newEncryptedWorld(t)
	sam := newIdentity(t).Recipient().String()
	e.ask(t, sam)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", ".DS_Store"), "a file manager's\n")

	got, err := e.access().List(t.Context(), e.project(t))

	want := []encryption.Holder{
		{Name: leeID, Person: leeID, Recipient: e.lee.Recipient()},
		{Name: samID + ".request", Person: samID, Recipient: sam, Request: true},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List() = %+v, %v; want %+v, Sam's a request, locking no ring", got, err, want)
	}
}

func TestListRefusesARecordThatIsntEncrypted(t *testing.T) {
	e := newEncryptedWorld(t)
	writeFile(t, filepath.Join(e.root, ".ledger.toml"), settingsText)

	got, err := e.access().List(t.Context(), e.project(t))

	if want := "the record isn't encrypted: .ledger.toml doesn't set encrypt = true"; err == nil || err.Error() != want {
		t.Errorf("List() = %+v, %v; want %q", got, err, want)
	}
}

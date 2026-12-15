package unlock_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/unlock"
)

// made is when the tests' project keys were made, give or take a day.
var made = time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC)

const (
	branchTip = "1111111111111111111111111111111111111111"
	mainTip   = "2222222222222222222222222222222222222222"
	headTip   = "3333333333333333333333333333333333333333"
)

func newIdentity(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatalf("GenerateHybridIdentity() error = %v", err)
	}
	return id
}

// ringMadeAt is a ring of one new key, made at when.
func ringMadeAt(t *testing.T, when time.Time) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(when)
	if err != nil {
		t.Fatalf("NewKey() error = %v", err)
	}
	r, err := crypt.NewRing(k)
	if err != nil {
		t.Fatalf("NewRing() error = %v", err)
	}
	return r
}

// accessFile is the text of an access file locking ring for id.
func accessFile(t *testing.T, ring crypt.Ring, id *age.HybridIdentity) string {
	t.Helper()
	f, err := access.Lock(ring, id.Recipient().String())
	if err != nil {
		t.Fatalf("Lock(%v) error = %v", ring, err)
	}
	return string(f.Encode())
}

// sealed is text sealed under ring.
func sealed(t *testing.T, ring crypt.Ring, text string) []byte {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatalf("Seal(%q) error = %v", text, err)
	}
	return out
}

func verify(rev string) string {
	return "rev-parse --verify --quiet --end-of-options " + rev + "^{commit}"
}

// withCommit is fake holding files in the commit rev names, as id.
func withCommit(fake *gittest.Runner, rev, id string, files map[string]string) *gittest.Runner {
	return fake.Stdout(verify(rev), id+"\n").Stdout(verify(id), id+"\n").Tree(id, files)
}

// onlyMain is a fake whose default branch is main, with no remote, its tip
// mainTip.
func onlyMain() *gittest.Runner {
	return gittest.New().Stdout("remote", "").Stdout(verify("refs/heads/main"), mainTip+"\n")
}

// finder is a Finder reading git from fake, the cache in a folder of its
// own, and holding the keys ids.
func finder(t *testing.T, fake git.Runner, ids ...age.Identity) unlock.Finder {
	t.Helper()
	return unlock.Finder{
		Repo:  git.Repo{Runner: fake},
		Cache: unlock.CacheIn(filepath.Join(t.TempDir(), ".git")),
		Keys:  func() ([]age.Identity, error) { return ids, nil },
	}
}

func keyIDs(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

func newestID(r crypt.Ring) crypt.KeyID {
	k, _ := r.Newest()
	return k.ID()
}

func TestOpeningOpensTheAccessFilesInTheCommitGitIsCheckingOut(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New(), branchTip, branchTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	stored := sealed(t, ring, "a line\n")

	got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), branchTip, stored)

	if err != nil || string(got.Open(stored)) != "a line\n" {
		t.Errorf("Opening(%s) = %v, %v; want the ring the commit's access file locks", branchTip, got, err)
	}
}

func TestOpeningTurnsToHEADWhereTheCommitGivenLocksNoKeyItNeeds(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New(), branchTip, branchTip, map[string]string{".ledger/now.md": "x\n"})
	fake = withCommit(fake, "HEAD", headTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	stored := sealed(t, ring, "a line\n")

	got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), branchTip, stored)

	if err != nil || string(got.Open(stored)) != "a line\n" {
		t.Errorf("Opening(%s) = %v, %v; want the ring HEAD's access file locks", branchTip, got, err)
	}
}

func TestOpeningAsksGitNothingWhereTheCacheHoldsEveryKey(t *testing.T) {
	ring := ringMadeAt(t, made)
	fake := gittest.New()
	f := finder(t, fake, newIdentity(t))
	if _, err := f.Cache.Add(unlock.Opens(ring)); err != nil {
		t.Fatal(err)
	}
	stored := sealed(t, ring, "a line\n")

	got, err := f.Keyring().Opening(t.Context(), branchTip, stored)

	if err != nil || string(got.Open(stored)) != "a line\n" || len(fake.Ran()) != 0 {
		t.Errorf("Opening() with the key cached = %v, %v, running %d git commands; want the cached ring and none", got, err, len(fake.Ran()))
	}
}

func TestOpeningReadsEachCommitOnceAProcess(t *testing.T) {
	lee := newIdentity(t)
	fake := withCommit(gittest.New(), branchTip, branchTip, map[string]string{".ledger/access/lee": accessFile(t, ringMadeAt(t, made), lee)})
	fake = withCommit(fake, "HEAD", branchTip, nil)
	keyring := finder(t, fake, lee).Keyring()
	stored := sealed(t, ringMadeAt(t, made), "under a key no access file locks\n")

	for range 3 {
		if _, err := keyring.Opening(t.Context(), branchTip, stored); err != nil {
			t.Fatalf("Opening() error = %v", err)
		}
	}

	if ran := len(fake.Ran()); ran > 6 {
		t.Errorf("Opening() three times ran %d git commands, want each commit read once", ran)
	}
}

func TestOpeningWithNoKeysOnTheMachineAsksGitNothing(t *testing.T) {
	fake := gittest.New()
	stored := sealed(t, ringMadeAt(t, made), "a line\n")

	got, err := finder(t, fake).Keyring().Opening(t.Context(), branchTip, stored)

	if err != nil || len(got.Keys()) != 0 || len(fake.Ran()) != 0 {
		t.Errorf("Opening() with no keys = %v, %v, running %d git commands; want no ring and none", got, err, len(fake.Ran()))
	}
}

func TestOpeningSkipsAccessFilesItCantOpen(t *testing.T) {
	lee, sam := newIdentity(t), newIdentity(t)
	ring := ringMadeAt(t, made)
	keptOnlyItsKey := "recipient: " + lee.Recipient().String() + "\n"
	fake := withCommit(gittest.New(), branchTip, branchTip, map[string]string{
		".ledger/access/lee":    accessFile(t, ring, lee),
		".ledger/access/old":    keptOnlyItsKey,
		".ledger/access/sam":    accessFile(t, ringMadeAt(t, made), sam),
		".ledger/access/README": "not an access file\n",
	})
	stored := sealed(t, ring, "a line\n")

	got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), branchTip, stored)

	if want := keyIDs(ring); err != nil || !slices.Equal(keyIDs(got), want) {
		t.Errorf("Opening() = %v, %v; want only lee's ring, %v", got, err, want)
	}
}

func TestOpeningCachesWhatItFindsAsKeysThatOnlyOpen(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New(), branchTip, branchTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	f := finder(t, fake, lee)

	if _, err := f.Keyring().Opening(t.Context(), branchTip, sealed(t, ring, "x\n")); err != nil {
		t.Fatalf("Opening() error = %v", err)
	}

	cached, err := f.Cache.Read()
	if err != nil || !slices.Equal(keyIDs(cached.Opening()), keyIDs(ring)) || len(cached.Sealing().Keys()) != 0 {
		t.Errorf("the cache holds %v sealing %v, %v; want %v, sealing nothing", cached.Opening(), cached.Sealing(), err, ring)
	}
}

func TestSealingIsTheNewestKeyOnTheDefaultBranch(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(onlyMain(), mainTip, mainTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	f := finder(t, fake, lee)

	got, err := f.Keyring().Sealing(t.Context())

	if err != nil || newestID(got) != newestID(ring) {
		t.Errorf("Sealing() = %v, %v; want the default branch's %v", got, err, ring)
	}
	if cached, err := f.Cache.Read(); err != nil || newestID(cached.Sealing()) != newestID(ring) {
		t.Errorf("the cache seals with %v, %v; want %v", cached.Sealing(), err, ring)
	}
}

func TestAKeyFoundOnlyOnAnotherBranchOpensButNeverSeals(t *testing.T) {
	lee := newIdentity(t)
	ours := ringMadeAt(t, made)
	planted, err := ours.Merge(ringMadeAt(t, made.AddDate(10, 0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	fake := withCommit(onlyMain(), mainTip, mainTip, map[string]string{".ledger/access/lee": accessFile(t, ours, lee)})
	fake = withCommit(fake, branchTip, branchTip, map[string]string{".ledger/access/lee": accessFile(t, planted, lee)})
	keyring := finder(t, fake, lee).Keyring()
	underPlanted := sealed(t, planted, "a line on the branch\n")

	opening, err := keyring.Opening(t.Context(), branchTip, underPlanted)
	if err != nil || string(opening.Open(underPlanted)) != "a line on the branch\n" {
		t.Fatalf("Opening(the branch) = %v, %v; want its lines opened", opening, err)
	}
	sealing, err := keyring.Sealing(t.Context())

	if err != nil || newestID(sealing) != newestID(ours) {
		t.Errorf("Sealing() after the branch was opened = %v, %v; want the default branch's %v, never the key made later", sealing, err, ours)
	}
}

func TestAKeyMadeOnTheMachineSeals(t *testing.T) {
	ring := ringMadeAt(t, made)
	f := finder(t, onlyMain().Exit(verify(mainTip), 1), newIdentity(t))
	if _, err := f.Cache.Add(unlock.Seals(ring)); err != nil {
		t.Fatal(err)
	}

	got, err := f.Keyring().Sealing(t.Context())

	if err != nil || newestID(got) != newestID(ring) {
		t.Errorf("Sealing() = %v, %v; want the key made here, %v", got, err, ring)
	}
}

func TestSealingWithNoKeysAsksGitNothing(t *testing.T) {
	fake := gittest.New()

	got, err := finder(t, fake).Keyring().Sealing(t.Context())

	if err != nil || len(got.Keys()) != 0 || len(fake.Ran()) != 0 {
		t.Errorf("Sealing() with no keys = %v, %v, running %d git commands; want no ring and none", got, err, len(fake.Ran()))
	}
}

func TestAKeyringFailsWhereTheMachinesKeysCantBeRead(t *testing.T) {
	unreadable := errors.New("the keys folder can't be read")
	f := finder(t, gittest.New())
	f.Keys = func() ([]age.Identity, error) { return nil, unreadable }

	_, err := f.Keyring().Opening(t.Context(), branchTip, sealed(t, ringMadeAt(t, made), "x\n"))

	if !errors.Is(err, unreadable) {
		t.Errorf("Opening() error = %v, want the keys' error", err)
	}
}

func TestCacheGivesBackWhatWasAddedAndWhichKeysSeal(t *testing.T) {
	opens, seals := ringMadeAt(t, made), ringMadeAt(t, made.Add(time.Hour))
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	for _, r := range []unlock.Rings{unlock.Opens(opens), unlock.Seals(seals)} {
		if _, err := cache.Add(r); err != nil {
			t.Fatalf("Add(%v) error = %v", r.Opening(), err)
		}
	}

	got, err := cache.Read()

	if want := slices.Concat(keyIDs(opens), keyIDs(seals)); err != nil || !slices.Equal(keyIDs(got.Opening()), want) {
		t.Errorf("Read() opens %v, %v; want %v", got.Opening(), err, want)
	}
	if want := keyIDs(seals); !slices.Equal(keyIDs(got.Sealing()), want) {
		t.Errorf("Read() seals with %v; want %v alone", got.Sealing(), want)
	}
}

func TestCacheIsReadableByItsOwnerAloneInAFolderOnlyTheyCanOpen(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))

	if _, err := cache.Add(unlock.Seals(ringMadeAt(t, made))); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	for path, want := range map[string]os.FileMode{string(cache): 0o600, filepath.Dir(string(cache)): 0o700} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s is %v, %v; want %v", path, info.Mode().Perm(), err, want)
		}
	}
}

func TestCacheWritesNothingWhereNothingIsNew(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))

	if _, err := cache.Add(unlock.Rings{}); err != nil {
		t.Fatalf("Add(nothing) error = %v", err)
	}

	if _, err := os.Stat(string(cache)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cache after adding nothing: %v, want no file", err)
	}
}

func TestCacheReadRefusesAKeyMarkedToSealThatItDoesntHold(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	if _, err := cache.Add(unlock.Opens(ringMadeAt(t, made))); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(string(cache))
	if err != nil {
		t.Fatal(err)
	}
	forged := []byte(string(text[:len(text)-len(`[]}`)]) + `["0badc0de"]}`)
	if err := os.WriteFile(string(cache), forged, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := cache.Read(); err == nil {
		t.Errorf("Read() of %s = no error, want refused", forged)
	}
}

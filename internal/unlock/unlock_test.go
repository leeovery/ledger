package unlock_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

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

// refs is git's listing of the branch tips, as TipsHolding asks it.
const refs = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"

// withBranches is fake whose branches are at tips, each holding a folder of
// access files of its own, those files seeded apart.
func withBranches(fake *gittest.Runner, tips ...string) *gittest.Runner {
	var listed, held strings.Builder
	for i, tip := range tips {
		fmt.Fprintf(&listed, "%s refs/heads/b%d \n", tip, i)
		fmt.Fprintf(&held, "%040d tree 60\n", i)
	}
	fake = fake.Stdout(refs, listed.String())
	if len(tips) == 0 {
		return fake
	}
	return fake.Stdout("cat-file --batch-check", held.String())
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

// noAccess is a record holding no access file.
var noAccess = map[string]string{".ledger/now.md": "x\n"}

// TestOpeningTheIndexReadsItsOwnAccessFilesFirst is a merge git commits
// itself, of a branch from before encryption: only the index, which the
// merge wrote, locks the key.
func TestOpeningTheIndexReadsItsOwnAccessFilesFirst(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := gittest.New().Index(map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	stored := sealed(t, ring, "a line\n")

	got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), "", stored)

	if err != nil || string(got.Open(stored)) != "a line\n" || len(fake.Ran()) != 2 {
		t.Errorf("Opening(the index) = %v, %v, running %d git commands; want the ring the index's access file locks, read alone", got, err, len(fake.Ran()))
	}
}

func TestOpeningTheIndexTurnsToTheCommitAMergeCherryPickOrRebaseJoins(t *testing.T) {
	joining := []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"}
	for _, under := range joining {
		t.Run(under, func(t *testing.T) {
			lee := newIdentity(t)
			ring := ringMadeAt(t, made)
			fake := withCommit(gittest.New().Index(noAccess), "HEAD", headTip, noAccess)
			for _, rev := range joining {
				fake = fake.Exit(verify(rev), 1)
			}
			fake = withCommit(fake, under, branchTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
			stored := sealed(t, ring, "a line\n")

			got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), "", stored)

			if err != nil || string(got.Open(stored)) != "a line\n" {
				t.Errorf("Opening(the index) with %s under way = %v, %v; want the ring its access file locks", under, got, err)
			}
		})
	}
}

func TestOpeningTheIndexWithNothingUnderWayFindsOnlyWhatHEADLocks(t *testing.T) {
	fake := withBranches(nothingUnderWay(withCommit(gittest.New().Index(noAccess), "HEAD", headTip, noAccess)))
	stored := sealed(t, ringMadeAt(t, made), "a line\n")

	got, err := finder(t, fake, newIdentity(t)).Keyring().Opening(t.Context(), "", stored)

	if err != nil || len(got.Keys()) != 0 {
		t.Errorf("Opening(the index) with nothing under way = %v, %v; want no ring, and no error", got, err)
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
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ring)); err != nil {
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
	fake = withBranches(withCommit(fake, "HEAD", branchTip, nil), branchTip)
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

func TestHoldsKeysIsAKeyCachedOrAPrivateKeyOnTheMachine(t *testing.T) {
	unreadable := errors.New("the keys folder can't be read")
	tests := []struct {
		name    string
		cached  bool
		ids     []age.Identity
		keysErr error
		want    bool
		wantErr error
	}{
		{"a key cached", true, nil, nil, true, nil},
		{"a private key", false, []age.Identity{newIdentity(t)}, nil, true, nil},
		{"neither", false, nil, nil, false, nil},
		{"a key cached, the private keys unread", true, nil, unreadable, true, nil},
		{"no key cached, the private keys unreadable", false, nil, unreadable, false, unreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := finder(t, gittest.New(), tt.ids...)
			f.Keys = func() ([]age.Identity, error) { return tt.ids, tt.keysErr }
			if tt.cached {
				if _, err := f.Cache.Add(t.Context(), unlock.Opens(ringMadeAt(t, made))); err != nil {
					t.Fatal(err)
				}
			}

			got, err := f.Keyring().HoldsKeys()

			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("HoldsKeys() = %v, %v; want %v, %v", got, err, tt.want, tt.wantErr)
			}
		})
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

func TestOpeningOpensWithAccessFilesAloneNeverARequestADotfileOrAFileInAFolder(t *testing.T) {
	for _, path := range []string{".ledger/access/p8nbdy.request", ".ledger/access/.hidden", ".ledger/access/sub/p8nbdy"} {
		t.Run(path, func(t *testing.T) {
			lee := newIdentity(t)
			ring := ringMadeAt(t, made)
			fake := withBranches(withCommit(gittest.New(), "HEAD", headTip, map[string]string{path: accessFile(t, ring, lee)}))
			stored := sealed(t, ring, "a line\n")

			got, err := finder(t, fake, lee).Keyring().Opening(t.Context(), "HEAD", stored)

			if err != nil || len(got.Keys()) != 0 {
				t.Errorf("Opening() with a ring locked for Lee's key in %s = %v, %v; want none opened, as it is no access file", path, keyIDs(got), err)
			}
		})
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
	if err != nil || !slices.Equal(keyIDs(cached.Opening()), keyIDs(ring)) || len(cached.Made().Keys()) != 0 {
		t.Errorf("the cache holds %v, made here %v, %v; want %v, made here none", cached.Opening(), cached.Made(), err, ring)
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
	if cached, err := f.Cache.Read(); err != nil || newestID(cached.Opening()) != newestID(ring) {
		t.Errorf("the cache holds %v, %v; want %v", cached.Opening(), err, ring)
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

// TestAKeyFoundWithNoCommitNamedOpensButNeverSeals plants, at each place
// the index's keys are found, a ring holding a key newer than the default
// branch's, locked to lee's key: it opens what it sealed, but never seals
// (D108).
func TestAKeyFoundWithNoCommitNamedOpensButNeverSeals(t *testing.T) {
	joining := []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"}
	for _, at := range append([]string{"the index"}, joining...) {
		t.Run(at, func(t *testing.T) {
			lee := newIdentity(t)
			ours := ringMadeAt(t, made)
			planted, err := ours.Merge(ringMadeAt(t, made.AddDate(10, 0, 0)))
			if err != nil {
				t.Fatal(err)
			}
			plantedHere := map[string]string{".ledger/access/lee": accessFile(t, planted, lee)}
			fake := withCommit(onlyMain(), mainTip, mainTip, map[string]string{".ledger/access/lee": accessFile(t, ours, lee)})
			fake = withCommit(fake, "HEAD", headTip, noAccess)
			for _, rev := range joining {
				fake = fake.Exit(verify(rev), 1)
			}
			if at == "the index" {
				fake = fake.Index(plantedHere)
			} else {
				fake = withCommit(fake.Index(noAccess), at, branchTip, plantedHere)
			}
			keyring := finder(t, fake, lee).Keyring()
			underPlanted := sealed(t, planted, "a planted line\n")

			opening, err := keyring.Opening(t.Context(), "", underPlanted)
			if err != nil || string(opening.Open(underPlanted)) != "a planted line\n" {
				t.Fatalf("Opening(the index) with the key planted in %s = %v, %v; want its lines opened", at, opening, err)
			}
			sealing, err := keyring.Sealing(t.Context())

			if err != nil || newestID(sealing) != newestID(ours) {
				t.Errorf("Sealing() after a key planted in %s was opened = %v, %v; want the default branch's %v, never the key made later", at, sealing, err, ours)
			}
		})
	}
}

// nothingUnderWay is fake where no merge, cherry-pick or rebase is under way.
func nothingUnderWay(fake *gittest.Runner) *gittest.Runner {
	for _, rev := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"} {
		fake = fake.Exit(verify(rev), 1)
	}
	return fake
}

// TestAKeyFoundOnlyAtABranchTipOpensButNeverSeals is a cherry-pick of a
// commit from a branch whose access files alone lock its key: git names no
// commit, and neither the index, HEAD nor main locks it. The branch's tip
// does: the key opens the picked lines, and never seals (D108).
func TestAKeyFoundOnlyAtABranchTipOpensButNeverSeals(t *testing.T) {
	lee := newIdentity(t)
	ours := ringMadeAt(t, made)
	onBranch, err := ours.Merge(ringMadeAt(t, made.AddDate(10, 0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	onMain := map[string]string{".ledger/access/lee": accessFile(t, ours, lee)}
	fake := nothingUnderWay(withCommit(withCommit(onlyMain(), mainTip, mainTip, onMain).Index(onMain), "HEAD", mainTip, onMain))
	fake = withBranches(withCommit(fake, branchTip, branchTip, map[string]string{".ledger/access/lee": accessFile(t, onBranch, lee)}), mainTip, branchTip)
	keyring := finder(t, fake, lee).Keyring()
	picked := sealed(t, onBranch, "a picked line\n")

	opening, err := keyring.Opening(t.Context(), "", picked)
	if err != nil || string(opening.Open(picked)) != "a picked line\n" {
		t.Fatalf("Opening(the index) of a line only a branch's key opens = %v, %v; want it opened", opening, err)
	}
	sealing, err := keyring.Sealing(t.Context())

	if err != nil || newestID(sealing) != newestID(ours) {
		t.Errorf("Sealing() after a branch's key was found = %v, %v; want main's %v, never the branch's", sealing, err, ours)
	}
}

// clashingRings are two rings of one key each, their secrets different and
// their ids the same, 73932828: crypt's tests found them.
var clashingRings = [2]string{
	`{"keys":[{"id":"73932828","made":"2026-12-01T09:00:00Z","key":"3aSfZOymgnrD6nuv+hqxQfak6dcwnnzETZA09Uhg4cF0kMl9uAIMt1YZZSgQA/Pd0ZqJhX8JasdoiHKdUtNVCw=="}]}`,
	`{"keys":[{"id":"73932828","made":"2026-12-15T21:00:00Z","key":"apBdSHtf3UeSN7Z7jQTNsJyVeAW9s6hjEVnRoOoclE1Uqb2H+cGFqoE2usxykathe+MC5LecVNpgCNpmO5ZIpQ=="}]}`,
}

func decodeRing(t *testing.T, text string) crypt.Ring {
	t.Helper()
	r, err := crypt.DecodeRing([]byte(text))
	if err != nil {
		t.Fatalf("DecodeRing(%s) error = %v", text, err)
	}
	return r
}

// lockedGarbage is the text of an access file for id whose locked ring,
// once opened, isn't a ring.
func lockedGarbage(t *testing.T, id *age.HybridIdentity) string {
	t.Helper()
	var locked bytes.Buffer
	armored := armor.NewWriter(&locked)
	w, err := age.Encrypt(armored, id.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("not a ring")); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(w.Close(), armored.Close()); err != nil {
		t.Fatal(err)
	}
	return "recipient: " + id.Recipient().String() + "\n" + locked.String()
}

// TestOpeningPassesOverAPlaceItCantOpenAndFindsTheKeyAtTheNext is a
// cherry-pick of a line whose key only one branch holds, while an access
// file at HEAD or on another branch is broken: the key is found all the
// same. HEAD's error comes with the ring; another branch's is warned of.
func TestOpeningPassesOverAPlaceItCantOpenAndFindsTheKeyAtTheNext(t *testing.T) {
	lee := newIdentity(t)
	ours := decodeRing(t, clashingRings[0])
	onMain := map[string]string{".ledger/access/lee": accessFile(t, ours, lee)}
	garbage := map[string]string{".ledger/access/lee": lockedGarbage(t, lee)}
	clash := map[string]string{".ledger/access/lee": accessFile(t, decodeRing(t, clashingRings[1]), lee)}
	tests := []struct {
		name         string
		head, broken map[string]string // HEAD's files, and a branch's before the one with the key
		failed       string            // the commit Opening's error names, "" for none
		warned       string            // the commit the warning names, "" for none
	}{
		{"garbage locked to the machine's key on a branch", onMain, garbage, "", branchTip},
		{"a key whose id a key here has on a branch", onMain, clash, "", branchTip},
		{"garbage locked to the machine's key at HEAD", garbage, onMain, mainTip, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := nothingUnderWay(withCommit(gittest.New().Index(onMain), "HEAD", mainTip, tt.head))
			fake = withCommit(fake, branchTip, branchTip, tt.broken)
			onBranch := ringMadeAt(t, made.AddDate(10, 0, 0))
			fake = withBranches(withCommit(fake, headTip, headTip, map[string]string{".ledger/access/lee": accessFile(t, onBranch, lee)}), branchTip, headTip)
			f := finder(t, fake, lee)
			var warned []error
			f.Warn = func(err error) { warned = append(warned, err) }
			picked := sealed(t, onBranch, "a picked line\n")

			opening, err := f.Keyring().Opening(t.Context(), "", picked)

			if got := string(opening.Open(picked)); got != "a picked line\n" {
				t.Errorf("Opening(the index) past a broken place opened %q, want the line the branch's key opens", got)
			}
			if !names(err, tt.failed) {
				t.Errorf("Opening(the index) past a broken place error = %v, want one naming %q, none for \"\"", err, tt.failed)
			}
			if got := errors.Join(warned...); !names(got, tt.warned) || len(warned) > 1 {
				t.Errorf("Opening(the index) past a broken place warned of %v, want once, naming %q, none for \"\"", warned, tt.warned)
			}
		})
	}
}

// names reports whether err names commit, or is nil where commit is "".
func names(err error, commit string) bool {
	if commit == "" {
		return err == nil
	}
	return err != nil && strings.Contains(err.Error(), commit)
}

func TestOpeningWarnsOfABrokenBranchOnceAProcess(t *testing.T) {
	lee := newIdentity(t)
	fake := nothingUnderWay(withCommit(gittest.New().Index(noAccess), "HEAD", headTip, noAccess))
	fake = withBranches(withCommit(fake, branchTip, branchTip, map[string]string{".ledger/access/lee": lockedGarbage(t, lee)}), branchTip)
	f := finder(t, fake, lee)
	warned := 0
	f.Warn = func(error) { warned++ }
	keyring := f.Keyring()
	stored := sealed(t, ringMadeAt(t, made), "under a key no access file locks\n")

	for range 3 {
		if _, err := keyring.Opening(t.Context(), "", stored); err != nil {
			t.Fatalf("Opening() error = %v", err)
		}
	}

	if warned != 1 {
		t.Errorf("Opening() three times past a broken branch warned %d times, want once", warned)
	}
}

func TestOpeningListsTheBranchTipsOnceAProcess(t *testing.T) {
	fake := withBranches(nothingUnderWay(withCommit(gittest.New().Index(noAccess), "HEAD", headTip, noAccess)), branchTip)
	fake = withCommit(fake, branchTip, branchTip, noAccess)
	keyring := finder(t, fake, newIdentity(t)).Keyring()
	stored := sealed(t, ringMadeAt(t, made), "under a key no access file locks\n")

	for range 3 {
		if _, err := keyring.Opening(t.Context(), "", stored); err != nil {
			t.Fatalf("Opening() error = %v", err)
		}
	}

	listed := 0
	for _, cmd := range fake.Ran() {
		if strings.Join(cmd.Args, " ") == refs {
			listed++
		}
	}
	if listed != 1 {
		t.Errorf("Opening() three times listed the branch tips %d times, want once", listed)
	}
}

func TestAKeyMadeOnTheMachineSealsWhileAnAccessFileInTheIndexLocksIt(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := onlyMain().Exit(verify(mainTip), 1).Index(map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	f := finder(t, fake, lee)
	if _, err := f.Cache.Add(t.Context(), unlock.MadeHere(ring)); err != nil {
		t.Fatal(err)
	}

	got, err := f.Keyring().Sealing(t.Context())

	if err != nil || newestID(got) != newestID(ring) {
		t.Errorf("Sealing() = %v, %v; want the key made here, %v", got, err, ring)
	}
}

// TestAKeyMadeHereSealsNothingOnceItsEncryptOnIsUndone: encrypt on made a
// key here and was undone, then a teammate's older key arrived on main; the
// key made here, newer, locked by no access file in the index, never seals.
func TestAKeyMadeHereSealsNothingOnceItsEncryptOnIsUndone(t *testing.T) {
	lee := newIdentity(t)
	teammates := ringMadeAt(t, made)
	undone := ringMadeAt(t, made.Add(time.Hour))
	onMain := map[string]string{".ledger/access/lee": accessFile(t, teammates, lee)}
	fake := withCommit(onlyMain(), mainTip, mainTip, onMain).Index(onMain)
	f := finder(t, fake, lee)
	if _, err := f.Cache.Add(t.Context(), unlock.MadeHere(undone)); err != nil {
		t.Fatal(err)
	}

	got, err := f.Keyring().Sealing(t.Context())

	if err != nil || newestID(got) != newestID(teammates) {
		t.Errorf("Sealing() = %v, %v; want main's %v, never %v, made here by an encrypt on undone", got, err, teammates, undone)
	}
}

func TestUnstagedIsAKeyMadeHereThatNoAccessFileInTheIndexLocks(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	tests := []struct {
		name  string
		index map[string]string
		ids   []age.Identity
		want  bool
	}{
		{"the index locks it", map[string]string{".ledger/access/lee": accessFile(t, ring, lee)}, []age.Identity{lee}, false},
		{"the index doesn't", map[string]string{}, []age.Identity{lee}, true},
		{"no key on the machine to open an access file", map[string]string{}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := finder(t, onlyMain().Exit(verify(mainTip), 1).Index(tt.index), tt.ids...)
			if _, err := f.Cache.Add(t.Context(), unlock.MadeHere(ring)); err != nil {
				t.Fatal(err)
			}
			keyring := f.Keyring()

			if _, err := keyring.Sealing(t.Context()); err != nil {
				t.Fatal(err)
			}

			if got := keyring.Unstaged(); got != tt.want {
				t.Errorf("Unstaged() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestSealingReadsTheDefaultBranchAgainAfterAFailedRead(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New().Stdout(verify("refs/heads/main"), mainTip+"\n"), mainTip, mainTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	keyring := finder(t, fake, lee).Keyring()
	if _, err := keyring.Sealing(t.Context()); err == nil {
		t.Fatal("Sealing() with git failing to list the remotes = no error, want it failed")
	}
	fake.Stdout("remote", "")

	got, err := keyring.Sealing(t.Context())

	if err != nil || newestID(got) != newestID(ring) {
		t.Errorf("Sealing() once git answers = %v, %v; want main's %v", got, err, ring)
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

func TestCacheGivesBackWhatWasAddedAndWhichKeysWereMadeHere(t *testing.T) {
	opens, seals := ringMadeAt(t, made), ringMadeAt(t, made.Add(time.Hour))
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	for _, r := range []unlock.Rings{unlock.Opens(opens), unlock.MadeHere(seals)} {
		if _, err := cache.Add(t.Context(), r); err != nil {
			t.Fatalf("Add(%v) error = %v", r.Opening(), err)
		}
	}

	got, err := cache.Read()

	if want := slices.Concat(keyIDs(opens), keyIDs(seals)); err != nil || !slices.Equal(keyIDs(got.Opening()), want) {
		t.Errorf("Read() opens %v, %v; want %v", got.Opening(), err, want)
	}
	if want := keyIDs(seals); !slices.Equal(keyIDs(got.Made()), want) {
		t.Errorf("Read() marks %v made here; want %v alone", got.Made(), want)
	}
}

func TestCacheIsReadableByItsOwnerAloneInAFolderOnlyTheyCanOpen(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))

	if _, err := cache.Add(t.Context(), unlock.MadeHere(ringMadeAt(t, made))); err != nil {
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

	if _, err := cache.Add(t.Context(), unlock.Rings{}); err != nil {
		t.Fatalf("Add(nothing) error = %v", err)
	}

	if _, err := os.Stat(string(cache)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cache after adding nothing: %v, want no file", err)
	}
}

func TestCacheReadTakesACacheThatWontDecodeAsEmptySayingHowToClearIt(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	if _, err := cache.Add(t.Context(), unlock.Opens(ringMadeAt(t, made))); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(string(cache))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, text string
	}{
		{"not JSON", "{not json"},
		{"a key marked made here that the ring lacks", string(text[:len(text)-len(`[]}`)]) + `["0badc0de"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(string(cache), []byte(tt.text), 0o600); err != nil {
				t.Fatal(err)
			}

			got, err := cache.Read()

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.Contains(err.Error(), string(cache)) || !strings.HasPrefix(fixer.Fix(), "delete "+string(cache)) {
				t.Errorf("Read() of %s = %v; want an error naming the cache, whose fix deletes it", tt.text, err)
			}
			if len(got.Opening().Keys()) != 0 {
				t.Errorf("Read() of %s holds %v, want nothing", tt.text, got.Opening())
			}
		})
	}
}

func TestCacheAddReplacesACacheThatWontDecode(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	ring := ringMadeAt(t, made)
	if err := os.MkdirAll(filepath.Dir(string(cache)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(string(cache), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := cache.Add(t.Context(), unlock.Opens(ring)); err != nil {
		t.Fatalf("Add() over a cache that won't decode = %v, want it replaced", err)
	}

	if got, err := cache.Read(); err != nil || !slices.Equal(keyIDs(got.Opening()), keyIDs(ring)) {
		t.Errorf("Read() after = %v, %v; want %v", got.Opening(), err, ring)
	}
}

func TestCacheRemoveTakesTheKeysOutAndTheirMarks(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	kept, undone := ringMadeAt(t, made), ringMadeAt(t, made.Add(time.Hour))
	for _, r := range []unlock.Rings{unlock.MadeHere(kept), unlock.MadeHere(undone)} {
		if _, err := cache.Add(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}

	if err := cache.Remove(t.Context(), keyIDs(undone)); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	got, err := cache.Read()
	if want := keyIDs(kept); err != nil || !slices.Equal(keyIDs(got.Opening()), want) || !slices.Equal(keyIDs(got.Made()), want) {
		t.Errorf("Read() after Remove() = %v, made here %v, %v; want %v alone, in both", got.Opening(), got.Made(), err, kept)
	}
}

func TestCacheRemoveOfItsOnlyKeyLeavesNoCache(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	undone := ringMadeAt(t, made)
	if _, err := cache.Add(t.Context(), unlock.MadeHere(undone)); err != nil {
		t.Fatal(err)
	}

	if err := cache.Remove(t.Context(), keyIDs(undone)); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	if _, err := os.Stat(string(cache)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cache after its only key is removed: %v; want it gone", err)
	}
}

func TestCacheAddsFromManyAtOnceLoseNone(t *testing.T) {
	cache := unlock.CacheIn(filepath.Join(t.TempDir(), ".git"))
	rings := make([]crypt.Ring, 16)
	for i := range rings {
		rings[i] = ringMadeAt(t, made.Add(time.Duration(i)*time.Minute))
	}

	var wg sync.WaitGroup
	for _, r := range rings {
		wg.Go(func() {
			if _, err := cache.Add(t.Context(), unlock.Opens(r)); err != nil {
				t.Errorf("Add() error = %v", err)
			}
		})
	}
	wg.Wait()

	got, err := cache.Read()
	if err != nil || len(got.Opening().Keys()) != len(rings) {
		t.Errorf("Read() after %d adds at once holds %d keys, %v; want every one", len(rings), len(got.Opening().Keys()), err)
	}
}

func TestAKeyringWarnsOfACacheThatWontDecodeAndOpensAllTheSame(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New().Index(noAccess), "HEAD", headTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	var warned []error
	f := finder(t, fake, lee)
	f.Warn = func(err error) { warned = append(warned, err) }
	if err := os.MkdirAll(filepath.Dir(string(f.Cache)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(string(f.Cache), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyring := f.Keyring()

	for range 2 {
		got, err := keyring.Opening(t.Context(), "", sealed(t, ring, "a line\n"))
		if err != nil || newestID(got) != newestID(ring) {
			t.Fatalf("Opening() over a cache that won't decode = %v, %v; want HEAD's %v", got, err, ring)
		}
	}

	if len(warned) != 1 || !strings.Contains(warned[0].Error(), string(f.Cache)) {
		t.Errorf("the keyring warned %v, want the cache named once", warned)
	}
	if cached, err := f.Cache.Read(); err != nil || newestID(cached.Opening()) != newestID(ring) {
		t.Errorf("the cache after holds %v, %v; want it replaced, holding %v", cached.Opening(), err, ring)
	}
}

func TestAKeyringThatCantWriteTheCacheKeepsWhatItOpenedAndWarnsOnce(t *testing.T) {
	lee := newIdentity(t)
	ring := ringMadeAt(t, made)
	fake := withCommit(gittest.New().Index(noAccess), "HEAD", headTip, map[string]string{".ledger/access/lee": accessFile(t, ring, lee)})
	var warned []error
	f := finder(t, fake, lee)
	f.Warn = func(err error) { warned = append(warned, err) }
	folder := filepath.Dir(string(f.Cache))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o500); err != nil { // nothing can be written in it
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	keyring := f.Keyring()
	stored := sealed(t, ring, "a line\n")
	if got, err := keyring.Opening(t.Context(), "", stored); err != nil || newestID(got) != newestID(ring) {
		t.Fatalf("Opening() with the cache unwritable = %v, %v; want HEAD's %v", got, err, ring)
	}
	ran := len(fake.Ran())

	got, err := keyring.Opening(t.Context(), "", stored)

	if err != nil || newestID(got) != newestID(ring) || len(fake.Ran()) != ran {
		t.Errorf("Opening() again = %v, %v, running %d more git commands; want %v kept, and none", got, err, len(fake.Ran())-ran, ring)
	}
	if len(warned) != 1 || !strings.Contains(warned[0].Error(), "kept for this git command alone") {
		t.Errorf("the keyring warned %v, want the failed write once", warned)
	}
}

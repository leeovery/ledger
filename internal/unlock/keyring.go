package unlock

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
)

// Finder opens the access files in a repository's commits with a machine's
// keys, and keeps the rings they lock in the repository's cache.
type Finder struct {
	Repo  git.Repo
	Cache Cache
	// Keys reads the machine's private keys: its keys folder, and the key
	// given beside it. A Keyring calls it once at most, and only when an
	// access file must be opened.
	Keys func() ([]age.Identity, error)
	// Warn is told what a Keyring carries on past, for the person to read:
	// a cache it can't read, or can't write. Nil tells nobody.
	Warn func(error)
}

// Keyring is the rings one process finds as it needs them: the cache's,
// read first, then what the access files in a commit open, each commit read
// once. It is for one goroutine.
type Keyring struct {
	find   Finder
	rings  Rings
	cached bool // the cache has been read
	// opened is what the access files open at each place read: a commit, by
	// the revision it was read by, or the index.
	opened   map[string]crypt.Ring
	keys     []age.Identity
	keysRead bool
	// tips are the keys the access files on the default branch's tips lock,
	// once read.
	tips     crypt.Ring
	tipsRead bool
	// branchTips are the tips of every branch, one for each different
	// folder of access files, once listed.
	branchTips       []string
	branchTipsListed bool
	// unstaged is whether, as Sealing last found, a key made here sealed
	// nothing only as no access file in the index locks it.
	unstaged       bool
	unsavedSaid    bool // a failed write of the cache has been warned of
	passedOverSaid bool // a branch tip passed over has been warned of
}

// Keyring is a keyring that has found nothing yet.
func (f Finder) Keyring() *Keyring {
	return &Keyring{find: f, opened: make(map[string]crypt.Ring)}
}

// Opening is the ring that opens what it can of stored, the text of a stored
// file. Where the keys it holds lack one a line of stored names, it opens
// the access files in each of the commits that may lock it, in turn, as
// places lists them, then at the tip of every branch, local and remote,
// until it holds every key the lines name; a commit already read is passed
// over. A key found this way opens lines, and seals none (D108). A place
// whose access files can't be opened is passed over too, so one broken
// access file hides no key another place holds. Where one of places is
// passed over, or the machine's keys can't be read, Opening gives the ring
// found, which opens what it can, with the error. A branch tip passed over
// is warned of instead, once: a branch the commit doesn't come from never
// stops a git command.
func (k *Keyring) Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error) {
	if err := k.readCache(); err != nil {
		return crypt.Ring{}, err
	}
	if !k.lacks(stored) {
		return k.rings.Opening(), nil
	}
	if _, err := k.identities(); err != nil {
		return k.rings.Opening(), err
	}
	err := k.openAt(ctx, places(commit), stored)
	if k.lacks(stored) {
		err = errors.Join(err, k.openAtBranchTips(ctx, stored))
	}
	return k.rings.Opening(), err
}

// HoldsKeys reports whether the machine holds a key at all: one in the
// cache, or a private key of its own to open access files with.
func (k *Keyring) HoldsKeys() (bool, error) {
	if err := k.readCache(); err != nil {
		return false, err
	}
	if len(k.rings.Opening().Keys()) > 0 {
		return true, nil
	}
	ids, err := k.identities()
	return len(ids) > 0, err
}

// lacks reports whether a line of stored names a key the keyring doesn't
// hold.
func (k *Keyring) lacks(stored []byte) bool {
	return len(k.rings.Opening().Lacks(stored)) > 0
}

// openAt opens the access files at each of revs in turn, each a commit or
// theIndex, until the keyring holds every key a line of stored names. A rev
// that fails is passed over, its error joined to those returned.
func (k *Keyring) openAt(ctx context.Context, revs []string, stored []byte) error {
	var errs []error
	for _, rev := range revs {
		if !k.lacks(stored) {
			break
		}
		errs = append(errs, k.openOne(ctx, rev))
	}
	return errors.Join(errs...)
}

// openOne holds what the access files at rev open, a commit or theIndex.
func (k *Keyring) openOne(ctx context.Context, rev string) error {
	ring, err := k.at(ctx, rev)
	if err != nil {
		return err
	}
	if err := k.add(ctx, Opens(ring)); err != nil {
		where := rev
		if rev == theIndex {
			where = "the index"
		}
		return fmt.Errorf("the access files in %s: %w", where, err)
	}
	return nil
}

// openAtBranchTips opens the access files at the tip of every branch,
// local and remote, until the keyring holds every key a line of stored
// names. Git names no commit for a cherry-pick, or a rebase's pick, and the
// key may be on any branch. A tip whose access files can't be opened is
// passed over, and warned of, once.
func (k *Keyring) openAtBranchTips(ctx context.Context, stored []byte) error {
	tips, err := k.everyBranchTip(ctx)
	if err != nil {
		return err
	}
	if err := k.openAt(ctx, tips, stored); err != nil && !k.passedOverSaid {
		k.passedOverSaid = true
		k.warn(fmt.Errorf("keys were looked for past a branch whose access files can't be opened: %w", err))
	}
	return nil
}

// everyBranchTip are the tips of every branch, local and remote, one for
// each different folder of access files, listed once a process. With no
// keys on the machine, nothing opens, and git isn't asked.
func (k *Keyring) everyBranchTip(ctx context.Context) ([]string, error) {
	if k.branchTipsListed {
		return k.branchTips, nil
	}
	ids, err := k.identities()
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	tips, err := k.find.Repo.TipsHolding(ctx, access.Dir)
	if err != nil {
		return nil, err
	}
	k.branchTips, k.branchTipsListed = tips, true
	return tips, nil
}

// places are where access files may lock a key a stored file names, in the
// order to read them: the commit git is checking out, where it names one,
// then HEAD. Where it names none, as for the index, the index's own access
// files come first, as in a merge git commits itself; then HEAD; then the
// commit a merge, a cherry-pick or a rebase under way joins, as one stopped
// on a conflict in an access file. Where none is under way, git finds no
// such commit, and nothing is read.
func places(commit string) []string {
	if commit == "" {
		return []string{theIndex, "HEAD", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REBASE_HEAD"}
	}
	return []string{commit, "HEAD"}
}

// Sealing is the ring of the keys that may seal new lines (D108): those the
// access files on the default branch's tips lock, and those made on the
// machine that an access file in the index locks, so a key from an encrypt
// on undone or failed never seals. Each is read once a process, so a key
// change fetched from the default branch seals from the next git command.
func (k *Keyring) Sealing(ctx context.Context) (crypt.Ring, error) {
	if err := k.readCache(); err != nil {
		return crypt.Ring{}, err
	}
	if err := k.readTips(ctx); err != nil {
		return crypt.Ring{}, err
	}
	made, err := k.madeSealing(ctx)
	if err != nil {
		return crypt.Ring{}, err
	}
	return k.tips.Merge(made)
}

// readTips reads the keys the access files on the default branch's tips
// lock, once it succeeds. They join the cache as keys that open.
func (k *Keyring) readTips(ctx context.Context) error {
	if k.tipsRead {
		return nil
	}
	ids, err := k.identities()
	if err != nil {
		return err
	}
	var tips crypt.Ring
	if len(ids) > 0 {
		if tips, err = k.atTips(ctx); err != nil {
			return err
		}
	}
	if err := k.add(ctx, Opens(tips)); err != nil {
		return err
	}
	k.tips, k.tipsRead = tips, true
	return nil
}

// atTips is every ring the access files on the default branch's tips lock,
// merged.
func (k *Keyring) atTips(ctx context.Context) (crypt.Ring, error) {
	tips, err := k.find.Repo.DefaultTips(ctx)
	if err != nil {
		return crypt.Ring{}, err
	}
	var all crypt.Ring
	for _, tip := range tips {
		ring, err := k.at(ctx, tip.Commit)
		if err == nil {
			all, err = all.Merge(ring)
		}
		if err != nil {
			return crypt.Ring{}, err
		}
	}
	return all, nil
}

// madeSealing are the keys made on the machine, and not on the default
// branch's tips, that an access file in the index locks. The index is read
// once it succeeds, and only where there is such a key.
func (k *Keyring) madeSealing(ctx context.Context) (crypt.Ring, error) {
	made := without(k.rings.Made(), k.tips)
	k.unstaged = false
	if len(made) == 0 {
		return crypt.Ring{}, nil
	}
	indexed, err := k.at(ctx, theIndex)
	if err != nil {
		return crypt.Ring{}, err
	}
	sealing := within(made, indexed)
	k.unstaged = len(k.keys) > 0 && len(sealing) < len(made)
	return crypt.NewRing(sealing...)
}

// Unstaged reports whether, as Sealing last found, a key made on the
// machine seals nothing only because no access file in the index locks it
// yet, as after ledger encrypt on, then git reset. With no key of the
// machine's own to open an access file, staging one opens nothing, so it
// is false.
func (k *Keyring) Unstaged() bool { return k.unstaged }

// without are r's keys that o doesn't hold.
func without(r, o crypt.Ring) []crypt.Key {
	var out []crypt.Key
	held := idsOf(o)
	for _, key := range r.Keys() {
		if !held[key.ID()] {
			out = append(out, key)
		}
	}
	return out
}

// within are those of keys that r holds.
func within(keys []crypt.Key, r crypt.Ring) []crypt.Key {
	var out []crypt.Key
	held := idsOf(r)
	for _, key := range keys {
		if held[key.ID()] {
			out = append(out, key)
		}
	}
	return out
}

func idsOf(r crypt.Ring) map[crypt.KeyID]bool {
	ids := make(map[crypt.KeyID]bool)
	for _, key := range r.Keys() {
		ids[key.ID()] = true
	}
	return ids
}

// readCache reads the cache, once. A cache that won't decode is taken as
// empty, and the person told.
func (k *Keyring) readCache() error {
	if k.cached {
		return nil
	}
	r, err := k.find.Cache.Read()
	if _, unreadable := errors.AsType[*unreadableError](err); unreadable {
		k.warn(err)
		err = nil
	}
	if err != nil {
		return err
	}
	k.rings, k.cached = r, true
	return nil
}

// add holds more, and adds what is new of it to the cache. A cache that
// can't be written is warned of, once, and what was found is held all the
// same.
func (k *Keyring) add(ctx context.Context, more Rings) error {
	merged, err := k.rings.Merge(more)
	if err != nil || !merged.grew(k.rings) {
		return err
	}
	k.rings = merged
	saved, err := k.find.Cache.Add(ctx, merged)
	if err != nil {
		if !k.unsavedSaid {
			k.unsavedSaid = true
			k.warn(fmt.Errorf("the keys found are kept for this git command alone: %w", err))
		}
		return nil
	}
	k.rings = saved
	return nil
}

// warn tells the person of err, where the finder says whom.
func (k *Keyring) warn(err error) {
	if k.find.Warn != nil {
		k.find.Warn(err)
	}
}

// at is the ring the access files at rev open, a commit or theIndex, read
// once for each rev. With no keys on the machine, nothing opens, and git
// isn't asked.
func (k *Keyring) at(ctx context.Context, rev string) (crypt.Ring, error) {
	if ring, ok := k.opened[rev]; ok {
		return ring, nil
	}
	ids, err := k.identities()
	if err != nil {
		return crypt.Ring{}, err
	}
	var ring crypt.Ring
	if len(ids) > 0 {
		if ring, err = k.find.open(ctx, rev, ids); err != nil {
			return crypt.Ring{}, err
		}
	}
	k.opened[rev] = ring
	return ring, nil
}

// identities are the machine's private keys, read once.
func (k *Keyring) identities() ([]age.Identity, error) {
	if k.keysRead {
		return k.keys, nil
	}
	ids, err := k.find.Keys()
	if err != nil {
		return nil, err
	}
	k.keys, k.keysRead = ids, true
	return ids, nil
}

// theIndex is the place, among the revisions access files are read at,
// that is the index: what the next commit holds.
const theIndex = ""

// open is every ring the access files at rev lock for one of ids, merged:
// in the index where rev is theIndex, else in the commit rev names, none
// where it names no commit, as HEAD before the first. The files are read
// from git, never from disk, which a checkout may not have written yet.
func (f Finder) open(ctx context.Context, rev string, ids []age.Identity) (crypt.Ring, error) {
	if rev == theIndex {
		return f.inIndex(ctx, ids)
	}
	commit, ok, err := f.Repo.Commit(ctx, rev)
	if err != nil || !ok {
		return crypt.Ring{}, err
	}
	tree, err := f.Repo.CommitTree(ctx, commit, []string{access.Dir}, everything)
	if err != nil {
		return crypt.Ring{}, err
	}
	return openAll(tree, commit, ids)
}

// inIndex is every ring the access files in the index lock for one of ids,
// merged: what the next commit holds.
func (f Finder) inIndex(ctx context.Context, ids []age.Identity) (crypt.Ring, error) {
	tree, err := f.Repo.IndexTree(ctx, []string{access.Dir}, everything)
	if err != nil {
		return crypt.Ring{}, err
	}
	return openAll(tree, "the index", ids)
}

func everything(string) bool { return true }

// openAll is every ring the access files in tree, read from where, lock for
// one of ids, merged. Only an access file counts, as access.Opens names
// one: never a request, a dotfile or a file in a folder, whatever it holds.
// A file none of ids opens, or that locks no ring, is passed over.
func openAll(tree git.Tree, where string, ids []age.Identity) (crypt.Ring, error) {
	var ring crypt.Ring
	for _, p := range slices.DeleteFunc(tree.Files(), func(p string) bool { return !access.Opens(p) }) {
		data, err := tree.ReadFile(p)
		if err != nil {
			return crypt.Ring{}, err
		}
		file, ok := locking(data)
		if !ok {
			continue
		}
		opened, err := file.Open(ids...)
		if errors.Is(err, access.ErrNotOpened) {
			continue
		}
		if err == nil {
			ring, err = ring.Merge(opened)
		}
		if err != nil {
			return crypt.Ring{}, fmt.Errorf("%s in %s: %w", p, where, err)
		}
	}
	return ring, nil
}

// locking is the access file data holds, and whether it locks a ring: a
// file that isn't an access file locks none, nor does one that keeps only
// its public key, as encryption turned off leaves it.
func locking(data []byte) (access.File, bool) {
	f, err := access.Parse(data)
	return f, err == nil && f.HasRing()
}

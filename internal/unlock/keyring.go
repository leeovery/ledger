package unlock

import (
	"context"
	"errors"
	"fmt"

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
}

// Keyring is the rings one process finds as it needs them: the cache's,
// read first, then what the access files in a commit open, each commit read
// once. It is for one goroutine.
type Keyring struct {
	find   Finder
	rings  Rings
	cached bool // the cache has been read
	// opened is what the access files open in each commit read, by the
	// revision it was read by.
	opened   map[string]crypt.Ring
	keys     []age.Identity
	keysRead bool
	// tipsRead is the default branch's tips read, for the keys that seal.
	tipsRead bool
}

// Keyring is a keyring that has found nothing yet.
func (f Finder) Keyring() *Keyring {
	return &Keyring{find: f, opened: make(map[string]crypt.Ring)}
}

// Opening is the ring that opens what it can of stored, the text of a stored
// file. Where the keys it holds lack one a line of stored names, it opens
// the access files in each of the commits that may lock it, in turn, as
// places lists them, until it holds every key the lines name; a commit
// already read is passed over. A key found this way opens lines, and seals
// none.
func (k *Keyring) Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error) {
	if err := k.readCache(); err != nil {
		return crypt.Ring{}, err
	}
	for _, rev := range places(commit) {
		if _, read := k.opened[rev]; read || len(k.rings.Opening().Lacks(stored)) == 0 {
			continue
		}
		ring, err := k.at(ctx, rev)
		if err != nil {
			return crypt.Ring{}, err
		}
		if err := k.add(Opens(ring)); err != nil {
			return crypt.Ring{}, err
		}
	}
	return k.rings.Opening(), nil
}

// places are the commits whose access files may lock a key a stored file
// names, in the order to read them: the commit git is checking out, where
// it names one, then HEAD.
func places(commit string) []string {
	if commit == "" {
		return []string{"HEAD"}
	}
	return []string{commit, "HEAD"}
}

// Sealing is the ring of the keys that may seal new lines: those the cache
// marks, and those the access files on the default branch's tips open,
// read once, local and remote, so a key change fetched from the default
// branch seals from the next git command (D108).
func (k *Keyring) Sealing(ctx context.Context) (crypt.Ring, error) {
	if err := k.readCache(); err != nil {
		return crypt.Ring{}, err
	}
	if err := k.readTips(ctx); err != nil {
		return crypt.Ring{}, err
	}
	return k.rings.Sealing(), nil
}

// readTips adds the keys the access files on the default branch's tips
// open, as keys that seal, once.
func (k *Keyring) readTips(ctx context.Context) error {
	if k.tipsRead {
		return nil
	}
	k.tipsRead = true
	if ids, err := k.identities(); err != nil || len(ids) == 0 {
		return err
	}
	tips, err := k.find.Repo.DefaultTips(ctx)
	if err != nil {
		return err
	}
	for _, tip := range tips {
		ring, err := k.at(ctx, tip.Commit)
		if err != nil {
			return err
		}
		if err := k.add(Seals(ring)); err != nil {
			return err
		}
	}
	return nil
}

// readCache reads the cache, once.
func (k *Keyring) readCache() error {
	if k.cached {
		return nil
	}
	r, err := k.find.Cache.Read()
	if err != nil {
		return err
	}
	k.rings, k.cached = r, true
	return nil
}

// add holds more, and adds it to the cache.
func (k *Keyring) add(more Rings) error {
	merged, err := k.rings.Merge(more)
	if err != nil {
		return err
	}
	k.rings, err = k.find.Cache.Add(merged)
	return err
}

// at is the ring the access files in the commit rev names open, read once
// for each rev. With no keys on the machine, nothing opens, and git isn't
// asked.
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

// open is every ring the access files in the commit rev names lock for one
// of ids, merged; none where rev names no commit, as HEAD before the first.
// The files are read from the commit, never from disk, which a checkout may
// not have written yet.
func (f Finder) open(ctx context.Context, rev string, ids []age.Identity) (crypt.Ring, error) {
	commit, ok, err := f.Repo.Commit(ctx, rev)
	if err != nil || !ok {
		return crypt.Ring{}, err
	}
	tree, err := f.Repo.CommitTree(ctx, commit, []string{access.Dir}, func(string) bool { return true })
	if err != nil {
		return crypt.Ring{}, err
	}
	var ring crypt.Ring
	for _, p := range tree.Files() {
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
			return crypt.Ring{}, fmt.Errorf("%s in %s: %w", p, commit, err)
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

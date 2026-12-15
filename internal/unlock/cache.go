package unlock

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filelock"
)

// Cache is the path of the file holding every project key a machine has
// opened in a repository, and which of them it made, so a key is opened
// once and not at every git command. It is in the git folder every worktree
// shares, readable by its owner alone, as it holds the keys themselves.
type Cache string

// CacheIn is the cache of the repository whose shared git folder is gitDir.
func CacheIn(gitDir string) Cache {
	return Cache(filepath.Join(gitDir, "ledger", "keys"))
}

// lockWait is how long an Add waits for another to finish writing the cache.
const lockWait = 5 * time.Second

// lock is the cache's own lock file. It is never ledger.lock: a ledger
// command holding that runs git, and git runs the filter, which writes here.
func (c Cache) lock() string { return string(c) + ".lock" }

// cacheJSON is the cache as it is stored: the ring, as crypt writes it, and
// the ids of its keys made on the machine.
type cacheJSON struct {
	Ring jsontext.Value `json:"ring"`
	Made []crypt.KeyID  `json:"made"`
}

// unreadableError is a cache that won't decode. It reads as holding
// nothing, and the next Add replaces it.
type unreadableError struct {
	cache Cache
	err   error
}

func (e *unreadableError) Error() string {
	return fmt.Sprintf("the keys cache %s can't be read, so it's taken as empty: %v", e.cache, e.err)
}

func (e *unreadableError) Unwrap() error { return e.err }

// Fix is how the cache is cleared.
func (e *unreadableError) Fix() string {
	return fmt.Sprintf("delete %s; Ledger writes it again as it opens the record", e.cache)
}

// Read is what the cache holds: nothing where there is no cache yet. A cache
// that won't decode holds nothing too, and the error, an *unreadableError,
// says so.
func (c Cache) Read() (Rings, error) {
	data, err := os.ReadFile(string(c))
	if errors.Is(err, fs.ErrNotExist) {
		return Rings{}, nil
	}
	if err != nil {
		return Rings{}, fmt.Errorf("read the keys cache: %w", err)
	}
	r, err := decodeCache(data)
	if err != nil {
		return Rings{}, &unreadableError{cache: c, err: err}
	}
	return r, nil
}

// Add is what the cache holds with r merged in. Under the cache's own lock,
// waiting a little for another writer, it reads the cache, merges r in, and
// writes it again where r adds a key, or a key made here, readable by its
// owner alone in a folder only its owner can open. A cache that won't
// decode is replaced.
func (c Cache) Add(ctx context.Context, r Rings) (Rings, error) {
	var merged Rings
	err := c.underLock(ctx, "add to", func() (err error) {
		merged, err = c.add(r)
		return err
	})
	return merged, err
}

// Remove takes the keys ids names out of the cache, under its lock, as the
// key a ledger encrypt on made, once it is undone, so it never counts as
// one made here. A cache that won't decode is left to the next Add.
func (c Cache) Remove(ctx context.Context, ids []crypt.KeyID) error {
	return c.underLock(ctx, "take keys out of", func() error { return c.remove(ids) })
}

// underLock runs fn holding the cache's own lock, waiting a little for
// another writer; doing is what fn does to the cache, for its errors.
func (c Cache) underLock(ctx context.Context, doing string, fn func() error) error {
	if err := os.MkdirAll(filepath.Dir(string(c)), 0o700); err != nil {
		return fmt.Errorf("%s the keys cache: %w", doing, err)
	}
	unlock, err := filelock.Take(ctx, c.lock(), lockWait)
	if errors.Is(err, filelock.ErrHeld) {
		return fmt.Errorf("%s the keys cache: another ledger is still writing it, holding %s", doing, c.lock())
	}
	if err != nil {
		return fmt.Errorf("%s the keys cache: %w", doing, err)
	}
	return errors.Join(fn(), unlock())
}

// add is Add, under the lock.
func (c Cache) add(r Rings) (Rings, error) {
	held, err := c.Read()
	if _, unreadable := errors.AsType[*unreadableError](err); err != nil && !unreadable {
		return Rings{}, err
	}
	merged, err := held.Merge(r)
	if err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	if !merged.grew(held) {
		return merged, nil
	}
	if err := c.write(merged); err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	return merged, nil
}

// remove is Remove, under the lock.
func (c Cache) remove(ids []crypt.KeyID) error {
	held, err := c.Read()
	if _, unreadable := errors.AsType[*unreadableError](err); unreadable {
		return nil
	}
	if err != nil {
		return err
	}
	kept, err := held.less(ids)
	if err == nil && held.grew(kept) {
		err = c.write(kept)
	}
	if err != nil {
		return fmt.Errorf("take keys out of the keys cache: %w", err)
	}
	return nil
}

// write writes r as the cache, readable by its owner alone; a cache of no
// key is no cache, as a ring holds at least one.
func (c Cache) write(r Rings) error {
	if len(r.opening.Keys()) == 0 {
		if err := os.Remove(string(c)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data, err := encodeCache(r)
	if err != nil {
		return err
	}
	return atomicfile.Write(string(c), data, 0o600)
}

func encodeCache(r Rings) ([]byte, error) {
	ring, err := crypt.EncodeRing(r.opening)
	if err != nil {
		return nil, err
	}
	w := cacheJSON{Ring: ring, Made: []crypt.KeyID{}}
	for _, k := range r.made.Keys() {
		w.Made = append(w.Made, k.ID())
	}
	return json.Marshal(w)
}

// decodeCache reads what encodeCache wrote. It refuses a key marked made
// here that the ring doesn't hold.
func decodeCache(data []byte) (Rings, error) {
	var w cacheJSON
	if err := json.Unmarshal(data, &w); err != nil {
		return Rings{}, err
	}
	ring, err := crypt.DecodeRing(w.Ring)
	if err != nil {
		return Rings{}, err
	}
	var made []crypt.Key
	for _, k := range ring.Keys() {
		if slices.Contains(w.Made, k.ID()) {
			made = append(made, k)
		}
	}
	if len(made) != len(w.Made) {
		return Rings{}, fmt.Errorf("it marks %d keys made here, and holds %d of them", len(w.Made), len(made))
	}
	madeRing, err := crypt.NewRing(made...)
	if err != nil {
		return Rings{}, err
	}
	return Rings{opening: ring, made: madeRing}, nil
}

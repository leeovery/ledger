package unlock

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/crypt"
)

// Cache is the path of the file holding every project key a machine has
// opened in a repository, and which of them may seal, so a key is opened
// once and not at every git command. It is in the git folder every worktree
// shares, readable by its owner alone, as it holds the keys themselves.
type Cache string

// CacheIn is the cache of the repository whose shared git folder is gitDir.
func CacheIn(gitDir string) Cache {
	return Cache(filepath.Join(gitDir, "ledger", "keys"))
}

// cacheJSON is the cache as it is stored: the ring, as crypt writes it, and
// the ids of its keys that may seal.
type cacheJSON struct {
	Ring jsontext.Value `json:"ring"`
	Seal []crypt.KeyID  `json:"seal"`
}

// Read is what the cache holds: nothing where there is no cache yet.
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
		return Rings{}, fmt.Errorf("read the keys cache %s: %w", c, err)
	}
	return r, nil
}

// Add is what the cache holds with r merged in. It writes the cache again
// where r adds a key, or a key that may seal, readable by its owner alone in
// a folder only its owner can open.
func (c Cache) Add(r Rings) (Rings, error) {
	held, err := c.Read()
	if err != nil {
		return Rings{}, err
	}
	merged, err := held.Merge(r)
	if err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	if !merged.grew(held) {
		return merged, nil
	}
	data, err := encodeCache(merged)
	if err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(string(c)), 0o700); err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	if err := atomicfile.Write(string(c), data, 0o600); err != nil {
		return Rings{}, fmt.Errorf("add to the keys cache: %w", err)
	}
	return merged, nil
}

func encodeCache(r Rings) ([]byte, error) {
	ring, err := crypt.EncodeRing(r.opening)
	if err != nil {
		return nil, err
	}
	w := cacheJSON{Ring: ring, Seal: []crypt.KeyID{}}
	for _, k := range r.sealing.Keys() {
		w.Seal = append(w.Seal, k.ID())
	}
	return json.Marshal(w)
}

// decodeCache reads what encodeCache wrote. It refuses a key marked to seal
// that the ring doesn't hold.
func decodeCache(data []byte) (Rings, error) {
	var w cacheJSON
	if err := json.Unmarshal(data, &w); err != nil {
		return Rings{}, err
	}
	ring, err := crypt.DecodeRing(w.Ring)
	if err != nil {
		return Rings{}, err
	}
	var sealing []crypt.Key
	for _, k := range ring.Keys() {
		if slices.Contains(w.Seal, k.ID()) {
			sealing = append(sealing, k)
		}
	}
	if len(sealing) != len(w.Seal) {
		return Rings{}, fmt.Errorf("it marks %d keys to seal, and holds %d of them", len(w.Seal), len(sealing))
	}
	seals, err := crypt.NewRing(sealing...)
	if err != nil {
		return Rings{}, err
	}
	return Rings{opening: ring, sealing: seals}, nil
}

package crypt

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
)

// errIDTaken is returned, wrapped, for a key whose id the ring already gives
// another key. An id is 32 bits, so such a key may be made on purpose.
var errIDTaken = errors.New("the ring holds another key with that id")

// Ring is every project key a project has had, ordered by when each was
// made, then by id, so the newest is last. A ring only grows, and holds one
// key for each id. The zero Ring holds no keys: no line seals under it, and
// none opens. However it is printed or logged, it shows its keys' ids alone.
type Ring struct {
	keys []Key
}

// NewRing is the ring of keys. It refuses two keys with one id.
func NewRing(keys ...Key) (Ring, error) {
	return Ring{}.merged(keys)
}

// Add is the ring with k added. It refuses a key whose id the ring gives
// another key.
func (r Ring) Add(k Key) (Ring, error) {
	return r.merged([]Key{k})
}

// Merge is every key either ring holds. A key both hold is held once, and two
// keys with one id are refused.
func (r Ring) Merge(o Ring) (Ring, error) {
	return r.merged(o.keys)
}

// merged is the ring with more added, each key held once, in order.
func (r Ring) merged(more []Key) (Ring, error) {
	merged := Ring{keys: slices.Clone(r.keys)}
	for _, k := range more {
		held, ok := merged.key(k.id)
		if !ok {
			merged.keys = append(merged.keys, k)
			continue
		}
		if *held.secret != *k.secret {
			return Ring{}, fmt.Errorf("add the key %s: %w", k.id, errIDTaken)
		}
	}
	slices.SortFunc(merged.keys, func(a, b Key) int {
		return cmp.Or(a.made.Compare(b.made), cmp.Compare(a.id, b.id))
	})
	return merged, nil
}

// Newest is the key made last, which seals every line sealed afresh. It is
// false for an empty ring.
func (r Ring) Newest() (Key, bool) {
	if len(r.keys) == 0 {
		return Key{}, false
	}
	return r.keys[len(r.keys)-1], true
}

// Keys is every key in the ring, oldest first.
func (r Ring) Keys() []Key {
	return slices.Clone(r.keys)
}

// key is the ring's key with id.
func (r Ring) key(id KeyID) (Key, bool) {
	i := slices.IndexFunc(r.keys, func(k Key) bool { return k.id == id })
	if i < 0 {
		return Key{}, false
	}
	return r.keys[i], true
}

// String names the ring's keys by id.
func (r Ring) String() string {
	ids := make([]string, len(r.keys))
	for i, k := range r.keys {
		ids[i] = string(k.id)
	}
	return "ring [" + strings.Join(ids, " ") + "]"
}

// Format prints the ring as String names it, whatever the verb, so that no
// verb prints its keys' secrets.
func (r Ring) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, r.String()) }

// LogValue keeps the ring's secrets out of a log line.
func (r Ring) LogValue() slog.Value { return slog.StringValue(r.String()) }

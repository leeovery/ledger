package crypt

import (
	"cmp"
	"log/slog"
	"slices"
	"strings"
)

// Ring is every project key a project has had, ordered by when each was
// made, then by id, so the newest is last. A ring only grows. The zero Ring
// holds no keys: no line seals under it, and none opens. It prints and logs
// as its keys' ids alone.
type Ring struct {
	keys []Key
}

// NewRing is the ring of keys.
func NewRing(keys ...Key) Ring {
	return Ring{}.merged(keys)
}

// Add is the ring with k added.
func (r Ring) Add(k Key) Ring {
	return r.merged([]Key{k})
}

// Merge is every key either ring holds. A key both hold is held once.
func (r Ring) Merge(o Ring) Ring {
	return r.merged(o.keys)
}

// merged is the ring with more added, each key held once, in order.
func (r Ring) merged(more []Key) Ring {
	merged := Ring{keys: slices.Clone(r.keys)}
	for _, k := range more {
		if _, held := merged.key(k.id); !held {
			merged.keys = append(merged.keys, k)
		}
	}
	slices.SortFunc(merged.keys, func(a, b Key) int {
		return cmp.Or(a.made.Compare(b.made), cmp.Compare(a.id, b.id))
	})
	return merged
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

// String names the ring's keys by id, keeping their secrets out of print.
func (r Ring) String() string {
	ids := make([]string, len(r.keys))
	for i, k := range r.keys {
		ids[i] = string(k.id)
	}
	return "ring [" + strings.Join(ids, " ") + "]"
}

// GoString keeps the ring's secrets out of %#v.
func (r Ring) GoString() string { return r.String() }

// LogValue keeps the ring's secrets out of a log line.
func (r Ring) LogValue() slog.Value { return slog.StringValue(r.String()) }

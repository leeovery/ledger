package crypt

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
)

// errEmptyRing is returned, wrapped, for a ring with no keys to store or
// read. A ring that opened yet held no key would leave its project locked.
var errEmptyRing = errors.New("a ring holds at least one key")

// ringJSON is a ring as it is stored: its keys, oldest first.
type ringJSON struct {
	Keys []keyJSON `json:"keys"`
}

// keyJSON is one project key in a ring, its secret in base64.
type keyJSON struct {
	ID     string    `json:"id"`
	Made   time.Time `json:"made"`
	Secret []byte    `json:"key"`
}

// EncodeRing is the ring as JSON, its keys oldest first, each with its id,
// when it was made and its secret. It is the one writer of the ring's format,
// and refuses an empty ring.
func EncodeRing(r Ring) ([]byte, error) {
	if len(r.keys) == 0 {
		return nil, fmt.Errorf("encode a ring: %w", errEmptyRing)
	}
	w := ringJSON{Keys: make([]keyJSON, len(r.keys))}
	for i, k := range r.keys {
		w.Keys[i] = keyJSON{ID: string(k.id), Made: k.made, Secret: k.secret[:]}
	}
	b, err := json.Marshal(w)
	if err != nil {
		return nil, fmt.Errorf("encode the %s: %w", r, err)
	}
	return b, nil
}

// DecodeRing reads a ring EncodeRing wrote. It refuses an empty ring, a key
// that isn't 64 bytes or whose id isn't its own, and two keys with one id.
func DecodeRing(b []byte) (Ring, error) {
	var w ringJSON
	if err := json.Unmarshal(b, &w); err != nil {
		return Ring{}, fmt.Errorf("decode a ring: %w", err)
	}
	if len(w.Keys) == 0 {
		return Ring{}, fmt.Errorf("decode a ring: %w", errEmptyRing)
	}
	keys := make([]Key, len(w.Keys))
	for i, kw := range w.Keys {
		k, err := keyFrom(kw.Secret, kw.Made)
		if err != nil {
			return Ring{}, fmt.Errorf("decode a ring: key %s: %w", kw.ID, err)
		}
		if k.id != KeyID(kw.ID) {
			return Ring{}, fmt.Errorf("decode a ring: key %s holds the key %s", kw.ID, k.id)
		}
		keys[i] = k
	}
	r, err := NewRing(keys...)
	if err != nil {
		return Ring{}, fmt.Errorf("decode a ring: %w", err)
	}
	return r, nil
}

package crypt

import (
	"encoding/json/v2"
	"fmt"
	"time"
)

// ringJSON is a ring as an access file locks it: its keys, oldest first.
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
// when it was made and its secret. It is the one writer of the ring's format.
func EncodeRing(r Ring) ([]byte, error) {
	w := ringJSON{Keys: make([]keyJSON, len(r.keys))}
	for i, k := range r.keys {
		w.Keys[i] = keyJSON{ID: string(k.id), Made: k.made, Secret: k.secret}
	}
	b, err := json.Marshal(w)
	if err != nil {
		return nil, fmt.Errorf("encode the %s: %w", r, err)
	}
	return b, nil
}

// DecodeRing reads a ring EncodeRing wrote. It refuses a key that isn't 64
// bytes, or whose id isn't its own.
func DecodeRing(b []byte) (Ring, error) {
	var w ringJSON
	if err := json.Unmarshal(b, &w); err != nil {
		return Ring{}, fmt.Errorf("decode a ring: %w", err)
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
	return NewRing(keys...), nil
}

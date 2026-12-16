// Package unlock finds the project keys a machine can open for a
// repository: those it opened before, kept in a cache every worktree
// shares, and those the access files in the repository's commits lock for
// the machine's own keys. It knows which of them may seal new lines, and
// opens with them what Ledger reads of its record out of git.
package unlock

import (
	"slices"

	"github.com/leeovery/ledger/internal/crypt"
)

// Rings are the project keys a machine holds for a repository, as one ring,
// and those of them made on the machine. Every key opens lines; which seal
// is the Keyring's to say. Rings only grow, but for a key made by an
// encrypt on undone, which the cache takes out.
type Rings struct {
	opening crypt.Ring
	made    crypt.Ring // those of opening's keys made on the machine
}

// Opens is rings of r's keys, found in an access file, which open lines.
func Opens(r crypt.Ring) Rings { return Rings{opening: r} }

// MadeHere is rings of r's keys, made on the machine by ledger encrypt, which
// open lines, and seal them while an access file in the index locks them
// (D108).
func MadeHere(r crypt.Ring) Rings { return Rings{opening: r, made: r} }

// Opening is the ring of every key held, which opens lines.
func (r Rings) Opening() crypt.Ring { return r.opening }

// Made is the ring of the keys made on the machine.
func (r Rings) Made() crypt.Ring { return r.made }

// Merge is every key either holds, each made here where either says so. It
// refuses two different keys with one id.
func (r Rings) Merge(o Rings) (Rings, error) {
	opening, err := r.opening.Merge(o.opening)
	if err != nil {
		return Rings{}, err
	}
	made, err := r.made.Merge(o.made)
	if err != nil {
		return Rings{}, err
	}
	return Rings{opening: opening, made: made}, nil
}

// less is r without the keys ids names.
func (r Rings) less(ids []crypt.KeyID) (Rings, error) {
	opening, err := crypt.NewRing(keysBut(r.opening, ids)...)
	if err != nil {
		return Rings{}, err
	}
	made, err := crypt.NewRing(keysBut(r.made, ids)...)
	if err != nil {
		return Rings{}, err
	}
	return Rings{opening: opening, made: made}, nil
}

// keysBut are r's keys but those ids names.
func keysBut(r crypt.Ring, ids []crypt.KeyID) []crypt.Key {
	var kept []crypt.Key
	for _, k := range r.Keys() {
		if !slices.Contains(ids, k.ID()) {
			kept = append(kept, k)
		}
	}
	return kept
}

// grew reports whether r, merged from was, holds a key was doesn't, or
// marks one made here that was doesn't: as rings only grow, whether either
// ring holds more keys.
func (r Rings) grew(was Rings) bool {
	return len(r.opening.Keys()) > len(was.opening.Keys()) || len(r.made.Keys()) > len(was.made.Keys())
}

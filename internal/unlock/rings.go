// Package unlock finds the project keys a machine can open for a
// repository: those it opened before, kept in a cache every worktree
// shares, and those the access files in the repository's commits lock for
// the machine's own keys. It knows which of them may seal new lines.
package unlock

import "github.com/leeovery/ledger/internal/crypt"

// Rings are the project keys a machine holds for a repository, as one ring,
// and those of them that may seal new lines: keys found on the default
// branch, or made on the machine (D108). Every key opens lines. Rings only
// grow.
type Rings struct {
	opening crypt.Ring
	sealing crypt.Ring // those of opening's keys that may seal
}

// Opens is rings of r's keys, which open lines and seal none, as keys found
// only off the default branch do.
func Opens(r crypt.Ring) Rings { return Rings{opening: r} }

// Seals is rings of r's keys, which open lines and seal them too, as keys on
// the default branch, or made on the machine, do.
func Seals(r crypt.Ring) Rings { return Rings{opening: r, sealing: r} }

// Opening is the ring of every key held, which opens lines.
func (r Rings) Opening() crypt.Ring { return r.opening }

// Sealing is the ring of the keys that may seal new lines, the newest of
// which seals them.
func (r Rings) Sealing() crypt.Ring { return r.sealing }

// Merge is every key either holds, each sealing where either says it may. It
// refuses two different keys with one id.
func (r Rings) Merge(o Rings) (Rings, error) {
	opening, err := r.opening.Merge(o.opening)
	if err != nil {
		return Rings{}, err
	}
	sealing, err := r.sealing.Merge(o.sealing)
	if err != nil {
		return Rings{}, err
	}
	return Rings{opening: opening, sealing: sealing}, nil
}

// grew reports whether r, merged from was, holds a key was doesn't, or may
// seal with one was may not: as rings only grow, whether either ring holds
// more keys.
func (r Rings) grew(was Rings) bool {
	return len(r.opening.Keys()) > len(was.opening.Keys()) || len(r.sealing.Keys()) > len(was.sealing.Keys())
}

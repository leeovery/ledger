// Package migrate moves a project's record on to the format this Ledger
// writes: each numbered migration in turn, all of them in memory, then every
// file they changed written together, or nothing written at all.
package migrate

import (
	"maps"
	"slices"
)

// Part is a set of the project's files a migration reads and may rewrite.
type Part int

// The parts of a project a migration names.
const (
	Log      Part = iota + 1 // .ledger/record.jsonl
	Pages                    // the three pages and the settings' pages, those that exist
	Sessions                 // .ledger/sessions/<date>.md
)

// Texts are files, each by its path from the repository's root, with its
// text.
type Texts map[string][]byte

// Migration moves the record from the format before To to To. Apply is pure:
// given the texts of the parts it reads, it returns the texts it changes,
// each one it was given, and a line saying what it did.
type Migration struct {
	To    int
	Reads []Part
	Apply func(in Texts) (out Texts, did string, err error)
}

// Migrations are the migrations this Ledger ships, each numbered by the format
// it moves the record to. Format 1 is the first, so there are none yet.
func Migrations() []Migration {
	return []Migration{}
}

// reads reports whether the migration reads part.
func (m Migration) reads(part Part) bool {
	return slices.Contains(m.Reads, part)
}

// clone is a copy of t a migration can change without touching t.
func (t Texts) clone() Texts {
	out := make(Texts, len(t))
	for f, text := range t {
		out[f] = slices.Clone(text)
	}
	return out
}

// paths are t's paths, in order.
func (t Texts) paths() []string {
	return slices.Sorted(maps.Keys(t))
}

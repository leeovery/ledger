// Package migrate moves a project's record on to the format this Ledger
// writes: each numbered migration in turn, all of them in memory, then every
// file they changed written together, or nothing written at all.
package migrate

import (
	"fmt"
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
	Settings                 // .ledger.toml
)

// Texts are files, each by its path from the repository's root, with its
// text.
type Texts map[string][]byte

// Change is what a migration makes of the files it was handed: the texts it
// writes, each a file it was handed or one it adds; the files it removes,
// each one it was handed; and a line saying what it did.
type Change struct {
	Write  Texts
	Remove []string
	Did    string
}

// Migration moves the record from the format before To to To. Apply is pure:
// given the texts of the parts it reads, and of each of Files there is, it
// returns what it changes.
type Migration struct {
	To    int
	Reads []Part
	// Files are files it reads beyond its parts, each by its path from the
	// repository's root, handed to it where it exists: the only files it may
	// add, where it isn't.
	Files []string
	Apply func(in Texts) (Change, error)
}

// Migrations are the migrations this Ledger ships, each numbered by the format
// it moves the record to, from format 1, the first.
func Migrations() []Migration {
	return []Migration{toFormat2()}
}

// reads reports whether the migration reads part.
func (m Migration) reads(part Part) bool {
	return slices.Contains(m.Reads, part)
}

// handed are the texts of the files m reads, of those texts holds: its
// parts', parts naming each part's files, and those of its Files there are.
func (m Migration) handed(texts Texts, parts map[Part][]string) Texts {
	paths := slices.Clone(m.Files)
	for _, part := range m.Reads {
		paths = append(paths, parts[part]...)
	}
	in := make(Texts)
	for _, f := range paths {
		if text, ok := texts[f]; ok {
			in[f] = text
		}
	}
	return in
}

// run applies m to in, the texts it was handed, refusing a change to a file
// it may not change: a write to a file it wasn't handed, but one of its
// Files it adds; a removal of a file it wasn't handed; and a write to a file
// it removes.
func (m Migration) run(in Texts) (Change, error) {
	c, err := m.Apply(in.clone())
	if err != nil {
		return Change{}, err
	}
	for _, f := range c.Write.paths() {
		_, handed := in[f]
		switch {
		case !handed && !slices.Contains(m.Files, f):
			return Change{}, fmt.Errorf("it wrote %s, which it doesn't read", f)
		case slices.Contains(c.Remove, f):
			return Change{}, fmt.Errorf("it both wrote and removed %s", f)
		}
	}
	for _, f := range c.Remove {
		if _, handed := in[f]; !handed {
			return Change{}, fmt.Errorf("it removed %s, which it wasn't handed", f)
		}
	}
	return c, nil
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

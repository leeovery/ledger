// Package migrate moves a project's record on to the format this Ledger
// writes: each numbered migration in turn, all of them in memory, then every
// file they changed written together, or nothing written at all.
package migrate

import (
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Part is a set of the project's files a migration reads and may rewrite.
type Part int

// The parts of a project a migration names.
const (
	Log      Part = iota + 1 // .ledger/record.jsonl
	Pages                    // the three pages and the settings' pages, those that exist
	Sessions                 // each file git sees under .ledger/sessions/ outside the layout, as the session files before format 7, .ledger/sessions/<date>.md, were
	Settings                 // .ledger.toml
	Access                   // .ledger/access/*, the access files, dotfiles aside
	Specs                    // each live spec, and each built spec the record can name by its name, as project.IsNamedSpec says
)

// Texts are files, each by its path from the repository's root, with its
// text.
type Texts map[string][]byte

// Change is what a migration makes of the files it was handed: the texts it
// writes, each a file it was handed or one it adds; the files it removes,
// each one it was handed; the files it moves, each by the path it was handed
// it at, to a path it may write, its text and its mode going with it; a
// line saying what it did; and what a branch made before it does, where it
// says.
type Change struct {
	Write  Texts
	Remove []string
	Move   map[string]string // each file's new path, by its old one
	Did    string
	// Branches is the step for a branch made before the migration, said
	// after Did only where the migration is the last applied: every branch
	// made before it was made before a later one too, whose own step for
	// such a branch stands instead.
	Branches string
}

// writesAndRemoves are the paths c writes and those it removes, each move a
// write to its new path and a removal of its old one.
func (c Change) writesAndRemoves() (writes, removes []string) {
	writes = slices.Concat(c.Write.paths(), slices.Sorted(maps.Values(c.Move)))
	removes = slices.Concat(c.Remove, slices.Sorted(maps.Keys(c.Move)))
	return writes, removes
}

// Migration moves the record from the format before To to To. Apply is pure:
// given the texts of the parts it reads, and of each of Files there is, it
// returns what it changes.
type Migration struct {
	To int
	// Brings is what format To brings, a line or two for Claude, said once
	// the record is migrated, as the session that migrates it read the
	// practice before it.
	Brings string
	Reads  []Part
	// Files are files it reads beyond its parts, each by its path from the
	// repository's root, handed to it where it exists: the only files it may
	// add, where it isn't.
	Files []string
	Apply func(in Texts) (Change, error)
}

// Migrations are the migrations this Ledger ships, each numbered by the format
// it moves the record to, from format 1, the first.
func Migrations() []Migration {
	return []Migration{toFormat2(), toFormat3(), toFormat4(), toFormat5(), toFormat6(), toFormat7()}
}

// reads reports whether the migration reads part.
func (m Migration) reads(part Part) bool {
	return slices.Contains(m.Reads, part)
}

// mayWrite reports whether m may write the file f: one it was handed, in
// in, one of its Files it adds, an access file, where it reads them, a
// session file in the layout by year, month and person, where it reads the
// session files, to move each there, or a live spec, where it reads the
// specs, to rename one.
func (m Migration) mayWrite(in Texts, f string) bool {
	_, handed := in[f]
	return handed || slices.Contains(m.Files, f) || (m.reads(Access) && path.Dir(f) == access.Dir) ||
		(m.reads(Sessions) && project.IsSession(f)) || (m.reads(Specs) && record.IsLiveSpec(f))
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

// run applies m to in, the texts it was handed, refusing a change it may
// not make.
func (m Migration) run(in Texts) (Change, error) {
	c, err := m.Apply(in.clone())
	if err != nil {
		return Change{}, err
	}
	if err := m.ensureAllowed(in, c); err != nil {
		return Change{}, err
	}
	return c, nil
}

// ensureAllowed refuses, in c, a write to a file m may not write, as
// mayWrite says; two writes to one file; a write to a file it removes; and
// a removal of a file it wasn't handed.
func (m Migration) ensureAllowed(in Texts, c Change) error {
	writes, removes := c.writesAndRemoves()
	for i, f := range writes {
		switch {
		case !m.mayWrite(in, f):
			return fmt.Errorf("it wrote %s, which it doesn't read", f)
		case slices.Contains(writes[:i], f):
			return fmt.Errorf("it wrote %s twice", f)
		case slices.Contains(removes, f):
			return fmt.Errorf("it both wrote and removed %s", f)
		}
	}
	for _, f := range removes {
		if _, handed := in[f]; !handed {
			return fmt.Errorf("it removed %s, which it wasn't handed", f)
		}
	}
	return nil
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

package record

import (
	"fmt"
	"path"
	"strings"
	"unicode"
)

// SpecsDir holds the live specs, from .ledger/.
const SpecsDir = "specs"

// BuiltSpecsDir holds the built specs, from .ledger/.
const BuiltSpecsDir = SpecsDir + "/built"

// IsLiveSpec reports whether p, a path from the repository's root, is a
// live spec: .ledger/specs/<name>.md, at the top of the specs' folder.
func IsLiveSpec(p string) bool {
	rest, ok := strings.CutPrefix(path.Clean(p), Dir+"/")
	return ok && isLiveSpec(rest)
}

// isLiveSpec reports whether p, a path from .ledger/, cleaned, is a live
// spec.
func isLiveSpec(p string) bool {
	return path.Dir(p) == SpecsDir && path.Ext(p) == ".md"
}

// BuiltSpec is where the live spec at p, a path from .ledger/, lies once
// built: specs/built/<name>.md for specs/<name>.md. A cites naming a
// heading in a spec follows it there (D69). Any other path has none.
func BuiltSpec(p string) (string, bool) {
	p = path.Clean(p)
	if !isLiveSpec(p) {
		return "", false
	}
	return path.Join(BuiltSpecsDir, path.Base(p)), true
}

// SpecName is a spec's name, as an entry's specs names it: people, for the
// spec at specs/people.md while live, and specs/built/people.md once built
// (D2raru). The record names a spec so, wherever it lies.
type SpecName string

// SpecNameOf is the name of the spec at p, a path from .ledger/, live or
// built, however the path is written, as ../.ledger/specs/people.md is
// specs/people.md; false for any other path.
func SpecNameOf(p string) (SpecName, bool) {
	root, inRepo := EvidencePath(p)
	p, inLedger := strings.CutPrefix(root, Dir+"/")
	if !inRepo || !inLedger || path.Ext(p) != ".md" || path.Dir(p) != SpecsDir && path.Dir(p) != BuiltSpecsDir {
		return "", false
	}
	return SpecName(strings.TrimSuffix(path.Base(p), ".md")), true
}

// Live is where the spec lies while live, from .ledger/.
func (n SpecName) Live() string { return path.Join(SpecsDir, string(n)+".md") }

// Built is where the spec lies once built, from .ledger/.
func (n SpecName) Built() string { return path.Join(BuiltSpecsDir, string(n)+".md") }

// PathNow is where the spec named n lies now, from .ledger/, by holds, which
// reports whether a path from .ledger/ is there: built where only its built
// path is, else live, there or not.
func (n SpecName) PathNow(holds func(string) bool) string {
	if !holds(n.Live()) && holds(n.Built()) {
		return n.Built()
	}
	return n.Live()
}

// formError is the problem with n, if there is one: a spec's name is its
// file's name, without .md, and no path, nor any control character, as a
// newline, which no file name a person gives holds.
func (n SpecName) formError() error {
	s := string(n)
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `/\`) || strings.HasSuffix(s, ".md") || strings.ContainsFunc(s, unicode.IsControl) {
		return fmt.Errorf("specs names a spec by its name, as people for specs/people.md, not %q", s)
	}
	return nil
}

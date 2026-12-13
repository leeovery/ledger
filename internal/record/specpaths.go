package record

import (
	"path"
	"strings"
)

// SpecsDir holds the live specs, from .ledger/.
const SpecsDir = "specs"

// BuiltSpecsDir holds the built specs, from .ledger/.
const BuiltSpecsDir = SpecsDir + "/built"

// BuiltSpec is where the live spec at p, a path from .ledger/, lies once
// built: specs/built/<name>.md for specs/<name>.md. A path naming a spec
// follows it there, so a sign-off still points at it (D69). Any other path
// has none.
func BuiltSpec(p string) (string, bool) {
	p = path.Clean(p)
	if path.Dir(p) != SpecsDir || path.Ext(p) != ".md" {
		return "", false
	}
	return path.Join(BuiltSpecsDir, path.Base(p)), true
}

// builtFromRoot is BuiltSpec for p, a path from the repository's root.
func builtFromRoot(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, Dir+"/")
	if !ok {
		return "", false
	}
	built, ok := BuiltSpec(rest)
	return path.Join(Dir, built), ok
}

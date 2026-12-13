package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// SpecsDir holds the live specs, from the repository's root: each a page.
const SpecsDir = Dir + "/specs"

// BuiltSpecsDir holds the built specs, from the repository's root: frozen in
// every project, and no page.
const BuiltSpecsDir = SpecsDir + "/built"

// IsBuiltSpec reports whether f, a path from the repository's root, lies
// under the built specs' folder.
func IsBuiltSpec(f string) bool {
	return strings.HasPrefix(path.Clean(f), BuiltSpecsDir+"/")
}

// Freezes reports whether the file at f, a path from the repository's root,
// never changes once committed: a built spec, or a file the settings s
// freeze.
func Freezes(s settings.Settings, f string) bool {
	return IsBuiltSpec(f) || s.Freezes(f)
}

// Spec is a spec the working tree holds: its path from .ledger/, whether it
// is built, and the ids it cites, each once, in the order first cited.
type Spec struct {
	Path  string
	Built bool
	Cites []record.ID
}

// Specs are the specs a project holds: the live ones, then the built, each
// folder's by name.
type Specs []Spec

// Specs are the specs the working tree holds, what each cites read by the
// project's kinds of entry.
func (p Project) Specs() (Specs, error) {
	return ReadSpecs(p.WorkingTree(), p.Rules().Kinds.Scanner())
}

// ReadSpecs are the specs tree, rooted at the repository's root, holds: each
// .md file in the specs' folder and in the built specs' folder, reading what
// each cites as sc reads a page's citations.
func ReadSpecs(tree fs.FS, sc record.Scanner) (Specs, error) {
	var specs Specs
	for _, dir := range []string{SpecsDir, BuiltSpecsDir} {
		read, err := readSpecsIn(tree, dir, sc)
		if err != nil {
			return nil, err
		}
		specs = append(specs, read...)
	}
	return specs, nil
}

// readSpecsIn are the specs dir holds, by name; none where there is no dir.
func readSpecsIn(tree fs.FS, dir string, sc record.Scanner) (Specs, error) {
	entries, err := fs.ReadDir(tree, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the specs: %w", err)
	}
	var specs Specs
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".md" {
			continue
		}
		f := path.Join(dir, e.Name())
		text, err := fs.ReadFile(tree, f)
		if err != nil {
			return nil, fmt.Errorf("read the spec %s: %w", f, err)
		}
		specs = append(specs, Spec{Path: strings.TrimPrefix(f, Dir+"/"), Built: dir == BuiltSpecsDir, Cites: citedIDs(sc, string(text))})
	}
	return specs, nil
}

// citedIDs are the ids text cites, each once, in the order first cited.
func citedIDs(sc record.Scanner, text string) []record.ID {
	var ids []record.ID
	for _, c := range sc.Cites(text).Citations {
		if !slices.Contains(ids, c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// Live are the specs not yet built, in order.
func (ss Specs) Live() Specs {
	return slices.DeleteFunc(slices.Clone(ss), func(s Spec) bool { return s.Built })
}

// Citing are the paths, from .ledger/, of the specs that cite id, in order;
// an empty list, not nil, where none does.
func (ss Specs) Citing(id record.ID) []string {
	paths := []string{}
	for _, s := range ss {
		if slices.Contains(s.Cites, id) {
			paths = append(paths, s.Path)
		}
	}
	return paths
}

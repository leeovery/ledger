package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// SpecsDir holds the live specs, from the repository's root: each a page.
const SpecsDir = Dir + "/" + record.SpecsDir

// BuiltSpecsDir holds the built specs, from the repository's root: frozen in
// every project, and no page.
const BuiltSpecsDir = Dir + "/" + record.BuiltSpecsDir

// IsBuiltSpec reports whether f, a path from the repository's root, lies
// under the built specs' folder.
func IsBuiltSpec(f string) bool {
	return strings.HasPrefix(path.Clean(f), BuiltSpecsDir+"/")
}

// IsNamedSpec reports whether f, a path from the repository's root, is a
// spec the record can name by its name, record.SpecName: a live spec, or a
// built spec directly in the built specs' folder.
func IsNamedSpec(f string) bool {
	rel, ok := strings.CutPrefix(f, Dir+"/")
	_, named := record.SpecNameOf(rel)
	return ok && named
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
// project's kinds of entry, in the text the machine can read.
func (p Project) Specs(ctx context.Context) (Specs, error) {
	return ReadSpecs(p.WorkingTree(), p.Rules().Kinds.Scanner(), func(f string, text []byte) ([]byte, error) {
		return p.readable(ctx, f, text)
	})
}

// readable is text, the file at f as it is on disk, as the machine can read
// it: in a project that keeps its record encrypted, each line the keys
// WithKeys gave open, opened; and each line still in stored form emptied,
// as a line no key opens says nothing, and cites nothing.
func (p Project) readable(ctx context.Context, f string, text []byte) ([]byte, error) {
	if p.keys != nil && p.Settings.Encrypt {
		opened, _, err := p.keys.OpenFile(ctx, f, text)
		if err != nil {
			return nil, err
		}
		text = opened
	}
	return crypt.BlankStored(text), nil
}

// ReadSpecs are the specs tree, rooted at the repository's root, holds:
// each .md file in the specs' folder, then each anywhere under the built
// specs' folder, reading what each cites as sc reads a page's citations, in
// the text readable makes of the file's.
func ReadSpecs(tree fs.FS, sc record.Scanner, readable func(f string, text []byte) ([]byte, error)) (Specs, error) {
	live, err := liveSpecFiles(tree)
	if err != nil {
		return nil, err
	}
	built, err := builtSpecFiles(tree)
	if err != nil {
		return nil, err
	}
	var specs Specs
	for _, f := range slices.Concat(live, built) {
		text, err := fs.ReadFile(tree, f)
		if err == nil {
			text, err = readable(f, text)
		}
		if err != nil {
			return nil, fmt.Errorf("read the spec %s: %w", f, err)
		}
		specs = append(specs, Spec{Path: strings.TrimPrefix(f, Dir+"/"), Built: IsBuiltSpec(f), Cites: sc.Cites(string(text)).IDs()})
	}
	return specs, nil
}

// liveSpecFiles are the .md files in the specs' folder itself, by name; none
// where there is no folder.
func liveSpecFiles(tree fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(tree, SpecsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the specs: %w", err)
	}
	var files []string
	for _, e := range entries {
		if f := path.Join(SpecsDir, e.Name()); !e.IsDir() && record.IsLiveSpec(f) {
			files = append(files, f)
		}
	}
	return files, nil
}

// builtSpecFiles are the .md files anywhere under the built specs' folder,
// in order; none where there is no folder.
func builtSpecFiles(tree fs.FS) ([]string, error) {
	var files []string
	err := fs.WalkDir(tree, BuiltSpecsDir, func(f string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && f == BuiltSpecsDir:
			return fs.SkipAll
		case err != nil:
			return err
		case !d.IsDir() && isSpecFile(f):
			files = append(files, f)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the built specs: %w", err)
	}
	return files, nil
}

// isSpecFile reports whether the file named f is a spec, by its extension.
func isSpecFile(f string) bool {
	return path.Ext(f) == ".md"
}

// Live are the specs not yet built, in order.
func (ss Specs) Live() Specs {
	return slices.DeleteFunc(slices.Clone(ss), func(s Spec) bool { return s.Built })
}

// Citing are the paths, from the repository's root, of the specs that cite
// id, in order; an empty list, not nil, where none does.
func (ss Specs) Citing(id record.ID) []string {
	paths := []string{}
	for _, s := range ss {
		if slices.Contains(s.Cites, id) {
			paths = append(paths, path.Join(Dir, s.Path))
		}
	}
	return paths
}

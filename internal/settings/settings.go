// Package settings reads a project's settings: .ledger.toml, at the root of
// its repository.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// File is the settings' file name, at the repository's root.
const File = ".ledger.toml"

// DefaultPageLimit is how many lines a page may run to before it is reported,
// where the settings give no page_limit.
const DefaultPageLimit = 800

// Settings are what a project sets. Only Format and Owner are required.
type Settings struct {
	Format int    // the record's format
	Owner  string // whose agreement Claude's calls wait on
	// People are those beyond the owner who decide or answer; Claude is
	// always one, unnamed.
	People []string
	// Pages are checked beyond .ledger/product.md, plan.md and glossary.md.
	Pages []string
	// Frozen are files, or folders of them, that never change once committed.
	Frozen    []string
	PageLimit int // lines
}

// Freezes reports whether the settings freeze the file at p, a path from the
// repository's root: it, or a folder holding it, is among Frozen.
func (s Settings) Freezes(p string) bool {
	p = path.Clean(p)
	for _, frozen := range s.Frozen {
		frozen = path.Clean(frozen)
		if p == frozen || strings.HasPrefix(p, frozen+"/") {
			return true
		}
	}
	return false
}

// settingsTOML is .ledger.toml as it is written. Encode leaves out an
// optional setting that holds nothing.
type settingsTOML struct {
	Format    int      `toml:"format"`
	Owner     string   `toml:"owner"`
	People    []string `toml:"people,omitempty"`
	Pages     []string `toml:"pages,omitempty"`
	Frozen    []string `toml:"frozen,omitempty"`
	PageLimit int      `toml:"page_limit,omitzero"`
}

// Encode is the text of .ledger.toml holding s: the required settings first,
// then each optional one s sets, leaving out a page_limit that is the
// default. Parse reads it back as s.
func Encode(s Settings) ([]byte, error) {
	w := settingsTOML{
		Format: s.Format,
		Owner:  s.Owner,
		People: s.People,
		Pages:  s.Pages,
		Frozen: s.Frozen,
	}
	if s.PageLimit != DefaultPageLimit {
		w.PageLimit = s.PageLimit
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(w); err != nil {
		return nil, fmt.Errorf("encode %s: %w", File, err)
	}
	return buf.Bytes(), nil
}

// Load reads the settings in the repository at root. Where there is no
// settings file, the error matches fs.ErrNotExist.
func Load(root string) (Settings, error) {
	text, err := os.ReadFile(filepath.Join(root, File))
	if err != nil {
		return Settings{}, fmt.Errorf("read settings: %w", err)
	}
	return Parse(text)
}

// Parse reads settings from the text of .ledger.toml, refusing a setting it
// doesn't know, and names every problem it finds.
func Parse(text []byte) (Settings, error) {
	var w settingsTOML
	meta, err := toml.Decode(string(text), &w)
	if err != nil {
		return Settings{}, fmt.Errorf("%s: %w", File, err)
	}
	var problems []string
	for _, key := range meta.Undecoded() {
		problems = append(problems, fmt.Sprintf("unknown setting %q", key.String()))
	}
	problems = append(problems, required(&meta, w)...)
	problems = append(problems, names("people", w.People)...)
	problems = append(problems, paths("pages", w.Pages)...)
	problems = append(problems, paths("frozen", w.Frozen)...)
	if meta.IsDefined("page_limit") && w.PageLimit < 1 {
		problems = append(problems, fmt.Sprintf("page_limit must be 1 or more, not %d", w.PageLimit))
	}
	if len(problems) > 0 {
		return Settings{}, refused(problems)
	}
	limit := w.PageLimit
	if !meta.IsDefined("page_limit") {
		limit = DefaultPageLimit
	}
	return Settings{
		Format:    w.Format,
		Owner:     w.Owner,
		People:    w.People,
		Pages:     w.Pages,
		Frozen:    w.Frozen,
		PageLimit: limit,
	}, nil
}

func required(meta *toml.MetaData, w settingsTOML) []string {
	var problems []string
	switch {
	case !meta.IsDefined("format"):
		problems = append(problems, "format is missing: the record's format, 1 for now")
	case w.Format < 1:
		problems = append(problems, fmt.Sprintf("format must be 1 or more, not %d", w.Format))
	}
	if strings.TrimSpace(w.Owner) == "" {
		problems = append(problems, "owner is missing: whose agreement Claude's calls wait on")
	}
	return problems
}

func names(key string, list []string) []string {
	var problems []string
	for _, name := range list {
		if strings.TrimSpace(name) == "" {
			problems = append(problems, key+" holds an empty name")
		}
	}
	return problems
}

// paths refuses a path that isn't inside the repository, as each in list is
// read from its root.
func paths(key string, list []string) []string {
	var problems []string
	for _, p := range list {
		clean := path.Clean(p)
		if p == "" || path.IsAbs(p) || clean == ".." || strings.HasPrefix(clean, "../") {
			problems = append(problems, fmt.Sprintf("%s path %q must be inside the repository, from its root", key, p))
		}
	}
	return problems
}

// refused is every problem found, each naming the file, one a line.
func refused(problems []string) error {
	errs := make([]error, len(problems))
	for i, p := range problems {
		errs[i] = fmt.Errorf("%s: %s", File, p)
	}
	return errors.Join(errs...)
}

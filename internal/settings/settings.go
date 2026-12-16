// Package settings reads a project's settings: .ledger.toml, at the root of
// its repository.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// File is the settings' file name, at the repository's root.
const File = ".ledger.toml"

// Settings are what a project sets. Only Format is required.
type Settings struct {
	Format int // the record's format
	// People are those who use Ledger, each an id with a name; Claude is
	// always one, unlisted. Contacts are those outside it whose answer or
	// word the record carries (D5pgvw).
	People   []record.Named[record.Person]
	Contacts []record.Named[record.Contact]
	// Pages are checked beyond .ledger/product.md, now.md and glossary.md.
	Pages []string
	// Frozen are files, or folders of them, that never change once committed.
	Frozen []string
	// PageLimits are limits in lines, each by its page's path from the
	// repository's root, cleaned, in place of the page's default.
	PageLimits map[string]int
	// Encrypt is the record kept encrypted in git, each line on its own, and
	// plain on disk on a machine with a key.
	Encrypt bool
	// Former is who a record before format 7 names, by name: read only for
	// migrate to make the people and contacts from, and never written.
	Former Former
}

// Former is who the settings of a record before format 7 name: its owner,
// whose agreement Claude's calls waited on, and the people beyond them.
type Former struct {
	Owner  string
	People []string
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

// settingsTOML is .ledger.toml as it is read. Owner, and people as a list
// of names, are a record's before format 7, read only for migrate.
type settingsTOML struct {
	Format     int            `toml:"format"`
	Owner      string         `toml:"owner"`
	People     peopleTOML     `toml:"people"`
	Contacts   peopleTOML     `toml:"contacts"`
	Pages      []string       `toml:"pages"`
	Frozen     []string       `toml:"frozen"`
	PageLimits pageLimitsTOML `toml:"page_limits"`
	Encrypt    bool           `toml:"encrypt"`
	// PageLimit is format 1's one limit for every page, read only for
	// migrate to move into PageLimits, so never written.
	PageLimit int `toml:"page_limit,omitzero"`
}

// settingsOut is .ledger.toml as it is written: the required settings
// first, then each optional one that holds something, the people and the
// contacts last, as tables.
type settingsOut struct {
	Format     int            `toml:"format"`
	Pages      []string       `toml:"pages,omitempty"`
	Frozen     []string       `toml:"frozen,omitempty"`
	PageLimits pageLimitsTOML `toml:"page_limits,omitempty"`
	Encrypt    bool           `toml:"encrypt,omitempty"`
	People     []namedTOML    `toml:"people,omitempty"`
	Contacts   []namedTOML    `toml:"contacts,omitempty"`
}

// Encode is the text of .ledger.toml holding s: the required settings first,
// then each optional one s sets, the people and the contacts last. Parse
// reads it back as s. Former is never written.
func Encode(s Settings) ([]byte, error) {
	w := settingsOut{
		Format:     s.Format,
		Pages:      s.Pages,
		Frozen:     s.Frozen,
		PageLimits: s.PageLimits,
		Encrypt:    s.Encrypt,
		People:     namedOut(s.People),
		Contacts:   namedOut(s.Contacts),
	}
	var buf bytes.Buffer
	if err := encoder(&buf).Encode(w); err != nil {
		return nil, fmt.Errorf("encode %s: %w", File, err)
	}
	return buf.Bytes(), nil
}

// Parse reads settings from the text of .ledger.toml, refusing a setting it
// doesn't know, and names every problem it finds. Format 1's page_limit is
// read only to be judged, and refused from format 2, where each page has a
// limit of its own; migrate moves it into page_limits. An owner, and people
// listed by name, are read only before format 7, as Former; migrate makes
// the people and contacts from them.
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
	persons, contacts, whoProblems := who(w)
	problems = append(problems, whoProblems...)
	problems = append(problems, paths("pages", w.Pages)...)
	problems = append(problems, paths("frozen", w.Frozen)...)
	limits, limitProblems := w.PageLimits.cleaned()
	problems = append(problems, limitProblems...)
	if err := errors.Join(refused(problems), formerPageLimit(&meta, w)); err != nil {
		return Settings{}, err
	}
	return Settings{
		Format:     w.Format,
		People:     persons,
		Contacts:   contacts,
		Pages:      w.Pages,
		Frozen:     w.Frozen,
		PageLimits: limits,
		Encrypt:    w.Encrypt,
		Former:     former(w),
	}, nil
}

func required(meta *toml.MetaData, w settingsTOML) []string {
	var problems []string
	switch {
	case !meta.IsDefined("format"):
		problems = append(problems, "format is missing: the format the record is in, a whole number from 1, which ledger migrate moves on")
	case w.Format < 1:
		problems = append(problems, fmt.Sprintf("format must be 1 or more, not %d", w.Format))
	}
	if w.Format < PeopleFormat && strings.TrimSpace(w.Owner) == "" {
		problems = append(problems, "owner is missing: whose agreement Claude's calls wait on")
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

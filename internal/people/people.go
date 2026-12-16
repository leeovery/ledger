// Package people adds to a project's people and contacts: a person joining
// from their own machine, and a contact, outside Ledger, whose answer or
// word the record carries (D873ft, D5pgvw).
package people

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// refusedError is a change to the people or contacts Ledger won't make, and
// what to do about it.
type refusedError struct {
	why, fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets the change be made.
func (e *refusedError) Fix() string { return e.fix }

// ensureName refuses a name no one can go by: empty, or Claude's.
func ensureName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return &refusedError{why: "a name is needed, and none was given"}
	case strings.EqualFold(strings.TrimSpace(name), string(record.Claude)):
		return &refusedError{why: "no one but Claude goes by the name Claude", fix: "give another name"}
	}
	return nil
}

// AddContact adds a contact named name to p, its id drawn by newID, at the
// end of .ledger.toml, every other line kept as written, and stages the
// settings. It commits nothing (D123). It refuses a name a contact goes by
// already, and one no one can go by.
func AddContact(ctx context.Context, p project.Project, r git.Runner, name string, newID func() record.Contact) (record.Named[record.Contact], error) {
	name = strings.TrimSpace(name)
	if err := ensureName(name); err != nil {
		return record.Named[record.Contact]{}, err
	}
	for _, c := range p.Rules().People.Contacts() {
		if strings.EqualFold(c.Name, name) {
			return record.Named[record.Contact]{}, &refusedError{
				why: fmt.Sprintf("%s is a contact already, as %s", c.Name, c.ID),
				fix: "name them as they are, or give the new contact a name of their own",
			}
		}
	}
	c := record.Named[record.Contact]{ID: newID(), Name: name}
	err := editSettings(ctx, p, r, func(text []byte) ([]byte, error) { return settings.AddContact(text, c) })
	if err != nil {
		return record.Named[record.Contact]{}, err
	}
	return c, nil
}

// editSettings rewrites .ledger.toml as edit makes it, under the log's
// lock, so no migration reads it halfway, then stages it.
func editSettings(ctx context.Context, p project.Project, r git.Runner, edit func([]byte) ([]byte, error)) error {
	at := filepath.Join(p.Root, settings.File)
	err := p.Log().Hold(ctx, func() error {
		text, err := os.ReadFile(at)
		if err != nil {
			return fmt.Errorf("read settings: %w", err)
		}
		if format, ok := settings.FormatOf(text); ok {
			if err := project.FormatWritable(format, p.Writes()); err != nil {
				return err
			}
		}
		edited, err := edit(text)
		if err != nil {
			return err
		}
		return atomicfile.Write(at, edited, atomicfile.PermOf(at))
	})
	if err != nil {
		return err
	}
	if err := p.Git(r).Stage(ctx, []string{settings.File}); err != nil {
		return fmt.Errorf("stage %s: %w", settings.File, err)
	}
	return nil
}

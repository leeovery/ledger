// Package people adds to a project's people and contacts: a person joining
// from their own machine, and a contact, outside Ledger, whose answer or
// word the record carries (D873ft, D5pgvw).
package people

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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

// ensureNoContact refuses name for a new person where a contact goes by
// it, as one name naming both a person and a contact reads as either.
func ensureNoContact(people record.People, name string) error {
	for _, c := range people.Contacts() {
		if strings.EqualFold(c.Name, name) {
			return &refusedError{
				why: fmt.Sprintf("%s is a contact's name, %s's, and a person and a contact never share one", c.Name, c.ID),
				fix: "join under a name of your own, such as your full name",
			}
		}
	}
	return nil
}

// AddContact adds a contact named name to p, its id drawn by newID, at the
// end of the contacts in the people file, every other line kept as
// written, and stages it. It commits nothing (D123). It refuses a name one
// of the people or the contacts goes by already, one no one can go by, and
// a record of another format than the one this Ledger writes.
func AddContact(ctx context.Context, p project.Project, r git.Runner, name string, newID func() record.Contact) (record.Named[record.Contact], error) {
	if err := p.Writable(); err != nil {
		return record.Named[record.Contact]{}, err
	}
	name = strings.TrimSpace(name)
	if err := ensureName(name); err != nil {
		return record.Named[record.Contact]{}, err
	}
	people := p.Rules().People
	for _, c := range people.Contacts() {
		if strings.EqualFold(c.Name, name) {
			return record.Named[record.Contact]{}, &refusedError{
				why: fmt.Sprintf("%s is a contact already, as %s", c.Name, c.ID),
				fix: "name them as they are, or give the new contact a name of their own",
			}
		}
	}
	if found := people.Lookup(name); len(found) > 0 {
		return record.Named[record.Contact]{}, &refusedError{
			why: fmt.Sprintf("%s is one of the people, as %s, and a person and a contact never share a name", found[0].Name, ids(found)),
			fix: "give the contact a name of their own, such as their full name or their role",
		}
	}
	c := record.Named[record.Contact]{ID: newID(), Name: name}
	err := editPeople(ctx, p, r, func(text []byte) ([]byte, error) { return settings.AddContact(text, c) })
	if err != nil {
		return record.Named[record.Contact]{}, err
	}
	return c, nil
}

// editPeople rewrites the people file as edit makes it, under the log's
// lock, so no migration reads it halfway, then stages it. A people file
// that isn't there is edited from nothing. It refuses where the settings,
// read again under the lock, are of another format than this Ledger
// writes.
func editPeople(ctx context.Context, p project.Project, r git.Runner, edit func([]byte) ([]byte, error)) error {
	at := filepath.Join(p.Root, filepath.FromSlash(settings.PeopleFile))
	err := p.Log().Hold(ctx, func() error {
		set, err := os.ReadFile(filepath.Join(p.Root, settings.File))
		if err != nil {
			return fmt.Errorf("read settings: %w", err)
		}
		if format, ok := settings.FormatOf(set); ok {
			if err := project.FormatWritable(format, p.Writes()); err != nil {
				return err
			}
		}
		text, err := os.ReadFile(at)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", settings.PeopleFile, err)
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
	if err := p.Git(r).Stage(ctx, []string{settings.PeopleFile}); err != nil {
		return fmt.Errorf("stage %s: %w", settings.PeopleFile, err)
	}
	return nil
}

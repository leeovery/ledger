// Package people changes a project's people, contacts and services: a
// person joining from their own machine, or leaving; a contact, outside
// Ledger, whose answer or word the record carries; and a service, holding
// access without being a person (D873ft, D5pgvw, D3nyz2, D7nsx4).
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

// ensureNew refuses name for someone new: one no one can go by, as
// record.CheckName judges it, and one the other kind goes by, as shared,
// record.People's CheckPersonName or CheckContactName, judges it. fix is
// how to give another.
func ensureNew(name string, shared func(string) error, fix string) error {
	err := record.CheckName(name)
	if err == nil {
		err = shared(name)
	}
	if err != nil {
		return &refusedError{why: err.Error(), fix: fix}
	}
	return nil
}

// AddContact adds a contact named name to p, its id drawn by newID, at the
// end of the contacts in the people file, every other line kept as
// written, and stages it. It commits nothing (D123). It refuses a name a
// contact goes by already, one no one can go by, one of the people's, and a
// record of another format than the one this Ledger writes; and a machine
// whose person has left, as ledger add does, as nothing is recorded there
// (D3nyz2).
func AddContact(ctx context.Context, p project.Project, r git.Runner, name string, newID func() record.Contact) (record.Named[record.Contact], error) {
	if err := p.Writable(); err != nil {
		return record.Named[record.Contact]{}, err
	}
	people := p.Rules().People
	if err := ensureNotLeft(ctx, p.Git(r), people); err != nil {
		return record.Named[record.Contact]{}, err
	}
	name = strings.TrimSpace(name)
	if err := ensureNew(name, people.CheckContactName, "give the contact a name of their own, such as their full name or their role"); err != nil {
		return record.Named[record.Contact]{}, err
	}
	if c, ok := contactNamed(people, name); ok {
		return record.Named[record.Contact]{}, &refusedError{
			why: fmt.Sprintf("%s is a contact already, as %s", c.Name, c.ID),
			fix: "name them as they are, or give the new contact a name of their own",
		}
	}
	c := record.Named[record.Contact]{ID: newID(), Name: name}
	err := editPeople(ctx, p, r, func(text []byte) ([]byte, error) { return settings.AddContact(text, c) })
	if err != nil {
		return record.Named[record.Contact]{}, fmt.Errorf("add %s to the contacts in %s: %w", name, settings.PeopleFile, err)
	}
	return c, nil
}

// ensureNotLeft refuses a machine whose person, as git's config in repo
// names them, is one of people who has left, as people.Joined refuses
// them. A machine with no person, or one not yet of the people, it passes,
// as a contact needs no person.
func ensureNotLeft(ctx context.Context, repo git.Repo, people record.People) error {
	machine, err := project.MachinePerson(ctx, repo)
	if err != nil || !people.HasLeft(machine) {
		return err
	}
	return people.Joined(machine)
}

// contactNamed is the contact going by name, case aside, if one does.
func contactNamed(people record.People, name string) (record.Named[record.Contact], bool) {
	for _, c := range people.Contacts() {
		if strings.EqualFold(c.Name, name) {
			return c, true
		}
	}
	return record.Named[record.Contact]{}, false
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

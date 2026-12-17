package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"filippo.io/age"
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// newAccessCommand is access: writes opens the project for the commands
// that change access, reads for the one that lists it.
func newAccessCommand(writes, reads Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "access",
		Short: "Give, take and change the keys that open an encrypted record",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newAccessAddCommand(writes), newAccessRemoveCommand(writes), newAccessRotateCommand(writes), newAccessListCommand(reads))
	return cmd
}

// accessRefusals are the refusals every change of access shares, as its
// help words them.
const accessRefusals = "It refuses where the record isn't encrypted, or is locked on this machine, as no key in your keys folder opens it."

func newAccessAddCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "add NAME [KEY]",
		Short: "Give someone access: lock the record's project keys for their public key",
		Long: "Give one of the people access to the record, NAME being their name or id: lock its ring of project keys for the public key " +
			"their access file, .ledger/access/ID, holds alone, as ledger join leaves it, and stage it. " +
			"Given KEY, an age post-quantum public key as ledger key new prints it, lock the ring for KEY instead, in .ledger/access/NAME. " +
			"It commits nothing. " + accessRefusals +
			" It refuses one of the people whose access file isn't there, or locks the ring already, and with KEY, a NAME an access file has already.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeAccess(cmd.Context(), deps, func(ctx context.Context, p project.Project, held []age.Identity) (encryption.Changed, error) {
				people := p.Rules().People
				name, err := holder(people, args[0])
				switch {
				case err != nil:
					return encryption.Changed{}, err
				case len(args) == 2:
					return deps.Access.Add(ctx, p, held, name, args[1])
				case !people.Has(record.Person(name)):
					return encryption.Changed{}, &record.UnknownNameError{Field: "NAME", Word: name}
				}
				return deps.Access.Grant(ctx, p, held, record.Named[record.Person]{ID: record.Person(name), Name: people.Name(name)})
			})
		},
	}
}

func newAccessRemoveCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Take a key's access away: a new project key, locked for everyone left",
		Long: "Take the access .ledger/access/NAME gives away, a person's file found by their id, then by their name: remove it, add a new project key to the ring, lock the ring " +
			"again for every access file left, and stage .ledger/access. Nothing is encrypted again: lines keep the key they " +
			"were sealed with until they change, so NAME's key still opens what it opened before. It commits nothing. " +
			accessRefusals + " It refuses the last access file, which would lock everyone out.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeAccess(cmd.Context(), deps, func(ctx context.Context, p project.Project, held []age.Identity) (encryption.Changed, error) {
				people := p.Rules().People
				name, err := holder(people, args[0])
				if err != nil {
					return encryption.Changed{}, err
				}
				if who := record.Person(name); people.Has(who) {
					if name, err = deps.Access.FileOf(p, record.Named[record.Person]{ID: who, Name: people.Name(name)}); err != nil {
						return encryption.Changed{}, err
					}
				}
				return deps.Access.Remove(ctx, p, held, name)
			})
		},
	}
}

func newAccessRotateCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "rotate",
		Short: "Change the project key: a new one, locked for every access file",
		Long: "Add a new project key to the ring, lock the ring again for every access file, and stage .ledger/access. " +
			"Nothing is encrypted again: lines keep the key they were sealed with until they change. It commits nothing. " +
			accessRefusals,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return changeAccess(cmd.Context(), deps, deps.Access.Rotate)
		},
	}
}

// holders words the access files named files as a list, each of one of
// the people by their current name.
func (l *lines) holders(files []string) string {
	names := make([]string, len(files))
	for i, file := range files {
		names[i] = l.name(file)
	}
	return strings.Join(names, ", ")
}

// errNoAccessForClaude refuses access for Claude, who works in a person's
// session, with their key.
var errNoAccessForClaude = errors.New("no access is given to Claude, who works in a person's session, with their key")

// holder is the name of the access file NAME gives: the id of the person
// it names, as a person keeps one access file, named by their id; or NAME
// as given, for a key of no person, such as a build machine's. It refuses
// Claude and a contact, who hold no access.
func holder(people record.People, name string) (string, error) {
	if strings.EqualFold(name, string(record.Claude)) {
		return "", errNoAccessForClaude
	}
	if found := people.Lookup(name); len(found) > 0 {
		who, err := people.Person("NAME", name)
		return string(who), err
	}
	if contacts := people.Contacts(); slices.ContainsFunc(contacts, func(c record.Named[record.Contact]) bool {
		return strings.EqualFold(c.Name, name) || string(c.ID) == name
	}) {
		return "", fmt.Errorf("%s is a contact, outside Ledger, who holds no access: give it to one of the people", name)
	}
	return name, nil
}

// changeAccess opens the project, reads the machine's keys, and changes
// access as change does, then says what it did.
func changeAccess(ctx context.Context, deps Deps, change func(context.Context, project.Project, []age.Identity) (encryption.Changed, error)) error {
	p, err := deps.Open(ctx)
	if err != nil {
		return err
	}
	held, err := readKeys(deps)
	if err != nil {
		return err
	}
	done, err := change(ctx, p, held.Identities())
	if err != nil {
		return err
	}
	return writeAccessChanged(deps.Out, done, p.Rules().People)
}

// writeAccessChanged says what a change of access did, and that the commit
// is left to make, naming an access file of one of the people by their
// current name in people.
func writeAccessChanged(w io.Writer, done encryption.Changed, people record.People) error {
	out := &lines{w: w, people: people}
	if done.Key == "" {
		file := strings.Join(done.Locked, ", ")
		name := out.name(file)
		out.say("locked the ring for %s, in %s/%s, and staged it", name, access.Dir, file)
		out.say("next: commit %s/%s, and push it: once %s pulls it, their key opens the record", access.Dir, file, name)
		return out.err
	}
	if done.Removed != "" {
		out.say("removed %s/%s", access.Dir, done.Removed)
	}
	out.say("made the project key %s, and locked the ring again for %s", done.Key, out.holders(done.Locked))
	out.say("staged %s/", access.Dir)
	out.say("next: commit %s/; new lines seal with %s here at once, and on other machines once it reaches the default branch", access.Dir, done.Key)
	return out.err
}

func newAccessListCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the access files: each one's name and public key",
		Long: "List each access file in .ledger/access, by name, with the public key it locks the ring for. A file that " +
			"keeps only its public key, locking no ring, is marked: it asks for access, which only ledger access add NAME grants. It refuses " +
			"where the record isn't encrypted.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			holders, err := deps.Access.List(p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(deps.Out, accessListResult(holders))
			}
			out := &lines{w: deps.Out, people: p.Rules().People}
			for _, h := range holders {
				if h.Locked {
					out.say("%s %s", out.name(h.Name), h.Recipient)
				} else {
					out.say("%s %s %s", out.name(h.Name), h.Recipient, recipientOnly)
				}
			}
			return out.err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each access file's name, public key and locks_ring as JSON: locks_ring is false for a file holding its public key alone, locking no ring")
	return cmd
}

// AccessListResult is what ledger access list --json shows: the access
// files, by name.
type AccessListResult struct {
	AccessFiles []AccessFileResult `json:"access_files"`
}

// AccessFileResult is an access file: its name, its public key, and
// whether it locks the ring. A file that holds only its public key locks
// no ring.
type AccessFileResult struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	LocksRing bool   `json:"locks_ring"`
}

// accessListResult maps the access files into what access list --json
// shows.
func accessListResult(holders []encryption.Holder) AccessListResult {
	out := make([]AccessFileResult, len(holders))
	for i, h := range holders {
		out[i] = AccessFileResult{Name: h.Name, PublicKey: h.Recipient, LocksRing: h.Locked}
	}
	return AccessListResult{AccessFiles: out}
}

// recipientOnly marks an access file that keeps only its public key.
const recipientOnly = "(its public key alone, locking no ring: a request for access, which only ledger access add NAME grants)"

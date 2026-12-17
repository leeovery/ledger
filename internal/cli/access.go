package cli

import (
	"context"
	"io"
	"strings"

	"filippo.io/age"
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// newAccessCommand is access, opening the project by deps for each of its
// commands: those that change access, and the one that lists it, which
// reads the access files by their people, so refuses a record at an older
// format, as they do.
func newAccessCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "access",
		Short: "Give, take and change the keys that open an encrypted record",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newAccessAddCommand(deps), newAccessRemoveCommand(deps), newAccessRotateCommand(deps), newAccessListCommand(deps))
	return cmd
}

// accessRefusals are the refusals every change of access shares, as its
// help words them.
const accessRefusals = "It refuses where the record isn't encrypted, or is locked on this machine, as no key in your keys folder opens it."

func newAccessAddCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "add NAME [KEY]",
		Short: "Give one of the people access: grant their request, or lock the record's project keys for their public key",
		Long: "Give one of the people access to the record, NAME being their name or id. With NAME alone, grant their request: lock its ring of project keys for the public key " +
			"their request, .ledger/access/ID.request, holds, as ledger join leaves it, in their access file, .ledger/access/ID, and stage the request renamed to it. " +
			"Given KEY, an age post-quantum public key as ledger key new prints it, lock the ring for KEY instead, in .ledger/access/ID. " +
			"It commits nothing. " + accessRefusals +
			" It refuses Claude, a contact, someone not yet one of the people, who joins first, and one who has an access file already; " +
			"with NAME alone, one who hasn't asked, and with KEY, one who has, whose request is granted instead.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeAccess(cmd.Context(), deps, func(ctx context.Context, p project.Project, held []age.Identity) (encryption.Changed, error) {
				if len(args) == 2 {
					return deps.Access.Add(ctx, p, held, args[0], args[1])
				}
				return deps.Access.Grant(ctx, p, held, args[0])
			})
		},
	}
}

func newAccessRemoveCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Take a person's access away, as for a lost key: a new project key, locked for everyone left",
		Long: "Take away the access of one of the people, NAME being their name or id, as for a key that is lost: remove their access file, .ledger/access/ID, add a new project key to the ring, lock the ring " +
			"again for every access file left, and stage .ledger/access. Nothing is encrypted again: lines keep the key they " +
			"were sealed with until they change, so their key still opens what it opened before. A request is left as it is. It commits nothing. " +
			"Someone leaving the project is marked with ledger leave NAME, which takes their access away itself. " +
			"Of one who has left, whose files a check refuses, it takes their access file and their request, either or both, on a record encrypted or kept plain, and makes a new project key only on an encrypted one. " +
			"Of anyone else, it refuses where the record isn't encrypted. " +
			"It refuses where the record is locked on this machine, as no key in your keys folder opens it; one still on the project with no access file; and the last access file of the people, which would lock everyone out, requests and services' access files not counting.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return changeAccess(cmd.Context(), deps, func(ctx context.Context, p project.Project, held []age.Identity) (encryption.Changed, error) {
				return deps.Access.Remove(ctx, p, held, args[0])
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
			"In a merge, it reads each side's access files from git, conflicts and all, and locks both sides' rings and the new key " +
			"for each of the people still on the project, and each service still listed, given access on a side, whom neither side took it from; " +
			"a merge where both sides changed access is refused until it runs. " +
			accessRefusals,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return changeAccess(cmd.Context(), deps, deps.Access.Rotate)
		},
	}
}

// holders words the holders of access files as a list, each by their
// current name.
func (l *lines) holders(holders []record.Holder) string {
	names := make([]string, len(holders))
	for i, who := range holders {
		names[i] = l.name(string(who))
	}
	return strings.Join(names, ", ")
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
// is left to make, naming each person by their current name in people.
func writeAccessChanged(w io.Writer, done encryption.Changed, people record.People) error {
	out := &lines{w: w, people: people}
	if done.Key == "" && done.Removed == "" {
		writeGranted(out, done)
		return out.err
	}
	sayChanged(out, done)
	who := done.Removed
	switch person, ok := who.Person(); {
	case done.Merged:
		out.say("next: commit the merge, and push")
	case ok && !people.HasLeft(person):
		out.say("next: if %s is leaving the project, mark them as having left with ledger leave %s; then commit %s and %s/, and push",
			out.name(string(who)), handle(people, string(who)), settings.PeopleFile, access.Dir)
	default:
		out.say("next: commit %s/, and push", access.Dir)
	}
	saySealing(out, done)
	return out.err
}

// writeGranted says how done gave one person access, locking the ring for
// them, and that the commit is left to make.
func writeGranted(out *lines, done encryption.Changed) {
	who := done.Locked[0]
	name, file := out.name(string(who)), access.Path(who)
	if done.Granted {
		out.say("granted %s's request: renamed %s to %s, locking the ring for its key, and staged it", name, access.Entry{Holder: who, Request: true}.Path(), file)
		file = access.Dir + "/"
	} else {
		out.say("locked the ring for %s, in %s, and staged it", name, file)
	}
	out.say("next: commit %s, and push it: once %s pulls it, their key opens the record", file, name)
}

// sayChanged says what taking access away, or changing the project key,
// did: the files it removed, where it removed any, the key it made, where
// it made one, and whom it locked the ring again for, both sides' rings in
// a merge, and that it staged .ledger/access.
func sayChanged(out *lines, done encryption.Changed) {
	sayRemoved(out, done)
	for _, e := range done.Dropped {
		out.say("removed %s, %s", e.Path(), ownFile(out.people, e))
	}
	switch {
	case done.Merged:
		out.say("made the project key %s, and locked it, with both sides' rings, for %s", done.Key, out.holders(done.Locked))
	case done.Key != "":
		out.say("made the project key %s, and locked the ring again for %s", done.Key, out.holders(done.Locked))
	}
	out.say("staged %s/", access.Dir)
}

// ownFile words e, an access file or a request, as its holder's.
func ownFile(people record.People, e access.Entry) string {
	// A possessive takes the bare name: "Dana (left)'s" reads badly.
	name := people.Label(string(e.Holder))
	switch {
	case e.Request:
		return name + "'s request for access"
	case people.HasService(record.Service(e.Holder)):
		// A service's name is any words, which a possessive reads badly after.
		return "the access file of " + name
	}
	return name + "'s access file"
}

// sayRemoved says which of the Removed person's files done removed, if any.
func sayRemoved(out *lines, done encryption.Changed) {
	who := done.Removed
	file, asked := access.Entry{Holder: who}, access.Entry{Holder: who, Request: true}
	switch {
	case done.Answered:
		out.say("removed %s, %s, and %s, the request beside it, answered", file.Path(), ownFile(out.people, file), asked.Path())
	case done.Declined:
		out.say("removed %s, %s", asked.Path(), ownFile(out.people, asked))
	case who != "":
		out.say("removed %s, %s", file.Path(), ownFile(out.people, file))
	}
}

// saySealing says when done's new project key seals, where it made one.
func saySealing(out *lines, done encryption.Changed) {
	if done.Key == "" {
		return
	}
	out.say("new lines seal with %s here at once, and on other machines once it reaches the default branch", done.Key)
}

func newAccessListCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the access files and requests: each one's person and public key",
		Long: "List each access file in .ledger/access, by its person's name, with the public key it locks the ring for, and each request for access, " +
			"marked, which only ledger access add NAME grants. It refuses where the record isn't encrypted.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			holders, err := deps.Access.List(cmd.Context(), p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(deps.Out, accessListResult(holders))
			}
			out := &lines{w: deps.Out, people: p.Rules().People}
			for _, h := range holders {
				if h.Request {
					out.say("%s %s %s", out.name(string(h.ID)), h.Recipient, requestMarked)
				} else {
					out.say("%s %s", out.name(string(h.ID)), h.Recipient)
				}
			}
			return out.err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each file's name, public key and locks_ring as JSON: locks_ring is false for a request, which holds its public key alone")
	return cmd
}

// AccessListResult is what ledger access list --json shows: the access
// files and requests, by name.
type AccessListResult struct {
	AccessFiles []AccessFileResult `json:"access_files"`
}

// AccessFileResult is an access file or a request: its file's name, its
// public key, and whether it locks the ring. A request holds only its
// public key, and locks no ring.
type AccessFileResult struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
	LocksRing bool   `json:"locks_ring"`
}

// accessListResult maps the access files and requests into what access
// list --json shows.
func accessListResult(holders []encryption.Holder) AccessListResult {
	out := make([]AccessFileResult, len(holders))
	for i, h := range holders {
		out[i] = AccessFileResult{Name: h.Name, PublicKey: h.Recipient, LocksRing: !h.Request}
	}
	return AccessListResult{AccessFiles: out}
}

// requestMarked marks a request for access, as access list prints it.
const requestMarked = "(a request for access, which only ledger access add NAME grants)"

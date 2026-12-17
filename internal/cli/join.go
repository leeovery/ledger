package cli

import (
	"io"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

func newJoinCommand(deps Deps) *cobra.Command {
	var name, key string
	cmd := &cobra.Command{
		Use:   "join --name NAME [--key KEY]",
		Short: "Join the project as this machine's person",
		Long: "Join the project as this machine's person, by the id ledger.person in git's config gives, as git reads it here. " +
			"With none, the machine takes the id of the person NAME names, or a new one, added to the people in .ledger/people.toml. " +
			"With one the project doesn't know, it refuses where NAME is one of the people, by another id, saying how to take theirs, " +
			"and otherwise adds a person of that id. With one the project knows, it says so. " +
			"It sets ledger.person in the global git config where it holds none, and never changes one set. " +
			"Where an access file named NAME, given before you joined with ledger access add NAME KEY, is for a key here, it renames it to .ledger/access/ID, as a person's access file is named by their id. " +
			"Else, where the record is encrypted and no key here opens it, it asks for access, in each case: it writes .ledger/access/ID holding only the public key " +
			"of the key --key names in your keys folder, or the only one there, or one it makes, printing its public half, and someone with access grants it with ledger access add NAME. " +
			"Where your access file is for a key on another machine, locking the record or asking for access, it refuses: bring that key here. " +
			"It refuses NAME where a contact goes by it, --key where it names no key here or where join asks for no access, and a record of another format than this Ledger writes. " +
			"It judges all of this before writing anything, stages what it writes, and commits nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			held, err := readKeys(deps)
			if err != nil {
				return err
			}
			in := people.Join{Name: name, Key: key, Held: held}
			done, err := deps.Joiner.Join(cmd.Context(), p, in)
			if err != nil {
				return err
			}
			return writeJoined(deps.Out, done, deps.Keys)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "the name you go by, or the id of the person you are")
	cmd.Flags().StringVar(&key, "key", "", "the key in your keys folder to ask for access with, where it holds several")
	_ = cmd.MarkFlagRequired("name") // the flag is defined just above, so marking it can't fail
	return cmd
}

// writeJoined says what joining did, and what is left to commit.
func writeJoined(w io.Writer, done people.Joined, folder keys.Folder) error {
	out := &lines{w: w}
	who := done.Person
	var staged []string
	switch {
	case done.Listed:
		out.say("added %s to the people in %s, as %s, and staged it", who.Name, settings.PeopleFile, who.ID)
		staged = append(staged, settings.PeopleFile)
	case done.Known:
		out.say("this machine's person is %s, %s, one of the people already", who.Name, who.ID)
	default:
		out.say("this machine is %s's, %s, one of the people already", who.Name, who.ID)
	}
	if done.Seated {
		out.say("%s", seated(who.ID))
	}
	if done.Made != nil {
		sayKeyMade(out, filepath.Join(string(folder), done.Made.Name()), *done.Made)
	}
	request := access.Dir + "/" + string(who.ID)
	if done.Renamed != "" {
		out.say("renamed %s/%s to %s, as a person's access file is named by their id, and staged it", access.Dir, done.Renamed, request)
		staged = append(staged, access.Dir+"/")
	}
	switch done.Access {
	case encryption.RequestedMade:
		out.say("asked for access: wrote %s, holding only your public key, and staged it", request)
		staged = append(staged, request)
	case encryption.RequestedAlready:
		out.say("asked for access already: %s holds your public key", request)
	case encryption.RequestedHeld, encryption.RequestedNeeded, encryption.RequestedUnknown:
	}
	if len(staged) > 0 {
		out.say("next: commit %s, and push", joinPaths(staged))
	} else if done.Known && done.Access != encryption.RequestedAlready && done.Renamed == "" {
		out.say("nothing to change")
	}
	if done.Access == encryption.RequestedMade || done.Access == encryption.RequestedAlready {
		out.say("then someone with access grants it with ledger access add %s, and once you pull that, the record opens here", who.Name)
	}
	return out.err
}

// joinPaths words paths as a list.
func joinPaths(paths []string) string {
	return record.AndList(paths)
}

func newContactCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "contact",
		Short: "Add contacts: those outside Ledger whose answer or word the record carries",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "add NAME",
		Short: "Add a contact, named NAME, with a new id",
		Long: "Add a contact to .ledger.toml: someone outside Ledger, such as counsel, an accountant, a supplier or a partner, " +
			"whom a question asks, in ask, or whose word an entry records, in from. It gives them a new id, and stages .ledger.toml; " +
			"it commits nothing. It refuses a name a contact goes by already.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			c, err := people.AddContact(cmd.Context(), p, deps.Git, args[0], deps.NewContact)
			if err != nil {
				return err
			}
			out := &lines{w: deps.Out}
			out.say("added %s to the contacts in %s, as %s, and staged it", c.Name, settings.PeopleFile, c.ID)
			out.say("next: commit %s", settings.PeopleFile)
			return out.err
		},
	})
	return cmd
}

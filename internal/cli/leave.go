package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

func newLeaveCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "leave NAME",
		Short: "Mark one of the people as having left the project, taking their access to an encrypted record",
		Long: "Mark one of the people as having left the project, NAME being their name or id: their line in .ledger/people.toml keeps its id and name, " +
			"and gains left = and today's date, so every entry naming them still prints their name, as \"Dana (left)\". " +
			"Where the record is encrypted, it first takes away their access file, .ledger/access/ID, or their request, .ledger/access/ID.request, " +
			"adds a new project key to the ring and locks the ring again for every access file left, so they read nothing recorded after. " +
			"It stages what it writes, and commits nothing. " +
			"It refuses Claude, a contact, a name no one goes by, someone who has left already, and the person at the keyboard, whom someone else marks; " +
			"where the record is encrypted, it refuses as ledger access remove does, where the record is locked on this machine, and where theirs is the last access file.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			in := people.Leave{Name: args[0]}
			if p.Settings.Encrypt {
				held, err := readKeys(deps)
				if err != nil {
					return err
				}
				in.Held = held.Identities()
			}
			gone, err := deps.Leaver.Leave(cmd.Context(), p, in)
			if err != nil {
				return err
			}
			return writeLeft(deps.Out, gone, p.Rules().People)
		},
	}
}

// writeLeft says what leaving did, naming each person by their name in
// people, and what is left to commit: the people file, and, where the
// record is encrypted, as a project key made says, the access taken away.
func writeLeft(w io.Writer, gone people.Gone, people record.People) error {
	out := &lines{w: w, people: people}
	who, encrypted := gone.Person, gone.Access.Key != ""
	out.say("marked %s as having left, on %s, in %s, and staged it", who.Name, who.Left, settings.PeopleFile)
	staged := []string{settings.PeopleFile}
	if encrypted {
		sayRelocked(out, gone.Access)
		staged = append(staged, access.Dir+"/")
	}
	out.say("next: commit %s, and push", record.AndList(staged))
	if encrypted {
		saySealing(out, gone.Access)
	}
	return out.err
}

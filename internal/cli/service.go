package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// newServiceCommand is service, opening the project by deps for each of
// its commands, which write the people file and the access files, so
// refuse a record at an older format, as access does.
func newServiceCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Add and remove services: holders of access that aren't people, such as a check on GitHub",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newServiceAddCommand(deps), newServiceRemoveCommand(deps))
	return cmd
}

func newServiceAddCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "add NAME KEY",
		Short: "List a service, named NAME, and give its public key access to the encrypted record",
		Long: "List a service in .ledger/people.toml: something that isn't a person, such as a check on GitHub, which holds a key of its own. " +
			"It gives the service a new id, locks the record's ring of project keys for KEY, an age post-quantum public key as ledger key new prints it, " +
			"in the service's access file, .ledger/access/ID, and stages both; it commits nothing. " +
			"Where a service removed goes by NAME, it brings that one back, its id kept and its removed mark taken off. " +
			"The service opens the record with its private key in LEDGER_KEY. A service is never the person at the keyboard, never joins, and is named in no entry. " +
			"It refuses where the record isn't encrypted, as a service is there only to hold access, or is locked on this machine; " +
			"a name nothing can go by, or one a service still listed, a contact or one of the people goes by already; and a KEY that isn't an age post-quantum public key.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			held, err := readKeys(deps)
			if err != nil {
				return err
			}
			added, err := deps.ServiceAdder.Add(cmd.Context(), p, people.AddService{Name: args[0], Key: args[1], Held: held.Identities()})
			if err != nil {
				return err
			}
			return writeServiceAdded(deps.Out, added)
		},
	}
}

// writeServiceAdded says what adding a service did, and what is left to
// commit.
func writeServiceAdded(w io.Writer, added people.ServiceChanged) error {
	out := &lines{w: w}
	staged := sayServiceAdded(out, added)
	out.say("next: commit %s, and push", record.AndList(staged))
	out.say("the service opens the record with its private key in LEDGER_KEY, kept wherever it keeps its secrets")
	return out.err
}

// sayServiceAdded says what adding a service did, and gives the files it
// staged.
func sayServiceAdded(out *lines, added people.ServiceChanged) []string {
	s, file := added.Service, access.Path(record.Holder(added.Service.ID))
	if added.Back {
		out.say("brought %s back among the services in %s, as %s, and staged it", s.Name, settings.PeopleFile, s.ID)
	} else {
		out.say("listed %s among the services in %s, as %s, and staged it", s.Name, settings.PeopleFile, s.ID)
	}
	out.say("locked the ring for %s, in %s, and staged it", s.Name, file)
	return []string{settings.PeopleFile, file}
}

func newServiceRemoveCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Take a service out: its access, a new project key, and its line in the people file marked removed",
		Long: "Take a service out of the project, NAME being its name or id: remove its access file, .ledger/access/ID, " +
			"and where the record is encrypted, add a new project key to the ring and lock the ring again for every access file left, " +
			"so its key opens nothing recorded after; then mark its line in .ledger/people.toml removed = YYYY-MM-DD, today. " +
			"The line stays, as a person's does once they leave, and ledger service add NAME KEY brings it back. " +
			"It stages what it writes, and commits nothing. " +
			"It refuses a name or id no service has, one of the people, a contact and Claude, and a service removed already; " +
			"where the record is encrypted, it refuses where the record is locked on this machine, and where no person's access file would be left.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			in := people.RemoveService{Name: args[0]}
			if p.Settings.Encrypt {
				held, err := readKeys(deps)
				if err != nil {
					return err
				}
				in.Held = held.Identities()
			}
			removed, err := deps.ServiceRemover.Remove(cmd.Context(), p, in)
			if err != nil {
				return err
			}
			return writeServiceRemoved(deps.Out, removed, p.Rules().People)
		},
	}
}

// writeServiceRemoved says what removing a service did, naming each holder
// by its name in people, and what is left to commit: the people file, and
// the access taken away, where it took any.
func writeServiceRemoved(w io.Writer, removed people.ServiceChanged, people record.People) error {
	out := &lines{w: w, people: people}
	staged := sayServiceRemoved(out, removed)
	out.say("next: commit %s, and push", record.AndList(staged))
	saySealing(out, removed.Access)
	return out.err
}

// sayServiceRemoved says what removing a service did, and gives the files
// and folders it staged.
func sayServiceRemoved(out *lines, removed people.ServiceChanged) []string {
	staged := []string{settings.PeopleFile}
	if removed.Access.Any() {
		sayChanged(out, removed.Access)
		staged = append(staged, access.Dir+"/")
	}
	out.say("marked %s as removed, on %s, in %s, and staged it", removed.Service.Name, removed.Service.Left, settings.PeopleFile)
	return staged
}

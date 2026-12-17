package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

func newEncryptCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "encrypt",
		Short: "Keep the record encrypted in git, each line on its own, and plain on disk",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newEncryptOnCommand(deps), newEncryptOffCommand(deps))
	return cmd
}

func newEncryptOnCommand(deps Deps) *cobra.Command {
	var key string
	cmd := &cobra.Command{
		Use:   "on [--key NAME]",
		Short: "Turn encryption on: the record is kept encrypted in git, and plain on disk",
		Long: "Turn encryption on for the record: make its project key, lock it for your key in .ledger/access/ID, ID being yours as one of the people, add " +
			"lines to .ledger/.gitattributes, beside those there, that send every file in .ledger/ through Ledger's filter, and set encrypt = true in " +
			".ledger.toml. It puts Ledger's filter in the global git config where it isn't there, then stages what git tracks " +
			"of .ledger/ again, encrypted, and .ledger.toml. It commits nothing. It locks the project key for the key --key names in your keys " +
			"folder, or the only one there, and for the public key of each access file kept when encryption was last turned " +
			"off, never a request's. It refuses where encryption is on already, where the keys folder holds no key, or several and --key names " +
			"none, where turning encryption off isn't committed yet, where a file git tracks under .ledger/ is gone from disk, " +
			"where your access file kept is for another key, or your request is kept, and where this machine's person isn't one of the people. " +
			"Where " + github.WorkflowPath + " is one ledger github on wrote, and no service " + github.ServiceName + " is listed, it says to run ledger github on again, to give the check a key.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if err := p.Writable(); err != nil {
				return err
			}
			who, _, err := p.Keyboard(cmd.Context(), deps.Git)
			if err != nil {
				return err
			}
			if err := p.Rules().People.Joined(who); err != nil {
				return err
			}
			held, err := readKeys(deps)
			if err != nil {
				return err
			}
			done, err := deps.Enabler.Enable(cmd.Context(), p, encryption.On{Held: held.Keys, Key: key, Person: who})
			if err != nil {
				return err
			}
			if err := writeEncryptOn(deps.Out, done, p.Rules().People); err != nil {
				return err
			}
			return sayKeyless(deps.Out, p)
		},
	}
	cmd.Flags().StringVar(&key, "key", "", "the key in your keys folder to lock the project key for; the only one there if not given")
	return cmd
}

// writeEncryptOn says what turning encryption on did, and that the commit
// is left to make, naming an access file of one of the people by their
// current name in people.
func writeEncryptOn(w io.Writer, done encryption.Enabled, people record.People) error {
	out := &lines{w: w, people: people}
	out.say("made the project key %s, locked for your key %s", done.Key, done.For)
	if len(done.Kept) > 0 {
		out.say("locked it too for each key kept since encryption was last on: %s", out.holders(done.Kept))
	}
	out.say("wrote %s", strings.Join(done.Wrote, ", "))
	if done.Machine {
		out.say("%s", machineSetUp)
	}
	out.say("staged what git tracks of %s/ again, encrypted, and %s", record.Dir, settings.File)
	out.say("next: commit %s and %s/, which git stores encrypted, and keeps plain on disk", settings.File, record.Dir)
	return out.err
}

// sayKeyless says to run ledger github on again where p's check on GitHub,
// set up while the record was plain, has no key.
func sayKeyless(w io.Writer, p project.Project) error {
	keyless, err := github.Keyless(p)
	if err != nil || !keyless {
		return err
	}
	out := &lines{w: w}
	out.say("then run ledger github on again, to give the check on GitHub a key of its own: set up while the record was plain, it reads no entries until it has one")
	return out.err
}

func newEncryptOffCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "off",
		Short: "Turn encryption off: the record is kept plain in git again",
		Long: "Turn encryption off for the record: take the filter's lines out of .ledger/.gitattributes, leaving every other, cut each access file in .ledger/access to " +
			"its public key, leave each request for access as it is, set encrypt = false in .ledger.toml, and stage .ledger/ again, plain, and .ledger.toml. It commits " +
			"nothing. The record's history keeps its ciphertext. ledger encrypt on locks a new project key for each access file's public key " +
			"kept, and never for a request, which only ledger access add NAME grants. It refuses where encryption is off already, where a file in .ledger/ still holds lines a checkout left " +
			"sealed, as where the record is locked on this machine, so ciphertext is never stored as plain text, where a " +
			"merge left a file of the record unmerged, and where a file git tracks under .ledger/ is gone from disk.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			done, err := deps.Disabler.Disable(cmd.Context(), p, keyring(deps, p))
			sayCheckedOut(deps.Err, done.CheckedOut)
			if err != nil {
				return err
			}
			return writeEncryptOff(deps.Out, done, p.Rules().People)
		},
	}
}

// writeEncryptOff says what turning encryption off did, and that the commit
// is left to make, naming an access file of one of the people by their
// current name in people.
func writeEncryptOff(w io.Writer, done encryption.Disabled, people record.People) error {
	out := &lines{w: w, people: people}
	out.say("took Ledger's filter out of %s, so git stores %s/ as it is on disk", attributes.File, record.Dir)
	if len(done.Cut) > 0 {
		out.say("cut each access file to its public key, kept for when encryption is turned on again: %s", out.holders(done.Cut))
	}
	out.say("set encrypt = false in %s", settings.File)
	out.say("staged %s/ again, plain, and %s", record.Dir, settings.File)
	out.say("next: commit %s and %s/; the record's history keeps its ciphertext", settings.File, record.Dir)
	return out.err
}

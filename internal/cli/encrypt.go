package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

func newEncryptCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "encrypt",
		Short: "Keep the record encrypted in git, each line on its own, and plain on disk",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newEncryptOnCommand(deps))
	return cmd
}

func newEncryptOnCommand(deps Deps) *cobra.Command {
	var key string
	cmd := &cobra.Command{
		Use:   "on [--key NAME]",
		Short: "Turn encryption on: the record is kept encrypted in git, and plain on disk",
		Long: "Turn encryption on for the record: make its project key, lock it for your key in .ledger/access/NAME, write " +
			".ledger/.gitattributes, which sends every file in .ledger/ through Ledger's filter, and set encrypt = true in " +
			".ledger.toml. It puts Ledger's filter in the global git config where it isn't there, then stages what git tracks " +
			"of .ledger/ again, encrypted. It commits nothing. It locks the project key for the key --key names in your keys " +
			"folder, or the only one there. It refuses where the record is at an older format, until ledger migrate moves " +
			"it on, where encryption is on already, where the keys folder holds no key, or several and --key names none.",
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
			done, err := deps.Enabler.Enable(cmd.Context(), p, encryption.On{Held: held.Keys, Key: key})
			if err != nil {
				return err
			}
			return writeEncryptOn(deps.Out, done)
		},
	}
	cmd.Flags().StringVar(&key, "key", "", "the key in your keys folder to lock the project key for; the only one there if not given")
	return cmd
}

// writeEncryptOn says what turning encryption on did, and that the commit
// is left to make.
func writeEncryptOn(w io.Writer, done encryption.Enabled) error {
	out := &lines{w: w}
	out.say("made the project key %s, locked for your key %s", done.Key, done.For)
	out.say("wrote %s", strings.Join(done.Wrote, ", "))
	if done.Machine {
		out.say("%s", machineSetUp)
	}
	out.say("staged what git tracks of %s/ again, encrypted", record.Dir)
	out.say("next: commit %s and %s/, which git stores encrypted, and keeps plain on disk", settings.File, record.Dir)
	return out.err
}

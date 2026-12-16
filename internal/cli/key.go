package cli

import (
	"errors"
	"path/filepath"

	"filippo.io/age"
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/unlock"
)

// givenKeyName is what a key given beside the keys folder goes by.
const givenKeyName = "LEDGER_KEY"

func newKeyCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "key",
		Short: "Make and list your keys, which open the encrypted records you're given access to",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newKeyNewCommand(deps), newKeyListCommand(deps))
	return cmd
}

func newKeyNewCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "new NAME",
		Short: "Make a key in your keys folder, and print its public key to give out",
		Long: "Make a key named NAME in your keys folder, $XDG_CONFIG_HOME/ledger/keys or ~/.config/ledger/keys, readable by you " +
			"alone, and print its public key, which you give to whoever gives you access to a record. One key opens every " +
			"record you're given access to. It sets this machine up too, putting Ledger's filter in the global git config, " +
			"run by the ledger on the PATH, where it isn't there already; it refuses, making no key, where the ledger first " +
			"on the PATH isn't this one.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			changed, err := deps.Machine.SetUp(cmd.Context())
			if err != nil {
				return err
			}
			k, err := deps.Keys.New(args[0])
			if err != nil {
				return err
			}
			out := &lines{w: deps.Out}
			sayKeyMade(out, filepath.Join(string(deps.Keys), k.Name()), k)
			if changed {
				out.say("%s", machineSetUp)
			}
			return out.err
		},
	}
}

// sayKeyMade says where the key was made, its public key on a line of its
// own, to copy whole, and where to keep the key itself.
func sayKeyMade(out *lines, at string, k keys.Key) {
	out.say("made the key %s, at %s", k.Name(), at)
	out.say("its public key, to give to whoever gives you access to a record:")
	out.say("%s", k.Recipient())
	out.say("keep a copy of the key itself somewhere safe: a password manager is a good place for it")
}

// machineSetUp is what a command says where it put Ledger's filter in the
// global git config.
const machineSetUp = "set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain"

func newKeyListCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List your keys: each one's name and public key",
		Long: "List each key in your keys folder, by name, with its public key, then the key LEDGER_KEY gives, where it is set, " +
			"as LEDGER_KEY. A file in the folder that holds no key Ledger can use is named on stderr, with why.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			held, err := readKeys(deps)
			if err != nil {
				return err
			}
			if len(held.Keys) == 0 {
				sayNotice(deps.Err, "there's no key in the keys folder, "+string(deps.Keys)+": make one with ledger key new NAME")
			}
			if asJSON {
				return writeJSON(deps.Out, keyListResult(held.Keys))
			}
			out := &lines{w: deps.Out}
			for _, k := range held.Keys {
				out.say("%s %s", keyName(k), k.Recipient())
			}
			return out.err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each key's name and public key as JSON")
	return cmd
}

// KeyListResult is what ledger key list --json shows: the keys, in the
// order the plain list gives them.
type KeyListResult struct {
	Keys []KeyResult `json:"keys"`
}

// KeyResult is a key: its name, LEDGER_KEY for the key LEDGER_KEY gives,
// and its public key.
type KeyResult struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key"`
}

// keyListResult maps the machine's keys into what key list --json shows.
func keyListResult(held []keys.Key) KeyListResult {
	out := make([]KeyResult, len(held))
	for i, k := range held {
		out[i] = KeyResult{Name: keyName(k), PublicKey: k.Recipient()}
	}
	return KeyListResult{Keys: out}
}

// keyName is the name a key goes by: its file's, or LEDGER_KEY for the key
// given beside the folder.
func keyName(k keys.Key) string {
	if k.Name() == "" {
		return givenKeyName
	}
	return k.Name()
}

// keyring is the keyring a process opens p's record with, finding keys in
// the repository's cache, then its access files, with the machine's keys.
// It reads the keys, saying which files in the keys folder it skipped, and
// asks git, only when a line it opens needs them; what it carries on past
// it says on stderr.
func keyring(deps Deps, p project.Project) *unlock.Keyring {
	finder := unlock.Finder{
		Repo:  p.Git(deps.Git),
		Cache: unlock.CacheIn(p.GitDir()),
		Keys: func() ([]age.Identity, error) {
			held, err := readKeys(deps)
			return held.Identities(), err
		},
		Warn: func(err error) { showText(deps.Err, err) },
	}
	return finder.Keyring()
}

// readKeys reads the machine's keys, the keys folder's and the one
// LEDGER_KEY gives, saying on stderr which files in the folder it skipped,
// and why.
func readKeys(deps Deps) (keys.Held, error) {
	held, err := deps.Keys.Read(deps.LedgerKey)
	if given, ok := errors.AsType[*keys.GivenError](err); ok {
		return keys.Held{}, &givenKeyError{given: given}
	}
	if err != nil {
		return keys.Held{}, err
	}
	for _, s := range held.Skipped {
		sayNotice(deps.Err, "skipped "+s.Name+" in the keys folder, "+string(deps.Keys)+": "+s.Err.Error())
	}
	return held, nil
}

// givenKeyError is a key LEDGER_KEY gives that isn't one.
type givenKeyError struct {
	given *keys.GivenError
}

func (e *givenKeyError) Error() string {
	return givenKeyName + " isn't a key Ledger can use: " + e.given.Why.Error()
}

func (e *givenKeyError) Unwrap() error { return e.given }

// Fix is how to give a key.
func (*givenKeyError) Fix() string {
	return "set " + givenKeyName + " to the whole of a key file ledger key new made, or unset it"
}

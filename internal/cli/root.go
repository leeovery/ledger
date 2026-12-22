// Package cli is Ledger's command line: each command parses its arguments,
// calls one operation on the record, and writes what it found.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/guidance"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

// Deps is what the commands need, built once by run.
type Deps struct {
	// Version is what --version prints: the release's, stamped in by its
	// build.
	Version string
	// Open finds the project the working folder is in, refusing where it
	// isn't set up; each command but init opens it first, but a check of the
	// index or a commit, which locates it.
	Open func(ctx context.Context) (project.Project, error)
	// Locate finds the checkout the working folder is in, reading no
	// settings: a check of the index or a commit reads them from there.
	Locate func(ctx context.Context) (project.Project, error)
	Now    func() time.Time
	// NewID draws an id for a new entry of the kind with a prefix:
	// record.RandomID.
	NewID func(record.Prefix) record.ID
	Out   io.Writer // data: what a pipe or a script reads
	// Err is for notices: what the person reads beside the data, which a
	// pipe never takes.
	Err io.Writer
	// LastErr is Err for the line said once a command is done: a write to
	// it fails where Err is a closed pipe, rather than end the process.
	LastErr io.Writer
	// ReadFile reads a file a command line names, from the working folder.
	ReadFile    func(name string) ([]byte, error)
	Checker     check.Checker
	Initialiser setup.Initialiser
	Guard       claudehooks.Guard
	// Conversation is the Claude Code conversation the command runs in, if
	// any, which ledger agent marks as having read the guidance.
	Conversation guidance.Conversation
	// Git runs git, for a command that asks it something no operation owns.
	Git      git.Runner
	Migrator migrate.Migrator
	// Keys is the keys folder, where the person's private keys are.
	Keys keys.Folder
	// LedgerKey is one more key, given beside the keys folder, as LEDGER_KEY
	// gives one to a cloud session.
	LedgerKey keys.Given
	// Machine puts Ledger's filter in the global git config.
	Machine  setup.Machine
	Enabler  encryption.Enabler
	Disabler encryption.Disabler
	Access   encryption.Access
	// Reopener checks out again what a checkout left sealed, once a key
	// here opens it.
	Reopener encryption.Reopener
	// Joiner joins the machine's person to a project.
	Joiner people.Joiner
	// Leaver marks one of a project's people as having left it.
	Leaver people.Leaver
	// NewContact draws a new contact's id: record.RandomContact.
	NewContact func() record.Contact
	// ServiceAdder lists a service and gives it access; ServiceRemover
	// takes one out.
	ServiceAdder   people.ServiceAdder
	ServiceRemover people.ServiceRemover
	// GitHubOn sets up the check on GitHub, at this Ledger's version;
	// GitHubOff takes it away.
	GitHubOn  github.Enabler
	GitHubOff github.Disabler
	// Repinner keeps the workflow of the check on GitHub installing this
	// Ledger, once ledger migrate moves the record on.
	Repinner github.Repinner
}

// NewRootCommand builds the command tree.
func NewRootCommand(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:     "ledger",
		Short:   "Keep a project's design record: its decisions, questions, findings and experiments",
		Version: deps.Version,
		// Execute's one renderer prints every error, so cobra prints none, and
		// no usage, which would bury the error under it.
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	}
	mended := openMendingFilter(deps.Open, deps.Machine, deps.Err)
	deps.Open = openReopening(mended, deps)
	// encrypt off checks out again what a checkout left sealed itself, and
	// refuses what it can't, so it opens with the filter mended alone.
	encrypting := deps
	encrypting.Open = openWritable(mended, deps)
	// A command that reads or writes the record refuses one at an older
	// format, unless a reader finds it locked here, as the summary and
	// migrate say for themselves (D6ujs8). A writer of the log refuses it
	// under the log's lock; the encrypt, access, join, contact, leave and service commands
	// write the settings, the people and the access files, so refuse it as
	// they open the project, as does github, as does access list, which reads the access
	// files by their people. A check says itself where the record waits on
	// its migration, or is locked, from what it reads: only the other
	// readers open the record as far as the keys here do.
	writes := deps
	writes.Open = openWritable(deps.Open, deps)
	reads := deps
	reads.Open = openReading(deps.Open, deps)
	root.AddCommand(newAddCommand(deps), newShowCommand(reads))
	root.AddCommand(newOverviewCommand(reads))
	root.AddCommand(newAreaCommand(reads))
	root.AddCommand(newListCommand(reads))
	root.AddCommand(newAffectedCommand(reads))
	root.AddCommand(newSearchCommand(reads))
	root.AddCommand(newCheckCommand(deps))
	root.AddCommand(newRefsCommand(reads))
	root.AddCommand(newSetupCommand(deps))
	root.AddCommand(newInitCommand(deps))
	root.AddCommand(newMigrateCommand(deps))
	root.AddCommand(newAgentCommand(deps, reads))
	root.AddCommand(newHookCommand(deps))
	root.AddCommand(newKeyCommand(deps), newEncryptCommand(encrypting), newAccessCommand(writes), newFilterCommand(deps))
	root.AddCommand(newJoinCommand(writes), newContactCommand(writes), newLeaveCommand(writes), newServiceCommand(writes), newGitHubCommand(writes))
	return root
}

// openMendingFilter is open, which, in a project whose record is encrypted,
// sets those of Ledger's filter's settings the global git config lacks,
// saying so on w, a line (D100, D101). Where it can't, as where the config
// can't be read, it says why on w and goes on: the command needs no
// filter, and git refuses to store the record without one.
func openMendingFilter(open func(ctx context.Context) (project.Project, error), m setup.Machine, w io.Writer) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil || !p.Settings.Encrypt {
			return p, err
		}
		mended, err := m.Mend(ctx)
		switch {
		case err != nil:
			showText(w, fmt.Errorf("this record is encrypted: %w", err))
		case mended:
			sayNotice(w, machineSetUp)
		}
		return p, nil
	}
}

// openReopening is open, which, in a project whose record is encrypted,
// checks out again each file of the record a checkout left sealed that a
// key here now opens, saying so on deps.Err, a line, and names there each
// it left as it is, as it holds edits of the person's own, and each the
// filter left sealed (D100). Where another command is doing so, it leaves
// it to that one; where it can't, it says why on deps.Err and goes on: the
// command reads what it can.
func openReopening(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil || !p.Settings.Encrypt {
			return p, err
		}
		done, err := deps.Reopener.Reopen(ctx, p, keyring(deps, p))
		switch {
		case errors.Is(err, encryption.ErrBusy):
			return p, nil
		case err != nil:
			showText(deps.Err, fmt.Errorf("lines a checkout left sealed stay sealed: %w", err))
			return p, nil
		}
		sayCheckedOut(deps.Err, done.CheckedOut)
		if len(done.StillSealed) > 0 {
			showText(deps.Err, &encryption.StillSealedError{Paths: done.StillSealed})
		}
		if len(done.Edited) > 0 {
			showText(deps.Err, &encryption.EditedError{Paths: done.Edited})
		}
		return p, nil
	}
}

// sayCheckedOut says on w, a line, which files of the record were checked
// out again, plain, where any were.
func sayCheckedOut(w io.Writer, paths []string) {
	if len(paths) > 0 {
		sayNotice(w, "checked out again, plain, as a key here now opens what a checkout left sealed: "+strings.Join(paths, ", "))
	}
}

// sayNotice writes notice on w, a line, where there is one.
func sayNotice(w io.Writer, notice string) {
	if notice != "" {
		_, _ = fmt.Fprintf(w, "ledger: %s\n", notice) // a failed notice leaves what the command reads unharmed
	}
}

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
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/renumber"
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
	Out    io.Writer // data: what a pipe or a script reads
	// Err is for notices: what the person reads beside the data, which a
	// pipe never takes.
	Err io.Writer
	// ReadFile reads a file a command line names, from the working folder.
	ReadFile    func(name string) ([]byte, error)
	Checker     check.Checker
	Renumberer  renumber.Renumberer
	Initialiser setup.Initialiser
	Guard       claudehooks.Guard
	// Git runs git, for a command that asks it something no operation owns.
	Git git.Runner
	// GitLFS runs Git LFS's commands that git's hooks hand on, such as git
	// lfs pre-push, with their output the person's.
	GitLFS   GitLFS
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
}

// GitLFS runs Git LFS's commands: a run of git attached to the person's
// streams, giving the code it exited with.
type GitLFS interface {
	RunAttached(ctx context.Context, cmd git.Attached) (int, error)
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
	encrypting.Open = openWritable(mended)
	// A writer refuses a record at an older format, and the summary and
	// migrate say the format themselves: only readers give the notice. A
	// writer of the log refuses it under the log's lock; the encrypt and
	// access commands write the settings and access files, so refuse it as
	// they open the project.
	writes := deps
	writes.Open = openWritable(deps.Open)
	noticing := deps
	noticing.Open = openNoticingOlder(deps.Open, deps.Err)
	// A check says itself where the record is locked, from what it reads out
	// of git, and access list reads only the access files: only the other
	// readers open the record as far as the keys here do.
	reads := noticing
	reads.Open = openReading(noticing.Open, deps)
	root.AddCommand(newAddCommand(deps), newShowCommand(reads))
	root.AddCommand(newOverviewCommand(reads))
	root.AddCommand(newAreaCommand(reads))
	root.AddCommand(newListCommand(reads))
	root.AddCommand(newAffectedCommand(reads))
	root.AddCommand(newSearchCommand(reads))
	root.AddCommand(newCheckCommand(noticing))
	root.AddCommand(newRefsCommand(reads))
	root.AddCommand(newRenumberCommand(deps))
	root.AddCommand(newSetupCommand(deps))
	root.AddCommand(newInitCommand(deps))
	root.AddCommand(newMigrateCommand(deps))
	root.AddCommand(newAgentCommand(deps, reads))
	root.AddCommand(newHookCommand(deps))
	root.AddCommand(newKeyCommand(deps), newEncryptCommand(encrypting), newAccessCommand(writes, noticing), newFilterCommand(deps))
	return root
}

// openNoticingOlder is open for a command that reads the record: where the
// record is at an older format than this Ledger writes, it says so on w, a
// line, and to migrate now, then goes on, so a session heals at its next
// command whichever it is.
func openNoticingOlder(open func(ctx context.Context) (project.Project, error), w io.Writer) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil {
			return p, err
		}
		sayNotice(w, p.OlderNotice())
		return p, nil
	}
}

// openWritable is open for a command that writes the record: where the
// record is at an older format than this Ledger writes, it refuses it,
// naming ledger migrate, as a writer of the log does.
func openWritable(open func(ctx context.Context) (project.Project, error)) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err == nil {
			err = p.Writable()
		}
		if err != nil {
			return project.Project{}, err
		}
		return p, nil
	}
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

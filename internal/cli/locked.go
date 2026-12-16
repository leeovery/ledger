package cli

import (
	"context"
	"fmt"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
)

// openReading is open for a command that reads the record: where the record
// is locked on this machine, it says so on deps.Err, a line naming where,
// and goes on with what the machine can read, the log read as far as its
// keys open it (D104). Where the machine's keys can't be read, it reads as
// a machine with none, as reopening the record said why, or the command
// reopening it does.
func openReading(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil || !p.Settings.Encrypt {
			return p, err
		}
		var opener project.Opener = keyring(deps, p)
		lock, err := p.LockOnDisk(ctx, opener)
		if err != nil {
			opener = project.NoKeys
			if lock, err = p.LockOnDisk(ctx, opener); err != nil {
				return project.Project{}, err
			}
		}
		if lock.Locked() {
			sayNotice(deps.Err, project.LockedHere+", so only what it can read is shown: "+lock.Where())
		}
		return p.WithKeys(opener), nil
	}
}

// checkedLocked is what a check says of a record locked on this machine.
func checkedLocked(lock project.Lock) string {
	return project.LockedHere + ", so its content wasn't checked: " + lock.Where()
}

// lockedError is a command that writes the record refused, as the record is
// locked on this machine (D104).
type lockedError struct {
	command string // the command refused, as ledger add names add
	lock    project.Lock
}

func (e *lockedError) Error() string {
	return fmt.Sprintf("%s, so ledger %s can't write it: %s", project.LockedHere, e.command, e.lock.Where())
}

// Fix is how the machine gets a key that opens the record.
func (*lockedError) Fix() string { return access.GetAccess }

// ensureUnlocked refuses command, which writes p's record, where the record
// is locked on this machine.
func ensureUnlocked(ctx context.Context, deps Deps, p project.Project, command string) error {
	lock, err := p.LockOnDisk(ctx, keyring(deps, p))
	if err != nil {
		return err
	}
	if lock.Locked() {
		return &lockedError{command: command, lock: lock}
	}
	return nil
}

// writeLocked says, in the summary, that the record is locked on this
// machine, and where, then how access comes, naming the keys folder.
func writeLocked(out *lines, lock project.Lock, folder keys.Folder) {
	out.say("%s, so what follows is only what it can read: %s", project.LockedHere, lock.Where())
	out.say("fix: ask someone who can read the record to give your key access; your keys are in %s, "+
		"where ledger key new makes one, and ledger key list prints its public key", folder)
}

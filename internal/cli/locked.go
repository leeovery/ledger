package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// openReading is open for a command that reads the record: where the record
// is at an older format, it refuses it, naming ledger migrate, unless it is
// locked on this machine; where it is locked here, it says so on deps.Err,
// a line naming where, after the older format, and goes on with what the
// machine can read, the log read as far as its keys open it (D104, D6ujs8).
func openReading(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, opener, lock, err := readable(ctx, open, deps)
		if err != nil {
			return project.Project{}, err
		}
		if lock.Locked() {
			sayNotice(deps.Err, project.LockedHere+", so only what it can read is shown: "+lock.Where())
		}
		if opener != nil {
			p = p.WithKeys(opener)
		}
		return p, nil
	}
}

// openReadable is open for a command that reads only the record's plain
// files, as access list reads the access files: it refuses a record at an
// older format, unless it is locked on this machine, as openReading does,
// and says nothing of the lock.
func openReadable(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, _, _, err := readable(ctx, open, deps)
		return p, err
	}
}

// readable is the project open finds, the keys that open its record here,
// and where it is locked on this machine, as lockHere finds them; refusing
// a record at an older format, but one locked here, which can't be
// migrated here and is read as far as it opens, saying on deps.Err, a line,
// that it is older.
func readable(ctx context.Context, open func(ctx context.Context) (project.Project, error), deps Deps) (project.Project, project.Opener, project.Lock, error) {
	p, err := open(ctx)
	if err != nil {
		return project.Project{}, nil, project.Lock{}, err
	}
	opener, lock, err := lockHere(ctx, deps, p)
	if err == nil {
		err = p.Readable(lock)
	}
	if err != nil {
		return project.Project{}, nil, project.Lock{}, err
	}
	sayNotice(deps.Err, p.OlderNotice())
	return p, opener, lock, nil
}

// lockHere is where p's record is locked on this machine, and the keys that
// open it here: none for a record kept plain. Where the machine's keys
// can't be read, it reads as a machine with none, as reopening the record
// said why, or the command reopening it does.
func lockHere(ctx context.Context, deps Deps, p project.Project) (project.Opener, project.Lock, error) {
	if !p.Settings.Encrypt {
		return nil, project.Lock{}, nil
	}
	var opener project.Opener = keyring(deps, p)
	lock, err := p.LockOnDisk(ctx, opener)
	if err != nil {
		opener = project.NoKeys
		if lock, err = p.LockOnDisk(ctx, opener); err != nil {
			return nil, project.Lock{}, err
		}
	}
	return opener, lock, nil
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

// myAccess is where the access file or request of the person at the
// keyboard stands, as the summary of a record locked on this machine reads
// it: how it stands, and the file, where they have one.
type myAccess struct {
	stands  accessStanding
	file    string // from the repository's root
	request bool   // whether the file is their request
}

// accessStanding is how the access of the person at the keyboard stands.
type accessStanding int

const (
	accessUnread    accessStanding = iota // none read, or their access file is for a key here
	accessNone                            // they have neither an access file nor a request
	accessAsking                          // their request is for a key here
	accessElsewhere                       // their access file or request is for a key on another machine
)

// readMyAccess is where me's access file or request stands in p's record,
// as asking for access finds it with the keys held here, so the summary
// and join judge it alike. What can't be read is unread, leaving how
// access comes in general.
func readMyAccess(deps Deps, p project.Project, me keyboard) myAccess {
	if !me.known {
		return myAccess{}
	}
	held, err := readKeys(deps)
	if err != nil {
		return myAccess{}
	}
	asking, err := deps.Access.Asking(p, held, record.Named[record.Person]{ID: me.id, Name: me.name()})
	if elsewhere, ok := errors.AsType[*encryption.KeyElsewhereError](err); ok {
		return myAccess{stands: accessElsewhere, file: elsewhere.Path, request: elsewhere.Request}
	}
	switch {
	case err != nil:
		return myAccess{}
	case asking == encryption.RequestedNeeded:
		return myAccess{stands: accessNone}
	case asking == encryption.RequestedAlready:
		return myAccess{stands: accessAsking, file: access.RequestPath(me.id), request: true}
	}
	return myAccess{}
}

// writeLocked says, in the summary, that the record is locked on this
// machine, and where, then how access comes for me, as mine stands, naming
// the keys folder: a person not yet one of the people joins, and so asks;
// one with neither an access file nor a request asks; one whose request
// waits is granted; and one whose file is for a key on another machine
// brings that key here, never making another (D101). Each command names me
// as people.Handle does.
func writeLocked(out *lines, lock project.Lock, folder keys.Folder, me keyboard, mine myAccess) {
	out.say("%s, so what follows is only what it can read: %s", project.LockedHere, lock.Where())
	switch {
	case !me.known:
		out.say("fix: joining asks for access too, with your key or one it makes, for someone with access to grant; your keys are in %s", folder)
	case mine.stands == accessNone:
		out.say("fix: ledger join --name %s asks for access, with your key or one it makes, for someone with access to grant; your keys are in %s", me.handle(), folder)
	case mine.stands == accessAsking:
		out.say("fix: your request, %s, waits on someone with access, who grants it with ledger access add %s; once you pull that, the record opens here", mine.file, me.handle())
	case mine.stands == accessElsewhere:
		out.say("fix: %s, your %s, is for a key on another machine: bring that key into your keys folder, %s; ledger key list on that machine names it", mine.file, mine.what(), folder)
	default:
		out.say("fix: %s; your keys are in %s", access.GetAccess, folder)
	}
}

// what words the file mine is: the person's request, or their access file.
func (m myAccess) what() string {
	if m.request {
		return "request"
	}
	return "access file"
}

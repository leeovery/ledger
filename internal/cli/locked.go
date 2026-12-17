package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// openReading is open for a command that reads the record: where the record
// is at an older format, it refuses it, naming ledger migrate, unless it is
// locked on this machine; where it is locked here, it says so on deps.Err,
// a line naming where, after a line saying its migration waits on someone
// with access where it is older, and goes on with what the machine can
// read, the log read as far as its keys open it (D104, D6ujs8). Where the
// log holds lines from before format 7, it refuses it as a check does.
func openReading(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil {
			return project.Project{}, err
		}
		opener, lock, err := lockHere(ctx, deps, p)
		if err == nil {
			err = p.Readable(lock)
		}
		if err != nil {
			return project.Project{}, err
		}
		if err := checker(deps, p).WorkingBeforeFormat7(ctx, p); err != nil {
			return project.Project{}, err
		}
		if lock.Locked() {
			sayNotice(deps.Err, project.OlderLockedNotice(p.Settings.Format, p.Writes()))
			sayNotice(deps.Err, project.LockedHere+", so only what it can read is shown: "+lock.Where())
		}
		if opener != nil {
			p = p.WithKeys(opener)
		}
		return p, nil
	}
}

// openWritable is open for a command that writes the record, or reads what
// only the format this Ledger writes names, as access list reads the access
// files by their people: where the record is at an older format, it refuses
// it, naming ledger migrate, as a writer of the log does, or, where the
// record is locked on this machine, which can't migrate it, saying its
// migration waits on someone with access.
func openWritable(open func(ctx context.Context) (project.Project, error), deps Deps) func(ctx context.Context) (project.Project, error) {
	return func(ctx context.Context) (project.Project, error) {
		p, err := open(ctx)
		if err != nil {
			return project.Project{}, err
		}
		lock, err := lockIfOlder(ctx, deps, p)
		if err == nil {
			err = p.WritableHere(lock)
		}
		if err != nil {
			return project.Project{}, err
		}
		return p, nil
	}
}

// lockIfOlder is where p's record is locked on this machine, asked only of
// a record at an older format, which waits on its migration unless it is:
// a record at the format this Ledger writes is read, or refused, as far as
// it opens, by what reads it.
func lockIfOlder(ctx context.Context, deps Deps, p project.Project) (project.Lock, error) {
	if !p.Older() {
		return project.Lock{}, nil
	}
	_, lock, err := lockHere(ctx, deps, p)
	return lock, err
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

// checkedLocked is what a check says of a record locked on this machine,
// as on a check run with no key: it read no entries, and judged only what
// stays plain.
func checkedLocked(lock project.Lock) string {
	return project.LockedHere + ", so the check read no entries, and judged only what stays plain: " +
		"the people file, the access files, the names of the record's files, plain lines, and access changed on both sides of a merge; " + lock.Where()
}

// lockedError is a command that writes the record refused, as the record is
// locked on this machine (D104). Its Fix is how the machine gets access.
type lockedError struct {
	command string // the command refused, as ledger add names add
	lock    project.Lock
	fix     string
}

func (e *lockedError) Error() string {
	return fmt.Sprintf("%s, so ledger %s can't write it: %s", project.LockedHere, e.command, e.lock.Where())
}

// Fix is how the machine gets access.
func (e *lockedError) Fix() string { return e.fix }

// ensureUnlocked refuses command, which writes p's record, where the record
// is locked on this machine: as the machine's person has left, where they
// have, as asking for access, the lock's fix, would only be refused
// (D3nyz2); as locked otherwise, with how access comes for them: where a
// key here opens their access, at the format this Ledger writes, its ring
// lacks the lock's key, as lacking says.
func ensureUnlocked(ctx context.Context, deps Deps, p project.Project, command string) error {
	lock, err := p.LockOnDisk(ctx, keyring(deps, p))
	if err != nil {
		return err
	}
	if !lock.Locked() {
		return nil
	}
	fix := p.AccessFix().Fix()
	// A machine's person git's config can't give leaves the lock's refusal
	// to stand, as it did before anyone could leave.
	if me, err := keyboardOf(ctx, deps, p); err == nil && me.known {
		if left, ok := errors.AsType[*record.LeftError](me.people.Joined(me.id)); ok {
			return left
		}
		if !p.Older() && readMyAccess(ctx, deps, p, me).stands == accessShort {
			fix = lacking(lock.Key)
		}
	}
	return &lockedError{command: command, lock: lock, fix: fix}
}

// lacking is how access comes where a key here opens the access of the
// person at the keyboard, and its ring lacks key, which the record is locked
// by: a key change on another branch crossed a change of their access, as
// when a grant is rebased onto a rotate. A rotate by someone whose ring
// holds it locks it for them (D3vqfn).
func lacking(key crypt.KeyID) string {
	return fmt.Sprintf("your access opens here, but lacks key %s, added on another branch: someone with access runs ledger access rotate, "+
		"which locks every key they hold for you; once you pull that, the record opens here", key)
}

// beforeTheirMigration is err, where it names someone who isn't one of the
// people or the contacts of p's record at an older format, as a reader
// opens only one locked here, fixed by its migration, which brings them,
// by id; err as it is otherwise.
func beforeTheirMigration(p project.Project, err error) error {
	if _, ok := errors.AsType[*record.UnknownNameError](err); ok && p.Older() {
		return peopleWaitError{err}
	}
	return err
}

// peopleWaitError is a name that isn't one of the people or the contacts
// of a record at an older format, locked on this machine: they come with
// its migration, which waits on someone with access.
type peopleWaitError struct{ error }

func (e peopleWaitError) Unwrap() error { return e.error }

// Fix is the migration that brings the people and the contacts.
func (peopleWaitError) Fix() string { return project.PeopleWait }

// olderLocked is what a check says first of a record locked on this
// machine, where the working tree's record is at an older format than p's
// Ledger writes: that its migration waits on someone with access; "" where
// the working tree's record isn't older, whatever the check read.
func olderLocked(p project.Project) string {
	return project.OlderLockedNotice(p.WorkingFormat(), p.Writes())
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
	accessUnread    accessStanding = iota // none read
	accessNone                            // they have neither an access file nor a request
	accessAsking                          // their request is for a key here
	accessElsewhere                       // their access file or request is for a key on another machine
	accessShort                           // their access file is for a key here, though the record is locked here
)

// readMyAccess is where me's access file or request stands in p's record,
// as asking for access finds it with the keys held here, so the summary
// and join judge it alike. What can't be read is unread, leaving how
// access comes in general.
func readMyAccess(ctx context.Context, deps Deps, p project.Project, me keyboard) myAccess {
	if !me.known {
		return myAccess{}
	}
	held, err := readKeys(deps)
	if err != nil {
		return myAccess{}
	}
	asking, err := deps.Access.Asking(ctx, p, held, record.Named[record.Person]{ID: me.id, Name: me.name()})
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
	case asking == encryption.RequestedHeld:
		return myAccess{stands: accessShort}
	}
	return myAccess{}
}

// writeLocked says, in the summary, that the record is locked on this
// machine, and where, as st says, then how access comes for st's person at
// the keyboard, as their access stands, naming the keys folder: a person
// not yet one of the people joins, and so asks; one with neither an access
// file nor a request asks; one whose request waits is granted; one whose
// file is for a key on another machine brings that key here, never making
// another (D101); and one whose access opens here, its ring short of the
// lock's key, has it locked for them by a rotate (D3vqfn). Each command
// names them as people.Handle does. A
// record at an older format gets access only once it is migrated, which the
// summary says after; and one who has left gets none, as the summary says
// before (D3nyz2).
func writeLocked(out *lines, st standingView, folder keys.Folder) {
	me, mine := st.me, st.mine
	out.say("%s, so the summary leaves out what the record holds until it opens here: %s", project.LockedHere, st.lock.Where())
	switch {
	case st.older, me.left():
	case !me.known:
		out.say("fix: joining asks for access too, with your key or one it makes, for someone with access to grant; %s", keysAt(folder))
	case mine.stands == accessNone:
		out.say("fix: ledger join --name %s asks for access, with your key or one it makes, for someone with access to grant; %s", me.handle(), keysAt(folder))
	case mine.stands == accessAsking:
		out.say("fix: your request, %s, waits on someone with access, who grants it with ledger access add %s; once you pull that, the record opens here", mine.file, me.handle())
	case mine.stands == accessElsewhere:
		out.say("fix: %s, your %s, is for a key on another machine: bring that key into %s; ledger key list on that machine names it", mine.file, mine.what(), bringInto(folder))
	case mine.stands == accessShort:
		out.say("fix: %s", lacking(st.lock.Key))
	default:
		out.say("fix: %s; %s", access.GetAccess, keysAt(folder))
	}
}

// keysAt words where folder, the keys folder, is, and, where it isn't made
// yet, how it is: by joining, which makes a key in it, or by hand, to bring
// a key in.
func keysAt(folder keys.Folder) string {
	if folder.Made() {
		return fmt.Sprintf("your keys are in %s", folder)
	}
	return fmt.Sprintf("your keys folder, %s, isn't made yet: joining makes it with a key, or make it with %s to bring one in", folder, makeFolder(folder))
}

// bringInto words folder, the keys folder a key is brought into, with how
// to make it first, where it isn't made yet.
func bringInto(folder keys.Folder) string {
	if folder.Made() {
		return fmt.Sprintf("your keys folder, %s", folder)
	}
	return fmt.Sprintf("your keys folder, %s, which you make first with %s", folder, makeFolder(folder))
}

// makeFolder is the command making folder, readable by its owner alone, as
// a key is secret.
func makeFolder(folder keys.Folder) string {
	return "mkdir -m 700 -p " + shellword.Quote(string(folder))
}

// what words the file mine is: the person's request, or their access file.
func (m myAccess) what() string {
	if m.request {
		return "request"
	}
	return "access file"
}

package encryption

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/unlock"
)

// Access gives, takes and changes the keys that open a project's encrypted
// record: its access files, each locking the project's ring for one public
// key (D101). Taking a key away, or changing the project key, adds a new
// project key to the ring and locks it again for each access file left;
// nothing is encrypted again (D102).
type Access struct {
	Git git.Runner
	Now func() time.Time
}

// Holder is one of a project's access files, one of the people's or a
// service's, or a request for access.
type Holder struct {
	Name      string        // the file's name in .ledger/access
	ID        record.Holder // whose it is
	Recipient string        // the public key it locks the ring for, or asks with
	// Request is whether it is a request for access, which locks no ring,
	// and which only a grant makes an access file.
	Request bool
}

// Changed is what a change of access did, staged and left to commit.
type Changed struct {
	// Key is the project key it added to the ring; "" where it added none.
	Key crypt.KeyID
	// Locked are the holders, people and services, whose access files it
	// locked the ring in.
	Locked []record.Holder
	// Removed is the holder whose access file, or the person whose request,
	// it removed; "" where none.
	Removed record.Holder
	// Answered is whether it removed the Removed person's request too,
	// answered, beside their access file.
	Answered bool
	// Declined is whether the one file of the Removed person's it removed
	// was their request, never granted.
	Declined bool
	// Granted is whether the one access file it locked was the person's
	// request, renamed.
	Granted bool
	// Merged is whether it rotated in a merge under way, reading both
	// sides' access from git (D3vqfn).
	Merged bool
	// Dropped are the access files and requests a rotate in a merge took
	// out, as the merge keeps none of them.
	Dropped []access.Entry
}

// Any reports whether c changed anything: a file removed, or a project
// key made.
func (c Changed) Any() bool { return c.Key != "" || c.Removed != "" || len(c.Locked) > 0 }

// List is p's access files and requests, in the order of their names,
// those of the people who have left and the services removed among them,
// so they show until taken away (D3nyz2, D3kx4v). It refuses a project
// whose record isn't encrypted, and as reading .ledger/access does, but for
// those of the people who have left and the services removed.
func (a Access) List(ctx context.Context, p project.Project) ([]Holder, error) {
	if err := ensureEncrypted(p); err != nil {
		return nil, err
	}
	listed, err := listAccess(ctx, p.Git(a.Git), p)
	if err != nil {
		return nil, err
	}
	stayed := listed
	stayed.Departed = nil
	if refused := stayed.Refused(); len(refused) > 0 {
		return nil, faulty(refused[0])
	}
	all := slices.Clone(listed.Entries)
	for _, d := range listed.Departed {
		all = append(all, d.Entry)
	}
	entries, err := readEntries(p, all)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(x, y entry) int { return strings.Compare(x.Name(), y.Name()) })
	out := make([]Holder, len(entries))
	for i, e := range entries {
		out[i] = Holder{Name: e.Name(), ID: e.Holder, Recipient: e.file.Recipient(), Request: e.Request}
	}
	return out, nil
}

// Add gives the one of p's people who names access, locking p's ring, as
// held opens it, for the public key recipient, in their access file, and
// stages it (D101, D34w9t). It refuses as finding them does, as opening the
// ring does, one who has an access file already, as a person keeps one,
// one who has asked for access, whose request is granted instead, and a
// public key that isn't an age post-quantum one. Where a file is at the
// path when it comes to write it, it writes nothing.
func (a Access) Add(ctx context.Context, p project.Project, held []age.Identity, who, recipient string) (Changed, error) {
	person, err := whom(p.Rules().People, who)
	if err != nil {
		return Changed{}, err
	}
	cur, err := a.open(ctx, p, held, readAccess)
	if err != nil {
		return Changed{}, err
	}
	if err := ensureNoAccess(cur, person); err != nil {
		return Changed{}, err
	}
	if asked, ok := cur.find(access.Entry{Holder: record.Holder(person.ID), Request: true}); ok {
		return Changed{}, &refusedError{
			why: fmt.Sprintf("%s has asked for access already, in %s, with the public key of their own key", person.Name, asked.Path()),
			fix: "grant it, with ledger access add " + handle(p, person),
		}
	}
	ch, done, err := locking(cur, record.Holder(person.ID), recipient, accessCommand("ledger access add"))
	if err != nil {
		return Changed{}, err
	}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return done, nil
}

// AddService gives service, a service p's people don't list yet, access,
// as Add gives one of the people (D7nsx4): it locks p's ring, as held opens
// it, for the public key recipient, in the service's access file, and
// stages it. It refuses a record that isn't encrypted, as a service is
// there only to hold access, as opening the ring does, and a public key
// that isn't an age post-quantum one. Where a file is at the path when it
// comes to write it, it writes nothing.
func (a Access) AddService(ctx context.Context, p project.Project, held []age.Identity, service record.Named[record.Service], recipient string) (Changed, error) {
	cur, err := a.open(ctx, p, held, readAccess)
	if err != nil {
		return Changed{}, err
	}
	ch, done, err := locking(cur, record.Holder(service.ID), recipient, accessCommand("ledger service add"))
	if err != nil {
		return Changed{}, err
	}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return done, nil
}

// locking is the change, run as run, that locks cur's ring for the public
// key recipient in holder's access file, which mustn't be there, and
// stages it; and what it does. It refuses a public key that isn't an age
// post-quantum one.
func locking(cur current, holder record.Holder, recipient string, run command) (change, Changed, error) {
	locked, err := access.Lock(cur.ring, recipient)
	if err != nil {
		return change{}, Changed{}, &refusedError{why: "can't give that key access: " + err.Error(), fix: "give the public key ledger key new or ledger key list printed, whole"}
	}
	f := file{access.Path(holder), locked.Encode()}
	return change{run: run, fresh: &f, staging: []string{f.path}}, Changed{Locked: []record.Holder{holder}}, nil
}

// ensureNoAccess refuses giving person access where cur holds their access
// file already, as a person keeps one.
func ensureNoAccess(cur current, person record.Named[record.Person]) error {
	if mine, ok := cur.find(access.Entry{Holder: record.Holder(person.ID)}); ok {
		return &refusedError{why: fmt.Sprintf("%s has access already: %s is theirs, and a person keeps one access file", person.Name, mine.Path())}
	}
	return nil
}

// Remove takes away the access of the one of p's people who names: it
// removes their access file, and their request beside it, answered, where
// there is one; adds a new project key to p's ring, as held opens it; and
// locks the ring again for each access file left, then stages
// .ledger/access (D102). A request of theirs on another branch arrives when
// that branch merges, and waits on a grant again. Of one who has left, it
// takes all they hold or ask for, as Revoke does, which on a record kept
// plain makes no key (D3nyz2). It refuses as finding them does, as opening
// the ring does, one still on the project with no access file, a request
// giving no access, and their access file where none of the people's
// would be left, which would lock every person out.
func (a Access) Remove(ctx context.Context, p project.Project, held []age.Identity, who string) (Changed, error) {
	person, err := holder(p.Rules().People, who)
	if err != nil {
		return Changed{}, err
	}
	if person.HasLeft() {
		return a.removeDeparted(ctx, p, held, person)
	}
	cur, err := a.open(ctx, p, held, readAccess)
	if err != nil {
		return Changed{}, err
	}
	if err := ensureAccess(cur, person); err != nil {
		return Changed{}, err
	}
	if err := ensureNotLast(cur, holding(person)); err != nil {
		return Changed{}, err
	}
	return a.relock(ctx, p, cur, record.Holder(person.ID), "ledger access remove")
}

// removeDeparted is Remove of person, one of the people who has left. It
// refuses where they hold neither an access file nor a request.
func (a Access) removeDeparted(ctx context.Context, p project.Project, held []age.Identity, person record.Named[record.Person]) (Changed, error) {
	listed, err := listAccess(ctx, p.Git(a.Git), p)
	if err != nil {
		return Changed{}, err
	}
	if len(listed.DepartedOf(record.Holder(person.ID))) == 0 {
		return Changed{}, &refusedError{why: fmt.Sprintf("%s has no access to take away: there's neither %s nor %s", person.Name, access.Path(record.Holder(person.ID)), access.RequestPath(person.ID))}
	}
	return a.takeAll(ctx, p, held, holding(person), "ledger access remove")
}

// Revoke takes away all access person, one of p's people, has or asks for,
// as they leave the project (D3nyz2): it removes their access file and
// their request, where either is there, on every record, as encryption
// turned off keeps them. Where the record is encrypted, it adds a new
// project key to p's ring, as held opens it, even where they held neither,
// so nothing recorded after opens for a key of theirs, and locks the ring
// again for each access file left; it stages .ledger/access. It refuses as
// reading .ledger/access does, as opening the ring does, and their access
// file where none of the people's would be left, which would lock every
// person out.
func (a Access) Revoke(ctx context.Context, p project.Project, held []age.Identity, person record.Named[record.Person]) (Changed, error) {
	return a.takeAll(ctx, p, held, holding(person), "ledger leave")
}

// RemoveService takes away all access service, one of p's services, holds,
// as it is taken out of the people file (D7nsx4), as Revoke does for one of
// the people: its access file, where it is there, on every record, and,
// where the record is encrypted, a new project key, locked again for each
// access file left. It refuses as Revoke does.
func (a Access) RemoveService(ctx context.Context, p project.Project, held []age.Identity, service record.Named[record.Service]) (Changed, error) {
	return a.takeAll(ctx, p, held, holding(service), "ledger service remove")
}

// holding is n, one of the people or a service, as one who holds access.
func holding[T record.Person | record.Service](n record.Named[T]) record.Named[record.Holder] {
	return record.Named[record.Holder]{ID: record.Holder(n.ID), Name: n.Name}
}

// takeAll takes away all access who holds or asks for, as Revoke says, its
// failures naming name, the command run. It reads who's own files though
// they have left, and refuses those of anyone else who has.
func (a Access) takeAll(ctx context.Context, p project.Project, held []age.Identity, who record.Named[record.Holder], name string) (Changed, error) {
	read := readAccessOf(who.ID)
	if !p.Settings.Encrypt {
		return a.drop(ctx, p, who.ID, read, name)
	}
	cur, err := a.open(ctx, p, held, read)
	if err != nil {
		return Changed{}, err
	}
	if err := ensureNotLast(cur, who); err != nil {
		return Changed{}, err
	}
	return a.relock(ctx, p, cur, who.ID, name)
}

// drop removes holder's access file and request, where either is there,
// from p's record kept plain, as encryption turned off keeps them, reading
// .ledger/access with read, and stages .ledger/access. It makes no key: no
// ring locks anything until encryption is on again, which would otherwise
// lock it for them.
func (a Access) drop(ctx context.Context, p project.Project, holder record.Holder, read reader, name string) (Changed, error) {
	entries, err := read(ctx, p.Git(a.Git), p)
	if err != nil {
		return Changed{}, err
	}
	removed, err := removing(p, current{entries: entries}, holder)
	if err != nil || len(removed) == 0 {
		return Changed{}, err
	}
	ch := change{run: accessCommand(name), removed: removed, staging: []string{access.Dir}}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return takenFrom(holder, removed), nil
}

// ensureNotLast refuses taking away who's access file where it would leave
// cur no access file of one of the people, requests not counting, which
// would lock every person out of the record (D34w9t, D9ns72).
func ensureNotLast(cur current, who record.Named[record.Holder]) error {
	left := cur.without(who.ID)
	if _, ok := cur.find(access.Entry{Holder: who.ID}); !ok || len(left.personsAccess()) > 0 {
		return nil
	}
	why := fmt.Sprintf("%s holds the only access file, and taking it away would lock everyone out of the record", who.Name)
	if len(left.accessFiles()) > 0 {
		why = fmt.Sprintf("taking away the access file of %s would leave none of the people's, and lock every person out of the record: %s", who.Name, servicesNoHelp)
	}
	return &refusedError{
		why: why,
		fix: "give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY",
	}
}

// servicesNoHelp is why access a service still holds never keeps the record
// open to the people (D9ns72).
const servicesNoHelp = "a service still holding access is no help, as its key may live only where no one can read it back, such as a repository's secret"

// removing are the files taking holder's access to p away removes, of
// those cur holds, from the repository's root: their access file, where
// they have one, and, of one of the people, their request, where there is
// one, beside it, answered, or alone. A service never asks for access.
func removing(p project.Project, cur current, holder record.Holder) ([]string, error) {
	var out []string
	if mine, ok := cur.find(access.Entry{Holder: holder}); ok {
		out = append(out, mine.Path())
	}
	person, ok := holder.Person()
	if !ok {
		return out, nil
	}
	asked := access.RequestPath(person)
	_, err := os.Lstat(filepath.Join(p.Root, filepath.FromSlash(asked)))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return out, nil
	case err != nil:
		return nil, err
	}
	return append(out, asked), nil
}

// ensureAccess refuses taking away person's access where cur holds no
// access file of theirs: none to take, or a request, which gives none.
func ensureAccess(cur current, person record.Named[record.Person]) error {
	if _, ok := cur.find(access.Entry{Holder: record.Holder(person.ID)}); ok {
		return nil
	}
	if asked, ok := cur.find(access.Entry{Holder: record.Holder(person.ID), Request: true}); ok {
		return &refusedError{
			why: fmt.Sprintf("%s has no access to take away: %s asks for it, and gives none until granted", person.Name, asked.Path()),
			fix: "to turn the request down, take it out with git rm " + asked.Path(),
		}
	}
	return &refusedError{why: fmt.Sprintf("%s has no access to take away: there's no %s", person.Name, access.Path(record.Holder(person.ID)))}
}

// Rotate adds a new project key to p's ring, as held opens it, and locks the
// ring again for every access file, then stages .ledger/access (D102). In a
// merge under way, it reads both sides' access from git instead, as
// rotateMerge says (D3vqfn). It refuses as opening the ring does.
func (a Access) Rotate(ctx context.Context, p project.Project, held []age.Identity) (Changed, error) {
	sides, merging, err := p.Git(a.Git).MergeSides(ctx, "")
	if err != nil {
		return Changed{}, err
	}
	if merging {
		return a.rotateMerge(ctx, p, held, sides)
	}
	cur, err := a.open(ctx, p, held, readAccess)
	if err != nil {
		return Changed{}, err
	}
	return a.relock(ctx, p, cur, "", "ledger access rotate")
}

// relock adds a new project key to cur's ring and locks the ring for each
// of cur's access files, but that of without, which it removes, with their
// request, where it names one. Any other request it leaves as it is, as
// only a grant gives access (D34w9t). The ring only grows. Its failures
// name the command run, as name.
func (a Access) relock(ctx context.Context, p project.Project, cur current, without record.Holder, name string) (Changed, error) {
	var removed []string
	var done Changed
	if without != "" {
		var err error
		if removed, err = removing(p, cur, without); err != nil {
			return Changed{}, err
		}
		done = takenFrom(without, removed)
	}
	ch, locked, err := a.relocked(cur.without(without), name)
	if err != nil {
		return Changed{}, err
	}
	ch.removed = removed
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	done.Key, done.Locked = locked.Key, locked.Locked
	return done, nil
}

// relocked is the change that adds a new project key to cur's ring and
// locks the ring for each of cur's access files, run as name, and what it
// does: the key, and the holders, people and services, it locks the ring
// for.
func (a Access) relocked(cur current, name string) (change, Changed, error) {
	key, err := crypt.NewKey(newestFrom(a.Now(), append(cur.ring.Keys(), cur.known...)))
	if err != nil {
		return change{}, Changed{}, err
	}
	made, err := crypt.NewRing(key)
	if err != nil {
		return change{}, Changed{}, err
	}
	ring, err := cur.ring.Merge(made)
	if err != nil {
		return change{}, Changed{}, err
	}
	ch := change{run: accessCommand(name), made: made, staging: []string{access.Dir}}
	done := Changed{Key: key.ID()}
	for _, e := range cur.accessFiles() {
		locked, err := access.Lock(ring, e.file.Recipient())
		if err != nil {
			return change{}, Changed{}, err
		}
		ch.files = append(ch.files, file{e.Path(), locked.Encode()})
		done.Locked = append(done.Locked, e.Holder)
	}
	return ch, done, nil
}

// takenFrom is what taking holder's access away did, removing removed, the
// files of theirs it took out: of one of the people, their request among
// them.
func takenFrom(holder record.Holder, removed []string) Changed {
	file := slices.Contains(removed, access.Path(holder))
	person, ok := holder.Person()
	asked := ok && slices.Contains(removed, access.RequestPath(person))
	if !file && !asked {
		return Changed{}
	}
	return Changed{Removed: holder, Answered: file && asked, Declined: asked && !file}
}

// newestFrom is when a key made now is made, so it is newer than every key
// in known, and seals: now, or just after the newest of known where that is
// later, as a key made on a machine whose clock ran ahead, or dated ahead
// on purpose, is.
func newestFrom(now time.Time, known []crypt.Key) time.Time {
	made := now
	for _, k := range known {
		if !made.After(k.Made()) {
			made = k.Made().Add(time.Nanosecond)
		}
	}
	return made
}

// change is what a change of access writes: its access files, one new
// access file, those it removes, the paths it stages, and the project key
// it made, if any.
type change struct {
	run     command
	files   []file
	fresh   *file    // a file that mustn't be there; nil for none
	removed []string // from the repository's root
	staging []string
	made    crypt.Ring // the project key it made, if any
}

// apply makes ch: it keeps the key ch made in the repository's cache as one
// made here, which seals while an access file in the index locks it (D108),
// then writes and removes ch's files, then stages them. Where any of that
// fails, it puts back the files, and the index under .ledger/access, even
// where it was interrupted, and takes the key out of the cache, so access
// is as it was.
func (a Access) apply(ctx context.Context, p project.Project, ch change) error {
	w, err := begin(ctx, p.Root, p.Git(a.Git), []string{access.Dir})
	if err != nil {
		return err
	}
	cache := unlock.CacheIn(p.GitDir())
	if len(ch.made.Keys()) > 0 {
		if _, err := cache.Add(ctx, unlock.MadeHere(ch.made)); err != nil {
			return err
		}
	}
	if failed := ch.write(ctx, w); failed != nil {
		// An interrupt that stopped it mustn't stop the undoing too.
		undoing := context.WithoutCancel(ctx)
		failed.undo = errors.Join(w.undo(undoing), cache.Remove(undoing, ids(ch.made)))
		return failed
	}
	return nil
}

// write writes ch's files, removes those it removes, then stages them.
func (ch change) write(ctx context.Context, w *writing) *stoppedError {
	for _, f := range ch.files {
		if err := w.write(f); err != nil {
			return &stoppedError{run: ch.run, what: "write " + f.path, err: err, fix: ch.run.retryFix()}
		}
	}
	if ch.fresh != nil {
		if err := w.writeNew(*ch.fresh); err != nil {
			return &stoppedError{run: ch.run, what: "write " + ch.fresh.path, err: err, fix: ch.run.retryFix()}
		}
	}
	for _, path := range ch.removed {
		if err := w.remove(path); err != nil {
			return &stoppedError{run: ch.run, what: "remove " + path, err: err, fix: ch.run.retryFix()}
		}
	}
	if err := w.repo.Stage(ctx, ch.staging); err != nil {
		return &stoppedError{run: ch.run, what: "stage " + strings.Join(ch.staging, ", "), err: err, fix: ch.run.stagingFix()}
	}
	return nil
}

// accessCommand is the access command run as name, as its failures word
// it.
func accessCommand(name string) command {
	return command{
		name:  name,
		stays: "access stays as it was",
		half:  access.Dir + " may be half changed",
		again: fmt.Sprintf("put %s back as it was, as git restore --source=HEAD --staged --worktree %s does, then run %s again", access.Dir, access.Dir, name),
	}
}

// current is a project's access as it stands on disk: its access files and
// requests, and the ring the access files lock, as the machine's keys open
// it.
type current struct {
	entries []entry
	ring    crypt.Ring
	// known are the other keys the machine knows: those that seal on it, and
	// those its cache holds.
	known []crypt.Key
}

// find is the entry of cur's that is want, if there is one.
func (c current) find(want access.Entry) (entry, bool) {
	return find(c.entries, want)
}

// accessFiles are cur's access files, its requests aside.
func (c current) accessFiles() []entry {
	return slices.DeleteFunc(slices.Clone(c.entries), func(e entry) bool { return e.Request })
}

// personsAccess are cur's access files of the people, the services' aside:
// those alone keep the record open to someone (D9ns72).
func (c current) personsAccess() []entry {
	return slices.DeleteFunc(c.accessFiles(), func(e entry) bool {
		_, person := e.Holder.Person()
		return !person
	})
}

// without is cur but holder's access file and request; cur itself where
// holder is "".
func (c current) without(holder record.Holder) current {
	c.entries = slices.DeleteFunc(slices.Clone(c.entries), func(e entry) bool { return e.Holder == holder })
	return c
}

// entry is one of a project's files in .ledger/access, a person's access
// file or their request, and what it holds.
type entry struct {
	access.Entry
	file access.File
}

// find is the entry of entries that is want, if there is one.
func find(entries []entry, want access.Entry) (entry, bool) {
	i := slices.IndexFunc(entries, func(e entry) bool { return e.Entry == want })
	if i < 0 {
		return entry{}, false
	}
	return entries[i], true
}

// open is p's access as opened reads it, by read, with the other keys the
// machine knows. It refuses too a ring lacking a key that seals a line of
// the record at HEAD or in the index, as an access file written before a key
// change merged in lacks it: locked again for everyone, that ring would
// leave those lines sealed to all.
func (a Access) open(ctx context.Context, p project.Project, held []age.Identity, read reader) (current, error) {
	cur, err := opened(ctx, p.Git(a.Git), p, held, read)
	if err != nil {
		return current{}, err
	}
	return a.knowing(ctx, p, held, cur)
}

// knowing is cur with the other keys the machine knows. It refuses cur's
// ring where it lacks a key that seals a line of the record at HEAD or in
// the index, as open says.
func (a Access) knowing(ctx context.Context, p project.Project, held []age.Identity, cur current) (current, error) {
	var err error
	if cur.known, err = known(ctx, p.Git(a.Git), unlock.CacheIn(p.GitDir()), held); err != nil {
		return current{}, err
	}
	lacks, err := lacking(ctx, p.Git(a.Git), cur.ring)
	if err != nil || len(lacks) == 0 {
		return cur, err
	}
	return current{}, staleRing(lacks, cur.known)
}

// known are the keys the machine knows for the repository beyond what its
// access files on disk lock: those that seal on it (D108), as the
// default branch's tips and the index lock them for held, and those its
// cache holds.
func known(ctx context.Context, repo git.Repo, cache unlock.Cache, held []age.Identity) ([]crypt.Key, error) {
	finder := unlock.Finder{Repo: repo, Cache: cache, Keys: func() ([]age.Identity, error) { return held, nil }}
	sealing, err := finder.Keyring().Sealing(ctx)
	if err != nil {
		return nil, err
	}
	cached, err := cache.Read()
	if err != nil {
		return nil, err
	}
	return append(sealing.Keys(), cached.Opening().Keys()...), nil
}

// staleRing refuses a ring lacking the keys lacks names. Where the machine
// knows them all, the ring is older than the default branch's, and merging
// it brings them; otherwise someone else must make the change.
func staleRing(lacks []crypt.KeyID, known []crypt.Key) error {
	ids := make([]string, len(lacks))
	for i, id := range lacks {
		ids[i] = string(id)
	}
	fix := fmt.Sprintf("ask someone whose access file holds %s to make this change", strings.Join(ids, ", "))
	if knowsAll(known, lacks) {
		fix = fmt.Sprintf("merge the default branch into this one, so its access files hold %s, then run this again", strings.Join(ids, ", "))
	}
	return &refusedError{
		why: fmt.Sprintf("the ring your key opens lacks the project keys %s, which lines of the record are sealed with, so locking it again would lock everyone out of those lines", strings.Join(ids, ", ")),
		fix: fix,
	}
}

// knowsAll reports whether known holds a key for each of ids.
func knowsAll(known []crypt.Key, ids []crypt.KeyID) bool {
	for _, id := range ids {
		if !slices.ContainsFunc(known, func(k crypt.Key) bool { return k.ID() == id }) {
			return false
		}
	}
	return true
}

// lacking are the ids of the keys that seal lines of the record at HEAD or
// in the index, in the files the filter seals, that ring doesn't hold, each
// once.
func lacking(ctx context.Context, repo git.Repo, ring crypt.Ring) ([]crypt.KeyID, error) {
	index, err := repo.IndexTree(ctx, []string{record.Dir}, filter.Seals)
	if err != nil {
		return nil, err
	}
	trees := []git.Tree{index}
	head, ok, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return nil, err
	}
	if ok {
		committed, err := repo.CommitTree(ctx, head, []string{record.Dir}, filter.Seals)
		if err != nil {
			return nil, err
		}
		trees = append(trees, committed)
	}
	var lacks []crypt.KeyID
	for _, t := range trees {
		for _, path := range slices.DeleteFunc(t.Files(), unsealed) {
			data, err := t.ReadFile(path)
			if err != nil {
				return nil, err
			}
			for _, id := range ring.Lacks(data) {
				if !slices.Contains(lacks, id) {
					lacks = append(lacks, id)
				}
			}
		}
	}
	return lacks, nil
}

// unsealed reports whether the filter leaves the file at p as it is.
func unsealed(p string) bool { return !filter.Seals(p) }

// opened is p's access as it stands, as read reads .ledger/access, its ring
// opened with held, the machine's keys, from the access files alone: a
// request locks nothing. It refuses a project whose record isn't
// encrypted, as read does, and a machine where the record is locked: no key
// it holds opens an access file.
func opened(ctx context.Context, repo git.Repo, p project.Project, held []age.Identity, read reader) (current, error) {
	if err := ensureEncrypted(p); err != nil {
		return current{}, err
	}
	entries, err := read(ctx, repo, p)
	if err != nil {
		return current{}, err
	}
	cur := current{entries: entries}
	if cur.ring, err = ringOf(cur.accessFiles(), held); err != nil {
		return current{}, err
	}
	if len(cur.ring.Keys()) == 0 {
		return current{}, ErrLockedHere
	}
	return cur, nil
}

// ringOf is the ring entries, access files, lock, merged across each that
// a key of held opens: empty where none does.
func ringOf(entries []entry, held []age.Identity) (crypt.Ring, error) {
	var ring crypt.Ring
	for _, e := range entries {
		if !e.file.HasRing() || len(held) == 0 {
			continue
		}
		opened, err := e.file.Open(held...)
		if errors.Is(err, access.ErrNotOpened) {
			continue
		}
		if err == nil {
			ring, err = ring.Merge(opened)
		}
		if err != nil {
			return crypt.Ring{}, fmt.Errorf("%s: %w", e.Path(), err)
		}
	}
	return ring, nil
}

// ErrLockedHere refuses a change of access on a machine where the record
// is locked: no key here opens an access file. It is returned, wrapped,
// so a command that changes access for some other end can say so.
var ErrLockedHere error = &refusedError{
	why: fmt.Sprintf("the record is locked on this machine: no key here opens an access file in %s", access.Dir),
	fix: access.GetAccess,
}

// ensureEncrypted refuses a project whose record isn't encrypted.
func ensureEncrypted(p project.Project) error {
	if p.Settings.Encrypt {
		return nil
	}
	return &refusedError{
		why: fmt.Sprintf("the record isn't encrypted: %s doesn't set encrypt = true", settings.File),
		fix: "turn encryption on first, with ledger encrypt on",
	}
}

// readAccess is p's access files and requests, as .ledger/access holds
// them, in the order of their names, passing over dotfiles and each request
// answered, beside its person's access file. It refuses a record of a
// format before the one naming access files by person (D34w9t), a file
// there named as no one's access file or request, the access file or
// request of someone who isn't one of the people, or who has left (D3nyz2),
// a file that doesn't read as what its name says, and a request holding a
// ring.
func readAccess(ctx context.Context, repo git.Repo, p project.Project) ([]entry, error) {
	return readAccessOf("")(ctx, repo, p)
}

// reader reads p's .ledger/access, as git, repo, holds its checkout.
type reader func(ctx context.Context, repo git.Repo, p project.Project) ([]entry, error)

// readAccessOf is readAccess, reading too the access file and request of
// holder, where they are one of the people who has left, which taking them
// away takes; any other's of someone who has left it refuses, as readAccess
// does.
func readAccessOf(holder record.Holder) reader {
	return func(ctx context.Context, repo git.Repo, p project.Project) ([]entry, error) {
		listed, err := listAccess(ctx, repo, p)
		if err != nil {
			return nil, err
		}
		if refused := listed.RefusedBut(holder); len(refused) > 0 {
			return nil, faulty(refused[0])
		}
		return readEntries(p, slices.Concat(listed.Entries, listed.DepartedOf(holder)))
	}
}

// listAccess is what the names of the files in p's .ledger/access read as,
// by p's people, git, repo, holding its checkout. It refuses as
// accessNames does, and as ensureSettled does a file a merge under way
// left in conflict.
func listAccess(ctx context.Context, repo git.Repo, p project.Project) (access.Listing, error) {
	if err := ensureSettled(ctx, repo, p); err != nil {
		return access.Listing{}, err
	}
	names, err := accessNames(p)
	if err != nil {
		return access.Listing{}, err
	}
	return access.Entries(names, p.Rules().People, p.Settings), nil
}

// accessNames are the names of the files in p's .ledger/access, as they
// are on disk. It refuses a record of a format before the one naming
// access files by person (D34w9t).
func accessNames(p project.Project) ([]string, error) {
	if p.Settings.Format < settings.PeopleFormat {
		return nil, &refusedError{
			why: fmt.Sprintf("the record is format %d, whose access files are named for keys, and from format %d each is named by its person's id",
				p.Settings.Format, settings.PeopleFormat),
			fix: "run ledger migrate, which names them so, then run the command again",
		}
	}
	files, err := os.ReadDir(filepath.Join(p.Root, filepath.FromSlash(access.Dir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name()
	}
	return names, nil
}

// ensureSettled refuses reading .ledger/access in a merge under way that
// left a file there in conflict: it holds both sides' text, or one side's
// where the other took it out, and is settled as access.Settling says, by
// p's settings (D3vqfn). A conflict outside a merge, as a rebase or a
// cherry-pick stops on, it leaves to reading each file, as branches whose
// access changed merge.
func ensureSettled(ctx context.Context, repo git.Repo, p project.Project) error {
	unmerged, err := repo.Unmerged(ctx)
	if err != nil {
		return err
	}
	conflicted := slices.DeleteFunc(unmerged, func(p string) bool { return path.Dir(p) != access.Dir })
	if len(conflicted) == 0 {
		return nil
	}
	if merging, err := repo.Merging(ctx); err != nil || !merging {
		return err
	}
	return &unsettledError{refusedError{
		why: fmt.Sprintf("the merge under way left %s in conflict, as both sides changed who holds access", strings.Join(conflicted, ", ")),
		fix: access.Settling(p.Settings) + ", then run the command again",
	}}
}

// unsettledError refuses reading .ledger/access in a merge under way that
// left a file there in conflict, as ensureSettled says.
type unsettledError struct{ refusedError }

// isUnsettled reports whether err refuses as unsettledError does.
func isUnsettled(err error) bool {
	_, ok := errors.AsType[*unsettledError](err)
	return ok
}

// readEntries is what each of entries, files in p's .ledger/access, holds.
// It refuses a file that doesn't read as what its name says, and a request
// holding a ring.
func readEntries(p project.Project, entries []access.Entry) ([]entry, error) {
	out := make([]entry, len(entries))
	for i, e := range entries {
		data, err := os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(e.Path())))
		if err != nil {
			return nil, err
		}
		f, fault, ok := access.Read(e, data, p.Settings)
		if !ok {
			return nil, faulty(fault)
		}
		out[i] = entry{Entry: e, file: f}
	}
	return out, nil
}

// faulty refuses a command for fault, a file in .ledger/access.
func faulty(fault access.Fault) error {
	return &refusedError{why: fault.Path + " " + fault.Why, fix: fault.Fix + "; then run the command again"}
}

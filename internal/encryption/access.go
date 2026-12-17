package encryption

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/keys"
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

// Holder is one of a project's access files.
type Holder struct {
	Name      string // the file's name, the key's
	Recipient string // the public key it locks the ring for
	// Locked is whether the file locks a ring; a file that keeps only its
	// recipient line locks none.
	Locked bool
}

// Changed is what a change of access did, staged and left to commit.
type Changed struct {
	// Key is the project key it added to the ring; "" where it added none.
	Key crypt.KeyID
	// Locked are the access files it locked the ring for, by name.
	Locked []string
	// Removed is the access file it removed, by name; "" where none.
	Removed string
}

// List is p's access files, by name. It refuses a project whose record isn't
// encrypted, and a file in .ledger/access that isn't an access file.
func (a Access) List(p project.Project) ([]Holder, error) {
	if err := ensureEncrypted(p); err != nil {
		return nil, err
	}
	files, err := readAccess(p.Root)
	if err != nil {
		return nil, err
	}
	out := make([]Holder, len(files))
	for i, f := range files {
		out[i] = Holder{Name: f.name, Recipient: f.file.Recipient(), Locked: f.file.HasRing()}
	}
	return out, nil
}

// Add locks p's ring, as held opens it, for the public key recipient, in an
// access file named name, and stages it (D101). It refuses as
// opening the ring does, and a name a key can't take, a name an access file
// has already, in any case, and a public key that isn't an age post-quantum
// one. Where a file is at the path when it comes to write it, it writes
// nothing.
func (a Access) Add(ctx context.Context, p project.Project, held []age.Identity, name, recipient string) (Changed, error) {
	if err := keys.CheckName(name); err != nil {
		return Changed{}, err
	}
	cur, err := a.open(ctx, p, held)
	if err != nil {
		return Changed{}, err
	}
	if other, ok := taken(cur.files, name); ok {
		return Changed{}, &refusedError{
			why: fmt.Sprintf("there's an access file named %s already", other),
			fix: "give the key another name, or take " + other + "'s away first with ledger access remove " + other,
		}
	}
	locked, err := access.Lock(cur.ring, recipient)
	if err != nil {
		return Changed{}, &refusedError{why: "can't give that key access: " + err.Error(), fix: "give the public key ledger key new or ledger key list printed, whole"}
	}
	f := file{accessPath(name), locked.Encode()}
	ch := change{run: accessCommand("ledger access add"), fresh: &f, staging: []string{f.path}}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return Changed{Locked: []string{name}}, nil
}

// Remove takes the access file named name away, adds a new project key to
// p's ring, as held opens it, and locks the ring again for each access file
// left, then stages .ledger/access (D102). It refuses as opening the ring
// does, a name no access file has, and the last access file, which would
// lock everyone out.
func (a Access) Remove(ctx context.Context, p project.Project, held []age.Identity, name string) (Changed, error) {
	cur, err := a.open(ctx, p, held)
	if err != nil {
		return Changed{}, err
	}
	if !cur.holds(name) {
		return Changed{}, &refusedError{why: fmt.Sprintf("there's no access file named %s: there's %s", name, strings.Join(cur.names(), ", "))}
	}
	if len(cur.files) == 1 {
		return Changed{}, &refusedError{
			why: fmt.Sprintf("%s's is the only access file, and taking it away would lock everyone out of the record", p.Rules().People.Name(name)),
			fix: "give another key access first, with ledger access add NAME KEY",
		}
	}
	return a.relock(ctx, p, cur, name)
}

// Rotate adds a new project key to p's ring, as held opens it, and locks the
// ring again for every access file, then stages .ledger/access (D102). It
// refuses as opening the ring does.
func (a Access) Rotate(ctx context.Context, p project.Project, held []age.Identity) (Changed, error) {
	cur, err := a.open(ctx, p, held)
	if err != nil {
		return Changed{}, err
	}
	return a.relock(ctx, p, cur, "")
}

// relock adds a new project key to cur's ring and locks the ring for each
// of cur's access files that locks it already, but the one named without,
// which it removes, where it names one. A file that only asks for access it
// leaves as it is, as only a grant gives access. The ring only grows.
func (a Access) relock(ctx context.Context, p project.Project, cur current, without string) (Changed, error) {
	key, err := crypt.NewKey(newestFrom(a.Now(), append(cur.ring.Keys(), cur.known...)))
	if err != nil {
		return Changed{}, err
	}
	made, err := crypt.NewRing(key)
	if err != nil {
		return Changed{}, err
	}
	ring, err := cur.ring.Merge(made)
	if err != nil {
		return Changed{}, err
	}
	ch := change{run: accessCommand("ledger access rotate"), made: made, staging: []string{access.Dir}}
	if without != "" {
		ch.run, ch.removed = accessCommand("ledger access remove"), accessPath(without)
	}
	done := Changed{Key: key.ID(), Removed: without}
	for _, f := range cur.files {
		if f.name == without || !f.file.HasRing() {
			continue
		}
		locked, err := access.Lock(ring, f.file.Recipient())
		if err != nil {
			return Changed{}, err
		}
		ch.files = append(ch.files, file{accessPath(f.name), locked.Encode()})
		done.Locked = append(done.Locked, f.name)
	}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	return done, nil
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
// access file, one it removes, the paths it stages, and the project key it
// made, if any.
type change struct {
	run     command
	files   []file
	fresh   *file  // a file that mustn't be there; nil for none
	removed string // from the repository's root; "" for none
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

// write writes ch's files, removes the one it removes, then stages them.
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
	if ch.removed != "" {
		if err := w.remove(ch.removed); err != nil {
			return &stoppedError{run: ch.run, what: "remove " + ch.removed, err: err, fix: ch.run.retryFix()}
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

// current is a project's access as it stands on disk: its access files, by
// name, and the ring they lock, as the machine's keys open it.
type current struct {
	files []named
	ring  crypt.Ring
	// known are the other keys the machine knows: those that seal on it, and
	// those its cache holds.
	known []crypt.Key
}

// named is an access file and its name.
type named struct {
	name string
	file access.File
}

func (c current) holds(name string) bool {
	return slices.ContainsFunc(c.files, func(f named) bool { return f.name == name })
}

// taken is the name of the access file among files that name differs
// from in case alone, if any, as on a filesystem that ignores case the two
// are one file.
func taken(files []named, name string) (string, bool) {
	i := slices.IndexFunc(files, func(f named) bool { return strings.EqualFold(f.name, name) })
	if i < 0 {
		return "", false
	}
	return files[i].name, true
}

func (c current) names() []string {
	out := make([]string, len(c.files))
	for i, f := range c.files {
		out[i] = f.name
	}
	return out
}

// open is p's access as opened reads it, with the other keys the machine
// knows. It refuses too a ring lacking a key that seals a line of the record
// at HEAD or in the index, as an access file written before a key change
// merged in lacks it: locked again for everyone, that ring would leave those
// lines sealed to all.
func (a Access) open(ctx context.Context, p project.Project, held []age.Identity) (current, error) {
	cur, err := opened(p, held)
	if err != nil {
		return current{}, err
	}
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

// opened is p's access as it stands, its ring opened with held, the
// machine's keys. It refuses a project whose record isn't encrypted, a file
// in .ledger/access that isn't an access file, and a machine where the
// record is locked: no key it holds opens an access file.
func opened(p project.Project, held []age.Identity) (current, error) {
	if err := ensureEncrypted(p); err != nil {
		return current{}, err
	}
	files, err := readAccess(p.Root)
	if err != nil {
		return current{}, err
	}
	var ring crypt.Ring
	for _, f := range files {
		if !f.file.HasRing() || len(held) == 0 {
			continue
		}
		opened, err := f.file.Open(held...)
		if errors.Is(err, access.ErrNotOpened) {
			continue
		}
		if err == nil {
			ring, err = ring.Merge(opened)
		}
		if err != nil {
			return current{}, fmt.Errorf("%s: %w", accessPath(f.name), err)
		}
	}
	if len(ring.Keys()) == 0 {
		return current{}, &refusedError{
			why: fmt.Sprintf("the record is locked on this machine: no key here opens an access file in %s", access.Dir),
			fix: access.GetAccess,
		}
	}
	return current{files: files, ring: ring}, nil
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

// readAccess is the access files in the project at root, by name. It
// refuses a file there that isn't one.
func readAccess(root string) ([]named, error) {
	dir := filepath.Join(root, filepath.FromSlash(access.Dir))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]named, len(entries))
	for i, e := range entries {
		f, err := readAccessFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, &refusedError{
				why: fmt.Sprintf("%s isn't an access file: %v", accessPath(e.Name()), err),
				fix: fmt.Sprintf("move it out of %s, then run the command again", access.Dir),
			}
		}
		out[i] = named{name: e.Name(), file: f}
	}
	return out, nil
}

func readAccessFile(path string) (access.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return access.File{}, err
	}
	return access.Parse(data)
}

// accessPath is the path of the access file named name, from the
// repository's root.
func accessPath(name string) string { return access.Dir + "/" + name }

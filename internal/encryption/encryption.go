// Package encryption turns encryption on for a project's record: its
// project key, the access file locking it for the person, the attributes
// that send the record through Ledger's filter, and the setting; and off
// again. Between, it gives, takes and changes the keys that open the
// record, and checks out again what a checkout left sealed once a key here
// opens it.
package encryption

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
	"github.com/leeovery/ledger/internal/unlock"
)

// Enabler turns encryption on for a project's record, locked for a key in
// the person's keys folder, Keys, and sets the machine up for it.
type Enabler struct {
	Git     git.Runner
	Keys    keys.Folder
	Machine setup.Machine
	Now     func() time.Time
}

// On is what turning encryption on takes: the keys the machine holds, as
// read from the keys folder, the name of the one to lock the project key
// for, "" for the only one, and the person at the keyboard, whose access
// file is named by their id (D34w9t).
type On struct {
	Held   []keys.Key
	Key    string
	Person record.Person
}

// Enabled is what Enable did.
type Enabled struct {
	Key crypt.KeyID // the project key it made
	For string      // the name of the person's key it locked the project key for
	// Kept are the people whose access files encryption turned off kept,
	// beside the person's, each locking the project key for its key.
	Kept  []record.Holder
	Wrote []string // the files it wrote, from the repository's root
	// Machine is the global git config changed to run Ledger's filter.
	Machine bool
}

// refusedError is a project encryption won't be turned on for, and what to
// do about it.
type refusedError struct {
	why, fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets encryption be turned on.
func (e *refusedError) Fix() string { return e.fix }

// Enable turns encryption on for p's record (D100, D101). It makes a ring of
// one new project key, locks it for the key on names, or the only key in
// the keys folder where it names none, in the access file of the person at
// the keyboard, and for each public key an access file kept when encryption
// was last turned off holds (D103), never a request's (D34w9t), and sets the
// machine up for the filter. It keeps the ring in the repository's cache as
// a key made here, which seals while an access file in the index locks it
// (D108). It writes and stages the access files, then the record's
// attributes, the filter's lines added beside those there, then stages
// .ledger/ again, so what git tracks of it is staged encrypted. Last, it
// sets encrypt in the settings and stages them. Where any step of those
// fails, it puts back what it wrote, and the index under .ledger/ and the
// settings, even where it was interrupted, and takes the key it made out of
// the cache, so encryption stays off and Enable can be run again. It
// commits nothing. It refuses a record already encrypted, one whose turning
// off isn't committed, HEAD's settings that don't parse, a keys folder with
// no key, or several and none named, a file git tracks gone from disk, as
// reading .ledger/access does, the person's kept access file where it is
// for another key, and their kept request, and then writes nothing.
func (e Enabler) Enable(ctx context.Context, p project.Project, on On) (Enabled, error) {
	pl, err := e.plan(ctx, p, on)
	if err != nil {
		return Enabled{}, err
	}
	machine, err := e.Machine.SetUp(ctx)
	if err != nil {
		return Enabled{}, err
	}
	w, err := begin(ctx, p.Root, p.Git(e.Git), []string{record.Dir, settings.File})
	if err != nil {
		return Enabled{}, err
	}
	cache := unlock.CacheIn(p.GitDir())
	if _, err := cache.Add(ctx, unlock.MadeHere(pl.ring)); err != nil {
		return Enabled{}, err
	}
	if failed := turnOn(ctx, w, pl); failed != nil {
		// An interrupt that stopped it mustn't stop the undoing too.
		undoing := context.WithoutCancel(ctx)
		failed.undo = errors.Join(w.undo(undoing), cache.Remove(undoing, ids(pl.ring)))
		return Enabled{}, failed
	}
	newest, _ := pl.ring.Newest()
	return Enabled{Key: newest.ID(), For: pl.key.Name(), Kept: pl.kept, Wrote: paths(append(pl.files, pl.settings)), Machine: machine}, nil
}

// encryptOn is ledger encrypt on, as its failures word it.
var encryptOn = command{
	name:  "ledger encrypt on",
	stays: "encryption stays off",
	half:  "encryption may be half on",
	again: "once what stopped it is fixed, run ledger encrypt on again, which writes what it needs afresh",
}

// turnOn writes and stages each of pl's files in turn, then stages what git
// tracks of .ledger/ again, through the filter the attributes now name, then
// turns the setting on and stages it. Each file is staged before the next
// is written: the
// filter seals with the key made here only once the access file is in the
// index, and git may clean a file of the record as soon as the attributes
// are there.
func turnOn(ctx context.Context, w *writing, pl plan) *stoppedError {
	for _, f := range pl.files {
		if err := w.write(f); err != nil {
			return &stoppedError{run: encryptOn, what: "write " + f.path, err: err, fix: encryptOn.retryFix()}
		}
		if err := w.repo.Stage(ctx, []string{f.path}); err != nil {
			return &stoppedError{run: encryptOn, what: "stage " + f.path, err: err, fix: encryptOn.stagingFix()}
		}
	}
	if err := w.repo.Renormalize(ctx, []string{record.Dir}); err != nil {
		return &stoppedError{run: encryptOn, what: "stage " + record.Dir + "/ encrypted", err: err, fix: encryptOn.stagingFix()}
	}
	if err := w.write(pl.settings); err != nil {
		return &stoppedError{run: encryptOn, what: "write " + pl.settings.path, err: err, fix: encryptOn.retryFix()}
	}
	if err := w.repo.Stage(ctx, []string{pl.settings.path}); err != nil {
		return &stoppedError{run: encryptOn, what: "stage " + pl.settings.path, err: err, fix: encryptOn.stagingFix()}
	}
	return nil
}

// plan is what Enable writes, decided before it writes anything.
type plan struct {
	key  keys.Key // the person's key the ring is locked for
	ring crypt.Ring
	kept []record.Holder // the people whose access files were kept, beside the person's
	// files are the access files, then the attributes, each staged once
	// written.
	files []file
	// settings turn encryption on, written once the rest is staged.
	settings file
}

// plan plans turning encryption on for p's record, as on says, refusing as
// Enable says.
func (e Enabler) plan(ctx context.Context, p project.Project, on On) (plan, error) {
	text, s, err := p.CurrentSettings()
	if err != nil {
		return plan{}, err
	}
	if s.Encrypt {
		return plan{}, &refusedError{why: fmt.Sprintf("encryption is already on: %s sets encrypt = true", settings.File)}
	}
	repo := p.Git(e.Git)
	if err := ensureOffCommitted(ctx, repo); err != nil {
		return plan{}, err
	}
	chosen, err := e.pick(on.Held, on.Key)
	if err != nil {
		return plan{}, err
	}
	if err := ensureNoneDeleted(ctx, repo, encryptOn); err != nil {
		return plan{}, err
	}
	kept, err := readAccess(ctx, repo, p)
	if err != nil {
		return plan{}, err
	}
	turnedOn, err := settings.SetEncryptOn(text)
	if err != nil {
		return plan{}, err
	}
	ring, err := newRing(e.Now())
	if err != nil {
		return plan{}, err
	}
	l, err := lockFor(ring, chosen, on.Person, kept)
	if err != nil {
		return plan{}, err
	}
	attrs, err := withFilter(p.Root)
	if err != nil {
		return plan{}, err
	}
	files := append(l.files, attrs)
	return plan{key: chosen, ring: ring, kept: l.others, files: files, settings: file{settings.File, turnedOn}}, nil
}

// locks are the access files locking a ring, and the people beside the
// person at the keyboard whose files they are.
type locks struct {
	files  []file
	others []record.Holder
}

// lockFor is the access files locking ring: one for the key of each access
// file kept, as encryption turned off left them, and one for chosen, the
// key of me, the person at the keyboard, where theirs isn't kept. A request
// kept stays as it is, as only a grant gives access (D34w9t). It refuses
// me's kept access file for another key than chosen, and me's kept request.
func lockFor(ring crypt.Ring, chosen keys.Key, me record.Person, kept []entry) (locks, error) {
	if err := ensureMineFor(chosen, me, kept); err != nil {
		return locks{}, err
	}
	var l locks
	mine := false
	for _, e := range kept {
		if e.Request {
			continue
		}
		locked, err := access.Lock(ring, e.file.Recipient())
		if err != nil {
			return locks{}, err
		}
		l.files = append(l.files, file{e.Path(), locked.Encode()})
		if e.Holder == record.Holder(me) {
			mine = true
		} else {
			l.others = append(l.others, e.Holder)
		}
	}
	if mine {
		return l, nil
	}
	locked, err := access.Lock(ring, chosen.Recipient())
	if err != nil {
		return locks{}, err
	}
	l.files = append(l.files, file{access.Path(record.Holder(me)), locked.Encode()})
	return l, nil
}

// ensureMineFor refuses turning encryption on for chosen, the key of me,
// where kept holds me's access file for another key, or me's request,
// which an access file of theirs would sit beside.
func ensureMineFor(chosen keys.Key, me record.Person, kept []entry) error {
	if mine, ok := find(kept, access.Entry{Holder: record.Holder(me)}); ok && mine.file.Recipient() != chosen.Recipient() {
		return &refusedError{
			why: fmt.Sprintf("%s, your access file, kept from when encryption was last on, is for another key than your key %s", mine.Path(), chosen.Name()),
			fix: fmt.Sprintf("name its key with --key, or take it out with git rm %s, then ledger encrypt on", mine.Path()),
		}
	}
	if asked, ok := find(kept, access.Entry{Holder: record.Holder(me), Request: true}); ok {
		return &refusedError{
			why: fmt.Sprintf("%s, your request for access, is kept from when encryption was last on, and turning it on gives you an access file in its place", asked.Path()),
			fix: fmt.Sprintf("take it out with git rm %s, then ledger encrypt on", asked.Path()),
		}
	}
	return nil
}

// pick is the key named name among held, the machine's keys, or the only
// one in the keys folder where name is "". A key given beside the folder has
// no name to give its access file, so it is never picked.
func (e Enabler) pick(held []keys.Key, name string) (keys.Key, error) {
	var named []keys.Key
	var names []string
	for _, k := range held {
		if k.Name() != "" {
			named = append(named, k)
			names = append(names, k.Name())
		}
	}
	switch {
	case len(named) == 0:
		return keys.Key{}, &refusedError{
			why: fmt.Sprintf("there's no key in the keys folder, %s, to lock the record's project key for", e.Keys),
			fix: "make one with ledger key new NAME, then ledger encrypt on",
		}
	case name == "" && len(named) > 1:
		return keys.Key{}, &refusedError{
			why: fmt.Sprintf("the keys folder holds %d keys, %s, and encrypt on locks the project key for one", len(named), strings.Join(names, ", ")),
			fix: "name it: ledger encrypt on --key NAME",
		}
	case name == "":
		return named[0], nil
	}
	for _, k := range named {
		if k.Name() == name {
			return k, nil
		}
	}
	return keys.Key{}, &refusedError{
		why: fmt.Sprintf("the keys folder holds no key named %s: it holds %s", name, strings.Join(names, ", ")),
		fix: "ledger encrypt on --key NAME, naming one of them",
	}
}

// withFilter is the record's attributes, at root, with the filter's lines
// added beside those there, as the union lines (D121).
func withFilter(root string) (file, error) {
	there, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(attributes.File)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return file{}, err
	}
	return file{attributes.File, attributes.With(there, filter.Attributes())}, nil
}

// ensureOffCommitted refuses turning encryption on while HEAD's settings
// keep the record encrypted, as where ledger encrypt off is staged and not
// committed: the record's lines would keep the ciphertext HEAD holds, under
// project keys the new ring lacks, so no access file would open them. HEAD's
// settings that don't parse are refused too, as they may keep it encrypted.
func ensureOffCommitted(ctx context.Context, repo git.Repo) error {
	head, ok, err := repo.Commit(ctx, "HEAD")
	if err != nil || !ok {
		return err
	}
	tree, err := repo.CommitTree(ctx, head, []string{settings.File}, func(string) bool { return true })
	if err != nil {
		return err
	}
	text, err := tree.ReadFile(settings.File)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	on, _, err := settings.EncryptOf(text)
	if err != nil {
		return &refusedError{
			why: fmt.Sprintf("HEAD's %s doesn't parse, so whether turning encryption off is committed can't be told: %v", settings.File, err),
			fix: fmt.Sprintf("commit %s as it is on disk, then ledger encrypt on", settings.File),
		}
	}
	if !on {
		return nil
	}
	return &refusedError{
		why: fmt.Sprintf("turning encryption off isn't committed: HEAD's %s sets encrypt = true", settings.File),
		fix: fmt.Sprintf("commit what ledger encrypt off staged, then ledger encrypt on; or put encryption back as it was: "+
			"git restore --source=HEAD --staged --worktree %s %s %s && git add --renormalize %s", attributes.File, access.Dir, settings.File, record.Dir),
	}
}

// ensureNoneDeleted refuses a record holding a file git tracks that is gone
// from disk, which staging .ledger/ again would stop at, saying how to
// settle it before running c again.
func ensureNoneDeleted(ctx context.Context, repo git.Repo, c command) error {
	gone, err := repo.Deleted(ctx, []string{record.Dir})
	if err != nil || len(gone) == 0 {
		return err
	}
	files := strings.Join(gone, " ")
	return &refusedError{
		why: fmt.Sprintf("git tracks files of the record gone from disk, which staging %s/ again would stop at: %s", record.Dir, strings.Join(gone, ", ")),
		fix: fmt.Sprintf("restore them with git restore %s, or stage their removal with git rm %s, then %s", files, files, c.name),
	}
}

// newRing is a ring of one new project key, made at made.
func newRing(made time.Time) (crypt.Ring, error) {
	k, err := crypt.NewKey(made)
	if err != nil {
		return crypt.Ring{}, err
	}
	return crypt.NewRing(k)
}

// file is a file's text, and its path from the repository's root.
type file struct {
	path string
	data []byte
}

// ids are the ids of r's keys.
func ids(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

// paths are the paths of files, in order.
func paths(files []file) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}

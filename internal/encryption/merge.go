package encryption

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// rotateMerge is Rotate in a merge under way, of the sides s. It reads each
// side's access from git, HEAD's and the commit the merge joins', never the
// working copies, which may hold git's conflict markers, and keeps of them
// what access.Merged keeps. It writes every access file it keeps afresh,
// locking both sides' rings, as held opens them, and a new project key, and
// each request it keeps; takes out every other access file and request
// there; and stages .ledger/access, which settles any conflict git left
// there (D3vqfn). It refuses a record that isn't encrypted, a file there
// named as no one's access file or request, or of an id the people don't
// list, as reading .ledger/access does; a merge of three or more commits;
// a fault in a side's access files, naming the side; as access.Merged
// refuses; where the keys here open neither side's ring, or one side's
// alone; and where the merge keeps none of the people's access files.
func (a Access) rotateMerge(ctx context.Context, p project.Project, held []age.Identity, s git.Sides) (Changed, error) {
	if err := ensureEncrypted(p); err != nil {
		return Changed{}, err
	}
	if len(s.Others) > 0 {
		many := access.ManyJoined(len(s.Commits()))
		return Changed{}, &refusedError{why: many.Why, fix: many.Fix}
	}
	names, err := accessNames(p)
	if err != nil {
		return Changed{}, err
	}
	people := p.Rules().People
	onDisk := access.Entries(names, people, p.Settings)
	onDisk.Departed = nil // the merge takes them out
	if refused := onDisk.Refused(); len(refused) > 0 {
		return Changed{}, faulty(refused[0])
	}
	m, err := readMerge(ctx, p.Git(a.Git), s, p)
	if err != nil {
		return Changed{}, err
	}
	kept, faults := access.Merged(m.base, m.ours, m.theirs, people)
	if len(faults) > 0 {
		return Changed{}, &refusedError{why: faults[0].Path + " " + faults[0].Why, fix: faults[0].Fix}
	}
	// Before the rings: where the merge keeps services' access alone, no
	// person's key opens both sides, and opening them would refuse the
	// person with a fix only a service could follow.
	if err := ensureKept(current{entries: entriesOf(kept)}); err != nil {
		return Changed{}, err
	}
	ring, err := m.rings(held, people)
	if err != nil {
		return Changed{}, err
	}
	cur, err := a.knowing(ctx, p, held, current{entries: entriesOf(kept), ring: ring})
	if err != nil {
		return Changed{}, err
	}
	ch, done, err := a.relocked(cur, "ledger access rotate")
	if err != nil {
		return Changed{}, err
	}
	for _, e := range cur.entries {
		if e.Request {
			ch.files = append(ch.files, file{e.Path(), e.file.Encode()})
		}
	}
	for _, name := range names {
		if e, ok := access.EntryNamed(name); ok && !slices.ContainsFunc(cur.entries, func(k entry) bool { return k.Entry == e }) {
			ch.removed = append(ch.removed, e.Path())
			done.Dropped = append(done.Dropped, e)
		}
	}
	if err := a.apply(ctx, p, ch); err != nil {
		return Changed{}, err
	}
	done.Merged = true
	return done, nil
}

// ensureKept refuses a merge keeping kept, where none of the people's
// access files is among them: errNoneKept where it keeps none at all, and
// errNoPersonKept where it keeps the services' alone (D9ns72).
func ensureKept(kept current) error {
	switch {
	case len(kept.accessFiles()) == 0:
		return errNoneKept
	case len(kept.personsAccess()) == 0:
		return errNoPersonKept
	}
	return nil
}

// keepOneAgain is the fix of a merge keeping none of the people's access
// files.
const keepOneAgain = "undo the merge with git merge --abort; give one of the people access again on one side, with ledger access add NAME KEY, and commit it; then merge again"

// errNoneKept refuses a rotate in a merge that keeps no access file, as
// each side took away access the other kept: writing none would lock
// everyone out of the record.
var errNoneKept error = &refusedError{
	why: "the merge keeps no access file, as each side took away access the other kept, and writing none would lock everyone out of the record",
	fix: keepOneAgain,
}

// errNoPersonKept refuses a rotate in a merge that keeps the access files
// of services alone, as each side took away access the other kept: writing
// them would lock every person out of the record (D9ns72).
var errNoPersonKept error = &refusedError{
	why: "the merge keeps none of the people's access files, as each side took away access the other kept, and writing the services' alone would lock every person out of the record: " + servicesNoHelp,
	fix: keepOneAgain,
}

// merge is the access of a merge under way's sides, as git holds them,
// each read as access.Held reads it.
type merge struct {
	base, ours, theirs access.Held
}

// readMerge reads the access the sides s hold, as repo holds them, by p's
// people. It refuses as access.Held does, naming the side.
func readMerge(ctx context.Context, repo git.Repo, s git.Sides, p project.Project) (merge, error) {
	trees, err := repo.Trees(ctx, []string{s.Base, s.Ours, s.Theirs}, []string{access.Dir})
	if err != nil {
		return merge{}, err
	}
	held := make([]access.Held, len(trees))
	for i, t := range trees {
		files, err := access.FilesIn(t)
		if err != nil {
			return merge{}, err
		}
		var faults []access.Fault
		if held[i], faults = files.Held(p.Rules().People, p.Settings); len(faults) > 0 {
			return merge{}, sideFault(sideNames[i], faults[0])
		}
	}
	return merge{base: held[0], ours: held[1], theirs: held[2]}, nil
}

// sideNames name the base, ours and theirs of a merge under way, as git
// does.
var sideNames = [...]string{"the merge base", "HEAD", "MERGE_HEAD"}

// sideFault refuses a rotate in a merge whose side, as git names it, holds
// a file fault finds wrong: it is mended on that side's branch, and the
// merge made again.
func sideFault(side string, fault access.Fault) error {
	return &refusedError{
		why: fmt.Sprintf("%s, as %s holds it, %s", fault.Path, side, fault.Why),
		fix: "undo the merge with git merge --abort; on the branch that holds it, " + fault.Fix + ", and commit it; then merge again",
	}
}

// rings is the ring both sides of m lock, ours and theirs merged, as a key
// of held opens each side's access files: a side kept plain locks none. It
// refuses where held opens neither side's ring, or one side's and not the
// other's, naming those of people who hold access on both; and a ring that
// fails to open, naming its side.
func (m merge) rings(held []age.Identity, people record.People) (crypt.Ring, error) {
	ours, err := ringOf(entriesOf(m.ours), held)
	if err != nil {
		return crypt.Ring{}, fmt.Errorf("%s's %w", sideNames[1], err)
	}
	theirs, err := ringOf(entriesOf(m.theirs), held)
	if err != nil {
		return crypt.Ring{}, fmt.Errorf("%s's %w", sideNames[2], err)
	}
	both, err := ours.Merge(theirs)
	switch {
	case err != nil:
		return crypt.Ring{}, err
	case len(both.Keys()) == 0:
		return crypt.Ring{}, notOpened("the keys here open neither side's ring", m.onBoth(people))
	case locksRing(m.ours) && len(ours.Keys()) == 0:
		return crypt.Ring{}, notOpened("the keys here open the ring MERGE_HEAD's access files lock, and not HEAD's", m.onBoth(people))
	case locksRing(m.theirs) && len(theirs.Keys()) == 0:
		return crypt.Ring{}, notOpened("the keys here open the ring HEAD's access files lock, and not MERGE_HEAD's", m.onBoth(people))
	}
	return both, nil
}

// onBoth are the names of the people with an access file locking a ring
// on each side of m that locks one, in order: who can open both.
func (m merge) onBoth(people record.People) []string {
	var out []string
	for _, n := range people.Persons() {
		e := access.Entry{Holder: record.Holder(n.ID)}
		if locksFor(m.ours, e) && locksFor(m.theirs, e) {
			out = append(out, n.Name)
		}
	}
	return out
}

// locksFor reports whether h's access file e locks a ring, or h locks none,
// as a side kept plain doesn't.
func locksFor(h access.Held, e access.Entry) bool {
	return !locksRing(h) || h[e].HasRing()
}

// locksRing reports whether any of h's access files locks a ring.
func locksRing(h access.Held) bool {
	return slices.ContainsFunc(slices.Collect(maps.Values(h)), access.File.HasRing)
}

// notOpened refuses a rotate in a merge whose sides' rings the keys here
// don't both open, as opened says, naming those who hold access on both,
// both.
func notOpened(opened string, both []string) error {
	fix := "undo the merge here with git merge --abort, and leave it to someone whose key opens both sides' rings"
	if len(both) > 0 {
		fix = "undo the merge here with git merge --abort, and leave it to someone with access on both sides: " + record.OrList(both)
	}
	return &refusedError{why: opened + ", and a rotate in a merge locks both sides' rings", fix: fix}
}

// entriesOf are h's entries, each with its file, in the order of their
// names.
func entriesOf(h access.Held) []entry {
	out := make([]entry, 0, len(h))
	for e, f := range h {
		out = append(out, entry{Entry: e, file: f})
	}
	slices.SortFunc(out, func(x, y entry) int { return strings.Compare(x.Name(), y.Name()) })
	return out
}

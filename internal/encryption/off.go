package encryption

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Disabler turns encryption off for a project's record (D103).
type Disabler struct {
	Git      git.Runner
	Reopener Reopener
}

// Disabled is what Disable did, staged and left to commit.
type Disabled struct {
	// CheckedOut are the files it checked out again, opened, by path from
	// the repository's root, before it staged them plain.
	CheckedOut []string
	// Cut are the access files it cut to their public keys, by name, kept
	// so that turning encryption on again locks the new ring for each.
	Cut []string
}

// Disable turns encryption off for p's record (D103). It refuses a record
// not encrypted, attributes that aren't as encrypt on wrote them, a file in
// .ledger/access that isn't an access file, a file of the record a merge
// left unmerged, and one git tracks that is gone from disk, writing
// nothing. Then it checks out again what a checkout left sealed that a key
// here opens, as the Reopener does with keys, and refuses a record still
// holding lines a checkout left sealed, so ciphertext is never stored as
// plain text, and one another command is reopening. Then
// it removes the record's attributes and stages that, cuts each access file
// to its public key, stages .ledger/ again, which git now stores as it is
// on disk, plain, and last sets encrypt to false in the settings and stages
// them. Where any step of those fails, it puts back what it wrote, and the
// index under .ledger/ and the settings, even where it was interrupted, so
// encryption stays on and Disable can be run again. It commits nothing.
// What it checked out again stays checked out, opened, whatever stops it
// after, and Disabled names it with the error.
func (d Disabler) Disable(ctx context.Context, p project.Project, keys Keyring) (Disabled, error) {
	pl, err := d.plan(ctx, p, keys)
	if err != nil {
		return Disabled{CheckedOut: pl.checkedOut}, err
	}
	w, err := begin(ctx, p.Root, p.Git(d.Git), []string{record.Dir, settings.File})
	if err != nil {
		return Disabled{CheckedOut: pl.checkedOut}, err
	}
	if failed := turnOff(ctx, w, pl); failed != nil {
		// An interrupt that stopped it mustn't stop the undoing too.
		failed.undo = w.undo(context.WithoutCancel(ctx))
		return Disabled{CheckedOut: pl.checkedOut}, failed
	}
	return Disabled{CheckedOut: pl.checkedOut, Cut: pl.cut}, nil
}

// encryptOff is ledger encrypt off, as its failures word it.
var encryptOff = command{
	name:  "ledger encrypt off",
	stays: "encryption stays on",
	half:  "encryption may be half off",
	again: "put back what it changed, as git restore --source=HEAD --staged --worktree " + filter.AttributesFile + " " +
		access.Dir + " " + settings.File + " does, then run ledger encrypt off again",
}

// turnOff removes the record's attributes, then cuts each of pl's access
// files, then stages .ledger/ again, plain, then turns the setting off and
// stages it.
func turnOff(ctx context.Context, w *writing, pl offPlan) *stoppedError {
	if err := w.remove(filter.AttributesFile); err != nil {
		return &stoppedError{run: encryptOff, what: "remove " + filter.AttributesFile, err: err, fix: encryptOff.retryFix()}
	}
	// Git stores a file by the attributes on disk, or, where none are
	// there, by those in the index: staged gone, they send nothing through
	// the filter.
	if err := w.repo.Stage(ctx, []string{filter.AttributesFile}); err != nil {
		return &stoppedError{run: encryptOff, what: "stage " + filter.AttributesFile + " removed", err: err, fix: encryptOff.stagingFix()}
	}
	for _, f := range pl.access {
		if err := w.write(f); err != nil {
			return &stoppedError{run: encryptOff, what: "write " + f.path, err: err, fix: encryptOff.retryFix()}
		}
	}
	if err := w.repo.Renormalize(ctx, []string{record.Dir}); err != nil {
		return &stoppedError{run: encryptOff, what: "stage " + record.Dir + "/ plain", err: err, fix: encryptOff.stagingFix()}
	}
	if err := w.write(pl.settings); err != nil {
		return &stoppedError{run: encryptOff, what: "write " + pl.settings.path, err: err, fix: encryptOff.retryFix()}
	}
	if err := w.repo.Stage(ctx, []string{pl.settings.path}); err != nil {
		return &stoppedError{run: encryptOff, what: "stage " + pl.settings.path, err: err, fix: encryptOff.stagingFix()}
	}
	return nil
}

// offPlan is what Disable writes, decided before it writes anything.
type offPlan struct {
	checkedOut []string // the files it checked out again first
	access     []file   // each access file, cut to its public key
	cut        []string // their names
	settings   file     // encrypt turned off
}

// plan plans turning encryption off for p's record, refusing as Disable
// says. A refusal once it has checked files out again gives a plan naming
// them.
func (d Disabler) plan(ctx context.Context, p project.Project, keys Keyring) (offPlan, error) {
	text, s, err := p.CurrentSettings()
	if err != nil {
		return offPlan{}, err
	}
	if !s.Encrypt {
		return offPlan{}, &refusedError{why: fmt.Sprintf("encryption is already off: %s doesn't set encrypt = true", settings.File)}
	}
	turnedOff, err := settings.SetEncryptOff(text)
	if err != nil {
		return offPlan{}, err
	}
	if err := ensureAttributesOwn(p.Root); err != nil {
		return offPlan{}, err
	}
	files, err := readAccess(p.Root)
	if err != nil {
		return offPlan{}, err
	}
	repo := p.Git(d.Git)
	if err := ensureNoneUnmerged(ctx, repo); err != nil {
		return offPlan{}, err
	}
	if err := ensureNoneDeleted(ctx, repo, encryptOff); err != nil {
		return offPlan{}, err
	}
	reopened, err := d.Reopener.Reopen(ctx, p, keys)
	if errors.Is(err, ErrBusy) {
		return offPlan{}, &refusedError{why: ErrBusy.Error(), fix: "once it has finished, run ledger encrypt off again"}
	}
	if err != nil {
		return offPlan{}, err
	}
	if err := ensureOpened(reopened); err != nil {
		return offPlan{checkedOut: reopened.CheckedOut}, err
	}
	pl := offPlan{checkedOut: reopened.CheckedOut, settings: file{settings.File, turnedOff}}
	for _, f := range files {
		pl.access = append(pl.access, file{accessPath(f.name), f.file.Cut().Encode()})
		pl.cut = append(pl.cut, f.name)
	}
	return pl, nil
}

// ensureAttributesOwn refuses a record whose attributes aren't as encrypt
// on wrote them, as off removes them whole.
func ensureAttributesOwn(root string) error {
	there, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(filter.AttributesFile)))
	switch {
	case err == nil && bytes.Equal(there, filter.Attributes()):
		return nil
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}
	return &refusedError{
		why: fmt.Sprintf("%s isn't there as ledger encrypt on wrote it, and encrypt off removes it whole", filter.AttributesFile),
		fix: fmt.Sprintf("put it back with git restore %s, keeping any attributes of your own elsewhere, then ledger encrypt off", filter.AttributesFile),
	}
}

// ensureNoneUnmerged refuses a record a merge left a file of unmerged:
// turning encryption off would store it before the merge is resolved.
func ensureNoneUnmerged(ctx context.Context, repo git.Repo) error {
	all, err := repo.Unmerged(ctx)
	if err != nil {
		return err
	}
	unmerged := slices.DeleteFunc(all, func(p string) bool { return !strings.HasPrefix(p, record.Dir+"/") })
	if len(unmerged) == 0 {
		return nil
	}
	return &refusedError{
		why: fmt.Sprintf("a merge left files of the record unmerged, which turning encryption off would store before the merge is resolved: %s",
			strings.Join(unmerged, ", ")),
		fix: "resolve the merge and commit it, then ledger encrypt off",
	}
}

// ensureOpened refuses a record holding lines a checkout left sealed still,
// once Reopen has checked out what it could, as turning encryption off would
// store them sealed, as plain text.
func ensureOpened(r Reopened) error {
	if len(r.Locked) > 0 {
		return &refusedError{
			why: fmt.Sprintf("the record is locked on this machine: no key here opens lines a checkout left sealed in %s, and turning encryption off would store them sealed",
				strings.Join(r.Locked, ", ")),
			fix: access.GetAccess,
		}
	}
	if len(r.StillSealed) > 0 {
		return &refusedError{
			why: (&StillSealedError{Paths: r.StillSealed}).Error() + ", and turning encryption off would store them sealed",
			fix: filterFindsKeys + "; then run ledger encrypt off again, which checks them out again first",
		}
	}
	if len(r.Edited) > 0 {
		return &refusedError{
			why: fmt.Sprintf("lines a checkout left sealed are still on disk in %s, beside edits of your own, and turning encryption off would store them sealed",
				strings.Join(r.Edited, ", ")),
			fix: byHand(r.Edited) + "; then ledger encrypt off",
		}
	}
	return nil
}

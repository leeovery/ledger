package check

import (
	"context"
	"fmt"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
)

// reader reads what one check judges out of git, through repo, each tree
// opened with keys as the project it is read by says, and each commit at an
// older format read through migrations; and notes the first line, in path
// order, of one that stayed sealed: the record is locked on this machine.
type reader struct {
	repo       git.Repo
	keys       project.Opener
	migrations []migrate.Migration
	lock       project.Lock
}

// opened is t, read out of git at commit, "" for the index, as p reads it.
func (r *reader) opened(ctx context.Context, p project.Project, commit string, t git.Tree) (git.Tree, error) {
	opened, _, err := r.openedAt(ctx, p, commit, t)
	return opened, err
}

// openedAt is opened, and where a line of t stayed sealed, the first.
func (r *reader) openedAt(ctx context.Context, p project.Project, commit string, t git.Tree) (git.Tree, project.Lock, error) {
	opened, lock, err := p.Opened(ctx, r.keys, commit, t)
	r.noteLock(lock)
	return opened, lock, err
}

// current is t, read out of git at commit, opened as p reads it, at the
// format p writes: a commit at an older format read through the
// migrations, in memory, so Ledger never refuses a commit as older (D6ujs8).
// A tree a line of which stayed sealed is as it is, as the migrations can't
// read it, nor a check judge it.
func (r *reader) current(ctx context.Context, p project.Project, commit string, t git.Tree) (git.Tree, error) {
	opened, lock, err := r.openedAt(ctx, p, commit, t)
	if err != nil || lock.Locked() {
		return opened, err
	}
	migrated, err := migrate.Current(r.migrations, p, opened)
	if err != nil {
		return git.Tree{}, fmt.Errorf("read commit %s as format %d: %w", commit, p.Writes(), err)
	}
	return migrated, nil
}

// noteLock notes lock, where it comes before any noted, by path and then
// line, so a check names the first line locked in path order, as every
// other command does, whatever order it read its trees in.
func (r *reader) noteLock(lock project.Lock) {
	if !lock.Locked() {
		return
	}
	if !r.lock.Locked() || lock.File < r.lock.File || lock.File == r.lock.File && lock.Line < r.lock.Line {
		r.lock = lock
	}
}

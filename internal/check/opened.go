package check

import (
	"context"
	"errors"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/renumber"
)

// reader reads what one check judges out of git, through repo, each tree
// opened with keys as the project it is read by says, and notes whether a
// line of one stayed sealed: the record is locked on this machine.
type reader struct {
	repo   git.Repo
	keys   project.Opener
	locked bool
}

// opened is t, read out of git at commit, "" for the index, as p reads it.
func (r *reader) opened(ctx context.Context, p project.Project, commit string, t git.Tree) (git.Tree, error) {
	opened, sealed, err := p.Opened(ctx, r.keys, commit, t)
	r.locked = r.locked || sealed
	return opened, err
}

// textAt is the text renumbering reports on as the commit holds it, as p
// reads it, and whether it could be read: not where the record is locked
// on this machine, which it notes.
func (r *reader) textAt(ctx context.Context, p project.Project, commit string) (git.Tree, bool, error) {
	t, err := renumber.TextAt(ctx, r.repo, r.keys, p, commit)
	if _, locked := errors.AsType[*renumber.LockedError](err); locked {
		r.locked = true
		return git.Tree{}, false, nil
	}
	return t, err == nil, err
}

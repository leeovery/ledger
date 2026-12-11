// Package renumber gives a rebased branch's own entries the next free ids
// after the default branch's, so ids a branch took that the default branch
// took too stop clashing. It rewrites only the log, which it can read
// exactly, and reports the lines of the pages and session files that name
// an id it moved.
package renumber

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
)

// errRebasing is renumber asked for while a rebase is under way, when the
// branch's later commits haven't joined the log yet.
var errRebasing = errors.New("a rebase is under way: resolve a conflict in the log by keeping the default branch's lines first, then the branch's, " +
	"and one in a session file both sides started the same way, leaving out the branch's copy of a heading the default branch's text already has; " +
	"once the rebase has finished, renumber once, over the whole branch")

// Renumberer renumbers a branch's own entries.
type Renumberer struct {
	Git git.Runner
}

// Renumber renumbers the log, as Plan does, against the default branch's
// text HEAD holds, at the newest of the merge bases HEAD has with its refs,
// and reports the lines of the working tree's pages and
// session files that name an id it moved. It runs once a rebase has
// finished, and refuses while one is under way. It holds the log's lock from
// reading the log to writing it; where nothing moves, it writes nothing.
func (r Renumberer) Renumber(ctx context.Context, p project.Project) (Result, error) {
	repo := p.Git(r.Git)
	rebasing, err := repo.Rebasing(ctx)
	if err != nil {
		return Result{}, err
	}
	if rebasing {
		return Result{}, errRebasing
	}
	head, ok, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, errors.New("nothing is committed yet, so there is nothing to renumber")
	}
	d, err := repo.DefaultBranch(ctx)
	if err != nil {
		return Result{}, err
	}
	bases, err := repo.DefaultBases(ctx, d, head)
	if err != nil {
		return Result{}, err
	}
	base, ok, err := repo.DefaultBase(ctx, bases)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{}, fmt.Errorf("HEAD shares no history with the default branch, %s, so there is nothing to renumber against", d.Name)
	}
	tree, err := repo.CommitTree(ctx, base.Commit, []string{project.LogPath, project.SessionsDir}, func(string) bool { return true })
	if err != nil {
		return Result{}, err
	}
	baseLog, err := readOptional(tree, project.LogPath)
	if err != nil {
		return Result{}, err
	}
	var result Result
	err = p.Log().Rewrite(ctx, func(log []byte) ([]byte, error) {
		planned, err := Plan(Input{Rules: p.Rules(), Branch: base.Name, BaseLog: baseLog, Log: log})
		if err != nil || len(planned.Moved) == 0 {
			return log, err
		}
		result = planned
		return planned.Log, nil
	})
	if err != nil || len(result.Moved) == 0 {
		return Result{}, err
	}
	pages, sessions, baseSessions, err := reported(p, tree)
	if err != nil {
		return Result{}, err
	}
	result.Mentions = Report(result.Moved, p.Rules().Kinds.Scanner(), pages, sessions, baseSessions)
	return result, nil
}

// reported are the texts a renumbering reports on: the working tree's pages
// and session files, and the default branch's session files, from base.
func reported(p project.Project, base fs.FS) (pages, sessions, baseSessions Texts, err error) {
	work := p.WorkingTree()
	pages = make(Texts)
	for _, f := range p.Pages() {
		text, err := readOptional(work, f)
		if err != nil {
			return nil, nil, nil, err
		}
		if text != nil {
			pages[f] = text
		}
	}
	if sessions, err = readSessions(work); err != nil {
		return nil, nil, nil, err
	}
	if baseSessions, err = readSessions(base); err != nil {
		return nil, nil, nil, err
	}
	return pages, sessions, baseSessions, nil
}

// readSessions are the session files tree holds.
func readSessions(tree fs.FS) (Texts, error) {
	files, err := project.SessionFiles(tree)
	if err != nil {
		return nil, err
	}
	texts := make(Texts, len(files))
	for _, f := range files {
		if texts[f], err = fs.ReadFile(tree, f); err != nil {
			return nil, err
		}
	}
	return texts, nil
}

// readOptional is f's text in tree; nothing where tree lacks it.
func readOptional(tree fs.FS, f string) ([]byte, error) {
	data, err := fs.ReadFile(tree, f)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

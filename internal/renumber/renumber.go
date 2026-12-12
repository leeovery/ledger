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
	"github.com/leeovery/ledger/internal/record"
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
// and reports the branch's own lines of the working tree's pages and
// session files that name an id it moved. Where the log holds a
// renumbering of HEAD's not yet committed, it finds that again, as Pending
// does, so its moves and questions stand until they're committed. It runs
// once a rebase has finished, and refuses while one is under way. It holds
// the log's lock from reading the log to writing it, and refuses, under it,
// where the record's format isn't the one this Ledger writes; where nothing
// moves, it writes nothing.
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
	base, baseTree, err := defaultText(ctx, repo, p, head)
	if err != nil {
		return Result{}, err
	}
	baseLog, err := readOptional(baseTree, project.LogPath)
	if err != nil {
		return Result{}, err
	}
	headLog, err := committedLog(ctx, repo, head)
	if err != nil {
		return Result{}, err
	}
	var result Result
	err = p.Writer().Rewrite(ctx, func(log []byte) ([]byte, error) {
		in := Input{Rules: p.Rules(), Branch: base.Name, BaseLog: baseLog, Log: log}
		planned, err := Plan(in)
		if err != nil {
			return log, err
		}
		if len(planned.Moved) == 0 {
			result = Pending(in, headLog)
			return log, nil
		}
		result = planned
		return planned.Log, nil
	})
	if err != nil || len(result.Moved) == 0 {
		return Result{}, err
	}
	result.Mentions, err = Questions(p, result.Moved, p.WorkingTree(), baseTree)
	return result, err
}

// defaultText is the default branch's text renumbering reads, where HEAD,
// head, meets it: the log, the pages and the session files.
func defaultText(ctx context.Context, repo git.Repo, p project.Project, head string) (git.Branch, fs.FS, error) {
	d, err := repo.DefaultBranch(ctx)
	if err != nil {
		return git.Branch{}, nil, err
	}
	bases, err := repo.DefaultBases(ctx, d, head)
	if err != nil {
		return git.Branch{}, nil, err
	}
	base, ok, err := repo.DefaultBase(ctx, bases)
	if err != nil {
		return git.Branch{}, nil, err
	}
	if !ok {
		return git.Branch{}, nil, fmt.Errorf("HEAD shares no history with the default branch, %s, so there is nothing to renumber against", d.Name)
	}
	tree, err := repo.CommitTree(ctx, base.Commit, append([]string{project.LogPath, project.SessionsDir}, p.Pages()...), all)
	return base, tree, err
}

// committedLog is the log as the commit holds it.
func committedLog(ctx context.Context, repo git.Repo, commit string) ([]byte, error) {
	tree, err := repo.CommitTree(ctx, commit, []string{project.LogPath}, all)
	if err != nil {
		return nil, err
	}
	return readOptional(tree, project.LogPath)
}

func all(string) bool { return true }

// Questions are the lines renumbering asks about, as Report finds them:
// the branch's own lines of the project's pages and session files in work,
// against base, the default branch's text, that mention an id moved.
func Questions(p project.Project, moved []record.Renumbered, work, base fs.FS) ([]Change, error) {
	workTexts, err := reported(p, work)
	if err != nil {
		return nil, err
	}
	baseTexts, err := reported(p, base)
	if err != nil {
		return nil, err
	}
	return Report(moved, p.Rules().Kinds.Scanner(), workTexts, baseTexts), nil
}

// reported are the texts a renumbering reports on that tree holds: the
// project's pages and its session files.
func reported(p project.Project, tree fs.FS) (Texts, error) {
	files, err := project.SessionFiles(tree)
	if err != nil {
		return nil, err
	}
	texts := make(Texts)
	for _, f := range append(p.Pages(), files...) {
		text, err := readOptional(tree, f)
		if err != nil {
			return nil, err
		}
		if text != nil {
			texts[f] = text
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

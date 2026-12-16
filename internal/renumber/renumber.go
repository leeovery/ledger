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
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// errRebasing is renumber asked for while a rebase is under way, when the
// branch's later commits haven't joined the log yet.
var errRebasing = errors.New("a rebase is under way: resolve a conflict in the log by keeping the default branch's lines first, then the branch's, " +
	"and one in a session file both sides started the same way, leaving out the branch's copy of a heading the default branch's text already has; " +
	"once the rebase has finished, renumber once, over the whole branch")

// Renumberer renumbers a branch's own entries.
type Renumberer struct {
	Git git.Runner
	// Keys opens what the machine's keys open of a record kept encrypted, as
	// it is read out of git: one keyring for the process, given once the
	// project is open. A record kept plain never asks it.
	Keys project.Opener
}

// LockedError is a record renumber can't read: what git holds of it keeps a
// line that no key on this machine opens, so the record is locked here.
type LockedError struct {
	Lock project.Lock // the first such line
}

func (e *LockedError) Error() string {
	return project.LockedHere + ", so renumber can't read what git holds of it: " + e.Lock.Where()
}

// Fix is how the machine gets a key that opens the record.
func (*LockedError) Fix() string { return access.GetAccess }

// Renumber renumbers the log, as Plan does, against the default branch's
// text HEAD holds, at the newest of the merge bases HEAD has with its refs,
// and reports the branch's own lines of HEAD's pages and session files, as
// committed, that name an id it moved: a line written since, such as the
// note of the moves, isn't asked about. Where the log holds a
// renumbering of HEAD's not yet committed, it finds that again, as Pending
// does, so its moves and questions stand until they're committed. It runs
// once a rebase has finished, and refuses while one is under way. It refuses
// a record of a format other than this Ledger's first, before reading git,
// whatever git's state. It holds
// the log's lock from reading the log to writing it, and refuses, under it,
// where the record's format isn't the one this Ledger writes; where nothing
// moves, it writes nothing. On the default branch with no remote, nothing
// is a branch's own, so it moves nothing; where git names no default
// branch, it refuses. What it reads out of git of a record kept encrypted
// is opened with r.Keys, and where a line of it stays sealed, it refuses,
// its error a *LockedError.
func (r Renumberer) Renumber(ctx context.Context, p project.Project) (Result, error) {
	if err := p.Writable(); err != nil {
		return Result{}, err
	}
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
	base, baseTree, ok, err := defaultText(ctx, repo, r.Keys, p, head)
	if err != nil || !ok {
		return Result{}, err
	}
	baseLog, err := readOptional(baseTree, project.LogPath)
	if err != nil {
		return Result{}, err
	}
	headLog, err := committedLog(ctx, repo, r.Keys, p, head)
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
	headText, err := TextAt(ctx, repo, r.Keys, p, head)
	if err != nil {
		return Result{}, err
	}
	result.Mentions, err = Questions(p, result.Moved, headText, baseTree)
	return result, err
}

// TextAt is the text renumbering reports on as the commit holds it: the
// log, the session files and the pages, reading no other file it lists but
// the settings, opened with keys as p and those settings say. Where a line
// of it stays sealed, it refuses, its error a *LockedError.
func TextAt(ctx context.Context, repo git.Repo, keys project.Opener, p project.Project, commit string) (git.Tree, error) {
	pages := p.Pages()
	reported := func(f string) bool {
		return f == settings.File || f == project.LogPath || strings.HasPrefix(f, project.SessionsDir+"/") || pages.Holds(f)
	}
	t, err := repo.CommitTree(ctx, commit, append([]string{settings.File, project.LogPath, project.SessionsDir}, pages.Under()...), reported)
	if err != nil {
		return git.Tree{}, err
	}
	return opened(ctx, keys, p, commit, t)
}

// opened is t, read out of git at commit, as p reads it with keys,
// refusing it where p is locked.
func opened(ctx context.Context, keys project.Opener, p project.Project, commit string, t git.Tree) (git.Tree, error) {
	t, lock, err := p.Opened(ctx, keys, commit, t)
	if err == nil && lock.Locked() {
		return git.Tree{}, &LockedError{Lock: lock}
	}
	return t, err
}

// defaultText is the default branch's text renumbering reads, where HEAD,
// head, meets it: the log, the pages and the session files; and whether
// there is any. There is none where the default branch has no ref but
// what's checked out, as on it with no remote: no entry is a branch's own.
// Where git names no default branch, it refuses, as EnsureDefaultBranch
// does, rather than find nothing to renumber.
func defaultText(ctx context.Context, repo git.Repo, keys project.Opener, p project.Project, head string) (git.Branch, git.Tree, bool, error) {
	d, err := repo.DefaultBranch(ctx)
	if err != nil {
		return git.Branch{}, git.Tree{}, false, err
	}
	if len(d.Refs) == 0 {
		return git.Branch{}, git.Tree{}, false, repo.EnsureDefaultBranch(ctx)
	}
	bases, err := repo.DefaultBases(ctx, d, head)
	if err != nil {
		return git.Branch{}, git.Tree{}, false, err
	}
	base, ok, err := repo.DefaultBase(ctx, bases)
	if err != nil {
		return git.Branch{}, git.Tree{}, false, err
	}
	if !ok {
		return git.Branch{}, git.Tree{}, false, fmt.Errorf("HEAD shares no history with the default branch, %s, so there is nothing to renumber against", d.Name)
	}
	tree, err := TextAt(ctx, repo, keys, p, base.Commit)
	return base, tree, true, err
}

// committedLog is the log as the commit holds it, opened with keys as p and
// the commit's settings say.
func committedLog(ctx context.Context, repo git.Repo, keys project.Opener, p project.Project, commit string) ([]byte, error) {
	tree, err := repo.CommitTree(ctx, commit, []string{settings.File, project.LogPath}, all)
	if err != nil {
		return nil, err
	}
	if tree, err = opened(ctx, keys, p, commit, tree); err != nil {
		return nil, err
	}
	return readOptional(tree, project.LogPath)
}

func all(string) bool { return true }

// Questions are the lines renumbering asks about, as Report finds them:
// the branch's own lines of the project's pages and session files in work,
// against base, the default branch's text, that mention an id moved.
// A line the project's working tree no longer holds as head has it, as one
// fixed since, isn't asked about again.
func Questions(p project.Project, moved []record.Renumbered, head, base project.Tree) ([]Change, error) {
	headTexts, err := reported(p, head)
	if err != nil {
		return nil, err
	}
	baseTexts, err := reported(p, base)
	if err != nil {
		return nil, err
	}
	return stillThere(Report(moved, p.Rules().Kinds.Scanner(), headTexts, baseTexts), headTexts, p.WorkingTree()), nil
}

// stillThere are the changes whose line the file in now, the working
// tree, still holds as head has it, its ending aside, as many times as head
// does: a line fixed since, or a file gone, isn't asked about again.
func stillThere(changes []Change, head Texts, now fs.FS) []Change {
	return slices.DeleteFunc(changes, func(c Change) bool {
		lines := trimmedLines(head[c.File])
		text, err := fs.ReadFile(now, c.File)
		line := lines[c.Line-1]
		return err != nil || count(trimmedLines(text), line) < count(lines, line)
	})
}

// trimmedLines are text's lines, each without its ending.
func trimmedLines(text []byte) []string {
	var lines []string
	for line := range strings.Lines(string(text)) {
		lines = append(lines, strings.TrimRight(line, "\r\n"))
	}
	return lines
}

// count is how many of lines are line.
func count(lines []string, line string) int {
	n := 0
	for _, l := range lines {
		if l == line {
			n++
		}
	}
	return n
}

// reported are the texts a renumbering reports on that tree holds: the
// project's pages and its session files, each by the path of the file
// holding it, a page that is a link by its target.
func reported(p project.Project, tree project.Tree) (Texts, error) {
	files, err := project.SessionFiles(tree)
	if err != nil {
		return nil, err
	}
	texts := make(Texts)
	for _, f := range append(p.Pages().In(tree), files...) {
		text, err := readOptional(tree, f)
		if err != nil {
			return nil, err
		}
		if text != nil {
			texts[tree.Target(f)] = text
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

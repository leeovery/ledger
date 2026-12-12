package claudehooks

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// toolUse is what Claude Code gives a PreToolUse hook on stdin, as far as
// the guard reads it.
type toolUse struct {
	Cwd       string    `json:"cwd"`
	ToolInput toolInput `json:"tool_input"`
}

type toolInput struct {
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"` // NotebookEdit's, in place of file_path
}

// LogIn is the record's log a PreToolUse hook's input says the tool is
// about to write, and whether it names one: a file .ledger/record.jsonl in
// any case, as a disk that ignores case reads it, its path cleaned and,
// where it is relative, read from the session's folder. Input it can't read
// names none; what it never reads, such as a broken surrogate in a file's
// content or a name given twice, never stops it reading the path.
func LogIn(input []byte) (string, bool) {
	var use toolUse
	if err := json.Unmarshal(input, &use, jsontext.AllowInvalidUTF8(true), jsontext.AllowDuplicateNames(true)); err != nil {
		return "", false
	}
	p := cmp.Or(use.ToolInput.FilePath, use.ToolInput.NotebookPath)
	if p == "" {
		return "", false
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(use.Cwd, p)
	}
	p = filepath.Clean(p)
	slashed, log := strings.ToLower(filepath.ToSlash(p)), strings.ToLower(project.LogPath)
	return p, slashed == log || strings.HasSuffix(slashed, "/"+log)
}

// Guard decides whether the guard hook blocks a tool, for a Ledger that
// writes the record's format Format.
type Guard struct {
	Git    git.Runner
	Format int
}

// Blocks reports whether a PreToolUse hook's input is a tool about to write
// a record's log, which only ledger add writes. It lets the write through
// where the log is being mended by hand in its repository. Input it can't
// read, and a repository it can't look into, block nothing, so the guard's
// own trouble never blocks a tool.
func (g Guard) Blocks(ctx context.Context, input []byte) bool {
	log, ok := LogIn(input)
	if !ok {
		return false
	}
	mending, err := g.mending(ctx, filepath.Dir(filepath.Dir(log)))
	return err == nil && !mending
}

// mending reports whether the log of the repository at root is being
// mended by hand: a rebase, a merge, a cherry-pick or a revert is under way,
// the index holds the log unmerged, or the log doesn't load. A log that
// fails on two entries with one id isn't, as ledger renumber mends that;
// replaying stops at a log's first failure, so that's the one judged.
func (g Guard) mending(ctx context.Context, root string) (bool, error) {
	p, err := project.Open(ctx, git.Repo{Runner: g.Git, Dir: root}, g.Format)
	if err != nil {
		return false, err
	}
	repo := p.Git(g.Git)
	for _, under := range []func() (bool, error){
		func() (bool, error) { return repo.Rebasing(ctx) },
		func() (bool, error) { return anyOf(ctx, repo, "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD") },
		func() (bool, error) { return unmerged(ctx, repo) },
		func() (bool, error) { return broken(ctx, p), nil },
	} {
		if yes, err := under(); yes || err != nil {
			return yes, err
		}
	}
	return false, nil
}

// anyOf reports whether any of these refs resolves to a commit: each is one
// git keeps while a merge, a cherry-pick or a revert waits on a person.
func anyOf(ctx context.Context, repo git.Repo, refs ...string) (bool, error) {
	for _, ref := range refs {
		if _, ok, err := repo.Commit(ctx, ref); ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

// unmerged reports whether the index holds the log unmerged, as git merge
// --squash and git stash pop leave a conflict, with no ref to say so.
func unmerged(ctx context.Context, repo git.Repo) (bool, error) {
	paths, err := repo.Unmerged(ctx)
	return slices.Contains(paths, project.LogPath), err
}

// broken reports whether the log doesn't load, for any reason but two
// entries with one id.
func broken(ctx context.Context, p project.Project) bool {
	_, err := p.Loader().Load(ctx)
	_, duplicate := errors.AsType[*record.DuplicateIDError](err)
	return err != nil && !duplicate
}

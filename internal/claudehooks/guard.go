package claudehooks

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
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

// ErrAddOnly is why the guard refuses a write to the record's log.
var ErrAddOnly = errors.New("the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit " + project.LogPath)

// Refusal is why the guard hook refuses a tool, where a PreToolUse hook's
// input is a tool about to write a record's log, which only ledger add
// writes: ErrAddOnly, or for a record of a newer format, to upgrade Ledger
// first. It is nil where the guard lets the write through. Input it can't
// read is refused nothing.
func (g Guard) Refusal(ctx context.Context, input []byte) error {
	log, ok := LogIn(input)
	if !ok {
		return nil
	}
	through, newer := g.letsThrough(ctx, filepath.Dir(filepath.Dir(log)))
	switch {
	case through:
		return nil
	case newer > 0:
		return fmt.Errorf("the record is written only by ledger add, never by editing %s, and it is format %d, newer than this Ledger, "+
			"which can't add to it: upgrade Ledger, then use ledger add", project.LogPath, newer)
	}
	return ErrAddOnly
}

// letsThrough reports whether the guard lets a write to the log of the
// repository at root through, and gives the record's format where it is
// newer than this Ledger's, 0 where it isn't. It lets it through where the
// log is being mended by hand: a rebase, a merge, a cherry-pick or a revert
// is under way, the index holds the log unmerged, or the log doesn't load.
// A log that fails on two entries with one id isn't, as ledger renumber
// mends that; replaying stops at a log's first failure, so that's the one
// judged. A record of a newer format, which only a newer Ledger reads, is
// taken as one that loads. It lets it through, too, where it can't look
// into the repository, so the guard's own trouble never blocks a tool.
func (g Guard) letsThrough(ctx context.Context, root string) (through bool, newer int) {
	at := git.Repo{Runner: g.Git, Dir: root}
	p, err := project.Open(ctx, at, g.Format)
	if n, isNewer := errors.AsType[*project.NewerFormatError](err); isNewer {
		newer = n.Format
		p, err = project.Locate(ctx, at, g.Format)
	}
	if err != nil {
		return true, 0
	}
	repo := p.Git(g.Git)
	for _, under := range []func() (bool, error){
		func() (bool, error) { return repo.Rebasing(ctx) },
		func() (bool, error) { return anyOf(ctx, repo, "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD") },
		func() (bool, error) { return unmerged(ctx, repo) },
		func() (bool, error) { return newer == 0 && broken(ctx, p), nil },
	} {
		if yes, err := under(); yes || err != nil {
			return true, newer
		}
	}
	return false, newer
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

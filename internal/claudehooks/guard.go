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

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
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
	// Keys is the machine's keys, for the project p, which open a record kept
	// encrypted; nil takes every record as plain.
	Keys func(p project.Project) project.Opener
}

// LockedError is an edit of a log refused as the record is locked on the
// machine: a line of the log no key here opens.
type LockedError struct {
	Lock project.Lock // the log's first such line
	// Older is whether the record is at a format older than this Ledger
	// writes, which the machine can't migrate, nor join until it is.
	Older bool
}

func (e *LockedError) Error() string {
	return fmt.Sprintf("the record is written only by ledger add, never by editing %s, and %s: %s",
		project.LogPath, project.LockedHere, e.Lock.Where())
}

// Fix is how the machine gets a key that opens the record: for a record at
// an older format, once someone with access migrates it.
func (e *LockedError) Fix() string {
	if e.Older {
		return project.MigrationWaits
	}
	return access.GetAccess
}

// ErrAddOnly is why the guard refuses a write to the record's log.
var ErrAddOnly = errors.New("the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit " + project.LogPath)

// Refusal is why the guard hook refuses a tool, where a PreToolUse hook's
// input is a tool about to write a record's log, which only ledger add
// writes: ErrAddOnly; for a record of a newer format, to upgrade Ledger
// first; or for a log locked on the machine, a *LockedError. It is nil where
// the guard lets the write through. Input it can't read is refused nothing.
func (g Guard) Refusal(ctx context.Context, input []byte) error {
	log, ok := LogIn(input)
	if !ok {
		return nil
	}
	v := g.judge(ctx, filepath.Dir(filepath.Dir(log)))
	switch {
	case v.through:
		return nil
	case v.newer > 0:
		return fmt.Errorf("the record is written only by ledger add, never by editing %s, and it is format %d, newer than this Ledger, "+
			"which can't add to it: upgrade Ledger, then use ledger add", project.LogPath, v.newer)
	case v.lock.Locked():
		return &LockedError{Lock: v.lock, Older: v.older}
	}
	return ErrAddOnly
}

// verdict is what the guard makes of a write to a log: whether it lets it
// through, and, where it doesn't, the record's format where it is newer
// than this Ledger's, else 0, and where the log is locked on the machine,
// and whether the record is at an older format.
type verdict struct {
	through bool
	newer   int
	lock    project.Lock
	older   bool
}

// judge is the guard's verdict on a write to the log of the repository at
// root. It lets it through where the log is being mended by hand: a rebase,
// a merge, a cherry-pick or a revert is under way, the index holds the log
// unmerged, or the log doesn't load, two entries with one id among the
// reasons, as a clash is mended by hand (D121). A log locked on the
// machine, holding a line no key here opens, isn't: it can't be read to be
// mended, nor written but by ledger add, once the machine has access. A
// record of a newer format, which only a newer Ledger reads, is taken as
// one that loads. It lets it through, too, where it can't look into the
// repository, so the guard's own trouble never blocks a tool.
func (g Guard) judge(ctx context.Context, root string) verdict {
	at := git.Repo{Runner: g.Git, Dir: root}
	p, err := project.Open(ctx, at, g.Format)
	newer := 0
	if n, isNewer := errors.AsType[*project.NewerFormatError](err); isNewer {
		newer = n.Format
		p, err = project.Locate(ctx, at, g.Format)
	}
	if err != nil {
		return verdict{through: true}
	}
	if mending, err := mendingByHand(ctx, p.Git(g.Git)); mending || err != nil {
		return verdict{through: true}
	}
	if newer > 0 {
		return verdict{newer: newer}
	}
	keys := g.keysFor(p)
	lock, err := logLock(ctx, p, keys)
	switch {
	case err != nil:
		return verdict{through: true}
	case lock.Locked():
		return verdict{lock: lock, older: p.Settings.Format < g.Format}
	}
	if keys != nil {
		p = p.WithKeys(keys)
	}
	return verdict{through: broken(ctx, p)}
}

// mendingByHand reports whether the repository is in the middle of what a
// person mends the log by hand in: a rebase, a merge, a cherry-pick or a
// revert under way, or the index holding the log unmerged.
func mendingByHand(ctx context.Context, repo git.Repo) (bool, error) {
	for _, under := range []func() (bool, error){
		func() (bool, error) { return repo.Rebasing(ctx) },
		func() (bool, error) { return anyOf(ctx, repo, "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD") },
		func() (bool, error) { return unmerged(ctx, repo) },
	} {
		if yes, err := under(); yes || err != nil {
			return yes, err
		}
	}
	return false, nil
}

// keysFor is the machine's keys for p, where g knows them; nil where it
// doesn't.
func (g Guard) keysFor(p project.Project) project.Opener {
	if g.Keys == nil {
		return nil
	}
	return g.Keys(p)
}

// logLock is where p's log is locked on the machine whose keys are keys;
// none where they aren't known.
func logLock(ctx context.Context, p project.Project, keys project.Opener) (project.Lock, error) {
	if keys == nil {
		return project.Lock{}, nil
	}
	return p.LogLock(ctx, keys)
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

// broken reports whether the log doesn't load: read with the keys p holds,
// where it holds them, so a log left sealed under a key the machine holds
// loads.
func broken(ctx context.Context, p project.Project) bool {
	_, err := p.Loader().Load(ctx)
	return err != nil
}

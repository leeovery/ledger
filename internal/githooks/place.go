package githooks

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
)

// Place is where git runs a repository's hooks from.
type Place struct {
	Root      string // the checkout's root
	HooksPath string // core.hooksPath as git holds it; "" where unset or empty
	Set       bool   // core.hooksPath is set
	// Dir is the folder git runs hooks from, as a whole path: the one
	// core.hooksPath names, or git's own hooks folder in the git directory,
	// which every worktree shares. It is "" where core.hooksPath is set but
	// empty, as git then runs no hooks.
	Dir string
	// LFS is the repository using Git LFS, so its pre-push must run Git
	// LFS's: as usesLFS reads it.
	LFS bool
	// LFSInstalled is git-lfs there for git to run, asked only where the
	// repository uses Git LFS, or git's pre-push runs it.
	LFSInstalled bool
}

// Locate finds where git runs the hooks of the repository whose checkout's
// root is repo.Dir.
func Locate(ctx context.Context, repo git.Repo) (Place, error) {
	path, set, err := repo.HooksPath(ctx)
	if err != nil {
		return Place{}, err
	}
	p := Place{Root: repo.Dir, HooksPath: path, Set: set}
	if p.none() {
		return p, nil // git can't name a hooks folder for an empty core.hooksPath
	}
	if p.Dir, err = repo.HooksDir(ctx); err != nil {
		return Place{}, err
	}
	p.LFS = usesLFS(p.Root, p.Dir)
	if p.LFS || p.prePushRunsLFS() {
		if p.LFSInstalled, err = repo.LFSInstalled(ctx); err != nil {
			return Place{}, err
		}
	}
	return p, nil
}

// prePushRunsLFS reports whether the pre-push git runs runs Git LFS's:
// LFS's own, or Ledger's running it.
func (p Place) prePushRunsLFS() bool {
	script, err := os.ReadFile(filepath.Join(p.Dir, PrePush))
	call, ok := ParseHook(PrePush, script)
	return err == nil && (ok && call.LFS || IsLFSStock(PrePush, script))
}

// usesLFS reports whether the repository at root uses Git LFS: its
// .gitattributes files something by filter=lfs, or git lfs install's own
// post-checkout, post-commit or post-merge is in dir, the hooks folder.
// A filter in the person's own git config says nothing: most machines
// with Git LFS installed have one.
func usesLFS(root, dir string) bool {
	if attributes, err := os.ReadFile(filepath.Join(root, ".gitattributes")); err == nil {
		for line := range strings.Lines(string(attributes)) {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && slices.Contains(strings.Fields(line), "filter=lfs") {
				return true
			}
		}
	}
	for _, name := range []string{"post-checkout", "post-commit", "post-merge"} {
		if script, err := os.ReadFile(filepath.Join(dir, name)); err == nil && IsLFSStock(name, script) {
			return true
		}
	}
	return false
}

// none reports whether git runs no hooks: core.hooksPath is set, but empty.
func (p Place) none() bool {
	return p.Set && p.HooksPath == ""
}

// Ledgers reports whether Ledger's hooks go in Dir: git's own hooks folder,
// core.hooksPath being unset. Where it is set, the hooks are the project's
// own.
func (p Place) Ledgers() bool {
	return !p.Set
}

// Shown is a path on disk as Ledger shows it: from the root, where it is
// inside it.
func (p Place) Shown(path string) string {
	return Shown(p.Root, path)
}

// Shown is a path on disk as Ledger shows it: from root, the repository's,
// where it is inside it; else, and for the root itself, whole.
func Shown(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(rel)
}

// inWorkingTree reports whether git runs hooks from a folder in the working
// tree, where a reset to before they existed takes them away.
func (p Place) inWorkingTree() bool {
	return p.Set && p.inTree(p.Dir)
}

// inTree reports whether path, on disk, is in the working tree: the root
// itself, or below it, outside git's own folder. It is judged from the
// path, never from how Shown words it.
func (p Place) inTree(path string) bool {
	rel, err := filepath.Rel(p.Root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel != ".git" && !strings.HasPrefix(rel, ".git/")
}

// source is the file to change so the hook of the name git runs from Dir
// calls Ledger: the hook itself, but where husky v9 makes it, a runner in a
// folder named _, the hook of that name in husky's folder above, which the
// runner runs. Git running hooks from .husky/_ is husky's, whether or not
// husky has made the runners there yet, as in a fresh clone.
func (p Place) source(name string) string {
	hook := filepath.Join(p.Dir, name)
	if filepath.Base(p.Dir) != "_" {
		return hook
	}
	above := filepath.Join(filepath.Dir(p.Dir), name)
	if filepath.Base(filepath.Dir(p.Dir)) == ".husky" {
		return above
	}
	if script, err := os.ReadFile(hook); err == nil && runsHusky(script) {
		return above
	}
	return hook
}

// runsHusky reports whether a hook is one husky v9 writes: a line sourcing
// h, the runner husky writes beside it.
func runsHusky(script []byte) bool {
	for line := range strings.Lines(string(script)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, `. "`) && strings.HasSuffix(line, `/h"`) {
			return true
		}
	}
	return false
}

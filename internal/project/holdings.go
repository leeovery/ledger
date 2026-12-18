package project

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
)

// Tree is a tree of the repository's files, from its root, as a subject
// holds them: what the index or a commit holds, or what git sees in the
// working tree.
type Tree interface {
	fs.FS
	// Files are the paths of the regular files it lists, links to one
	// among them, in order: those pages are matched against.
	Files() []string
	// Holds reports whether it holds a file, a link or a submodule at p, a
	// path from the repository's root, or a folder holding one.
	Holds(p string) bool
	// Links are the links it lists that git.Follow doesn't follow to a
	// file it lists, and where each leads, in order.
	Links() []git.Link
	// Target is the path of the file it holds at p: where the link at p
	// leads, or p itself.
	Target(p string) string
}

// SeenWorkingTree is the working tree, listing what git sees there under
// paths, each from the repository's root, "." for all of it: what it
// tracks and what it doesn't that it doesn't ignore, there now, so what
// the index would hold once added. It looks on disk at the files want
// accepts: its Files are those that are regular files, and links git.Follow
// follows to one git sees, read through the link; a folder listed is a
// submodule, or a repository inside not yet added. Any other file listed it
// holds as git lists it, unlooked at, so one tracked and since deleted is
// held still.
func (p Project) SeenWorkingTree(ctx context.Context, r git.Runner, paths []string, want func(string) bool) (Tree, error) {
	listed, err := p.Git(r).WorkingFiles(ctx, paths)
	if err != nil {
		return nil, err
	}
	t := listedTree{FS: p.WorkingTree(), held: make(map[string]bool)}
	var links []string
	for _, f := range listed {
		if !want(f) {
			t.held[f] = false
			continue
		}
		info, err := os.Lstat(p.onDisk(f))
		if errors.Is(err, fs.ErrNotExist) {
			continue // tracked, and since deleted
		}
		if err != nil {
			return nil, err
		}
		t.held[f] = info.IsDir()
		switch {
		case info.Mode().IsRegular():
			t.files = append(t.files, f)
		case info.Mode().Type() == fs.ModeSymlink:
			links = append(links, f)
		}
	}
	followed, err := git.Follow(ctx, links, seen{p: p, r: r})
	if err != nil {
		return nil, err
	}
	t.through = followed.Through
	t.links = slices.SortedFunc(slices.Values(followed.Links), func(a, b git.Link) int { return strings.Compare(a.Path, b.Path) })
	for link := range followed.Through {
		t.files = append(t.files, link)
	}
	slices.Sort(t.files)
	return t, nil
}

// onDisk is the path on disk of f, a path from the repository's root.
func (p Project) onDisk(f string) string {
	return filepath.Join(p.Root, filepath.FromSlash(f))
}

// seen is a git.Lookup of what git sees in the working tree, each path's
// entry as it is on disk.
type seen struct {
	p Project
	r git.Runner
}

func (s seen) Look(ctx context.Context, paths []string) (map[string]git.Entry, error) {
	listed, err := s.p.Git(s.r).WorkingFiles(ctx, paths)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]git.Entry)
	for _, p := range paths {
		if slices.ContainsFunc(listed, func(f string) bool { return strings.HasPrefix(f, p+"/") }) {
			entries[p] = git.EntryFolder
			continue
		}
		if !slices.Contains(listed, p) {
			continue
		}
		info, err := os.Lstat(s.p.onDisk(p))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case info.IsDir():
			entries[p] = git.EntryFolder
		case info.Mode().Type() == fs.ModeSymlink:
			entries[p] = git.EntryLink
		case info.Mode().IsRegular():
			entries[p] = git.EntryFile
		}
	}
	return entries, nil
}

func (s seen) Readlink(_ context.Context, paths []string) (map[string]string, error) {
	targets := make(map[string]string, len(paths))
	for _, p := range paths {
		target, err := os.Readlink(s.p.onDisk(p))
		if err != nil {
			return nil, err
		}
		targets[p] = filepath.ToSlash(target)
	}
	return targets, nil
}

// listedTree is a tree of files on disk, listing what git sees there.
type listedTree struct {
	fs.FS
	files   []string
	held    map[string]bool // every path listed that is there, files, links and submodules, true for a submodule
	links   []git.Link
	through map[string]string // the file each link listed as one leads to, by the link's path
}

func (t listedTree) Files() []string { return t.files }

func (t listedTree) Holds(p string) bool { return git.Holds(t.held, p) }

func (t listedTree) Links() []git.Link { return t.links }

func (t listedTree) Target(p string) string {
	if to, ok := t.through[p]; ok {
		return to
	}
	return p
}

// Listed is the path to list to learn whether a tree holds p, a path from
// the repository's root: the folder at the root it lies in, so a submodule
// it lies inside is listed too, as git lists nothing inside one.
func Listed(p string) string {
	top, _, _ := strings.Cut(p, "/")
	return top
}

// subject is what a check judges, or add writes to: the working tree, the
// index or a commit.
type subject int

const (
	working subject = iota
	index
	commit
)

// Holdings says whether a subject holds a path the record names, and why
// not, worded for the subject: the working tree, as git sees it; the index,
// beside the working tree; or a commit. It is the one judge of whether a
// subject holds a path, links and submodules counted.
type Holdings struct {
	subject subject
	tree    Tree // what the subject holds; nil for a working tree listed as each path is asked about
	p       Project
	git     git.Runner
}

// WorkingHoldings are what the working tree holds: seen, as SeenWorkingTree
// lists it, or nil to list each path as it is asked about.
func (p Project) WorkingHoldings(r git.Runner, seen Tree) Holdings {
	return Holdings{subject: working, tree: seen, p: p, git: r}
}

// IndexHoldings are what the index, tree, holds.
func (p Project) IndexHoldings(r git.Runner, tree Tree) Holdings {
	return Holdings{subject: index, tree: tree, p: p, git: r}
}

// CommitHoldings are what a commit, tree, holds.
func (p Project) CommitHoldings(r git.Runner, tree Tree) Holdings {
	return Holdings{subject: commit, tree: tree, p: p, git: r}
}

// repo is the repository the subject is of.
func (h Holdings) repo() git.Repo {
	return h.p.Git(h.git)
}

// Beside is the working tree as git sees it under paths, where the subject
// is the index, which a file may be in but not yet added; nil for any other
// subject.
func (h Holdings) Beside(ctx context.Context, paths []string) (Tree, error) {
	if h.subject != index {
		return nil, nil
	}
	return h.p.SeenWorkingTree(ctx, h.git, paths, everything)
}

func everything(string) bool { return true }

// Absent is why the subject lacks a file, a link, a submodule, or a folder
// holding one, at path, a path from the repository's root; the zero
// Absence where it holds one.
func (h Holdings) Absent(ctx context.Context, path string) (record.Absence, error) {
	held, err := h.holds(ctx, path)
	if err != nil || held {
		return record.Absence{}, err
	}
	switch h.subject {
	case commit:
		return record.Absence{Words: "is not in this commit", Nowhere: true}, nil
	case index:
		return h.unstaged(ctx, path)
	case working:
	}
	return h.unseen(ctx, path)
}

// Renamed is where git saw each of paths, each from the repository's root,
// renamed to: in what the working tree or the index changes, where it is
// the subject, then in the history tip, the commit the subject builds on,
// ends. A path git saw no rename of, or whose rename's file it saw deleted
// since, is left out.
func (h Holdings) Renamed(ctx context.Context, tip string, paths []string) (map[string]string, error) {
	read := git.UncommittedNone
	switch h.subject {
	case working:
		read = git.UncommittedWorking
	case index:
		read = git.UncommittedStaged
	case commit:
	}
	return h.repo().Renamed(ctx, tip, read, paths)
}

func (h Holdings) holds(ctx context.Context, path string) (bool, error) {
	tree := h.tree
	if tree == nil {
		var err error
		if tree, err = h.p.SeenWorkingTree(ctx, h.git, []string{Listed(path)}, everything); err != nil {
			return false, err
		}
	}
	return tree.Holds(path), nil
}

// unstaged is why the index lacks path, by what the working tree holds
// there.
func (h Holdings) unstaged(ctx context.Context, path string) (record.Absence, error) {
	work, err := h.p.WorkingHoldings(h.git, nil).Absent(ctx, path)
	switch {
	case err != nil:
		return record.Absence{}, err
	case work.Held():
		return record.Absence{Words: "is not in the index: git add " + path}, nil
	case work.Nowhere:
		return record.Absence{Words: "is not in the index", Nowhere: true}, nil
	}
	return work, nil
}

// Unlisted words where target, a path from the repository's root the
// subject doesn't list, lies, as the disk has it, so git is asked nothing
// of it: through a linked folder, inside a submodule, nowhere, a folder, or
// a file the subject lacks.
func (h Holdings) Unlisted(target string) (string, error) {
	within, err := h.p.beyond(target)
	if err != nil || within != "" {
		return within, err
	}
	info, err := os.Lstat(h.p.onDisk(target))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "which isn't there", nil
	case err != nil:
		return "", err
	case info.IsDir():
		return "a folder", nil
	case h.subject == commit:
		return "which isn't in this commit", nil
	case h.subject == index:
		return "which isn't in the index", nil
	case h.subject == working:
	}
	return "which git ignores", nil
}

// beyond is where git won't look for f, a path from the repository's root,
// as the disk has it: "through a linked folder" or "inside a submodule",
// for the first folder above it that is one; "" where git looks.
func (p Project) beyond(f string) (string, error) {
	parts := strings.Split(f, "/")
	for i := 1; i < len(parts); i++ {
		dir := p.onDisk(strings.Join(parts[:i], "/"))
		info, err := os.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "", nil
		case err != nil:
			return "", err
		case info.Mode().Type() == fs.ModeSymlink:
			return "through a linked folder", nil
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return "inside a submodule", nil
		}
	}
	return "", nil
}

// unseen is why git sees nothing at path in the working tree: nothing is
// there, git ignores it, or it is a folder holding nothing git would
// commit.
func (h Holdings) unseen(ctx context.Context, path string) (record.Absence, error) {
	_, err := os.Lstat(h.p.onDisk(path))
	if errors.Is(err, fs.ErrNotExist) {
		return record.Absence{Words: "is not in the working tree", Nowhere: true}, nil
	}
	if err != nil {
		return record.Absence{}, err
	}
	within, err := h.p.beyond(path)
	if err != nil || within != "" {
		return record.Absence{Words: "lies " + within + ", where git doesn't look"}, err
	}
	ignored, err := h.p.Git(h.git).Ignored(ctx, path)
	switch {
	case err != nil:
		return record.Absence{}, err
	case ignored:
		return record.Absence{Words: "is ignored by git, so no commit holds it"}, nil
	}
	return record.Absence{Words: "holds nothing git would commit"}, nil
}

// Package check judges a project's record: its log, its session files and
// its pages, as the working tree, the index or a commit holds them, and
// against the text git already holds. What it finds is a problem, which
// refuses, or a report, which doesn't.
package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Finding is one thing a check found: where, and what.
type Finding struct {
	File    string // from the repository's root; "" where it is about no one file
	Line    int    // from 1; 0 for the file as a whole
	Through string // the page, a link, File was read through as a page; "" where File is the page
	Text    string
}

// Result is what a check found: problems, which refuse, and reports, which
// don't.
type Result struct {
	Problems []Finding
	Reports  []Finding
	// Nothing is a subject holding no settings, and nothing keeping them:
	// there was nothing to check, which the one report says.
	Nothing bool
}

// Refused reports whether the check found a problem.
func (r Result) Refused() bool { return len(r.Problems) > 0 }

// Subject is what a check judges: the working tree, the index, or a commit.
type Subject struct {
	index bool
	rev   string // a commit, as the caller named it
	push  *Push  // the push a commit goes in, where the pre-push hook checks it
	hook  bool   // checked by one of git's hooks, as ledger hook does
}

// Push is one ref a push updates, as git's pre-push hook gives it, and
// the ref on the remote its check holds a commit to. Only Pushes makes
// one, so none is ever unheld by being left unset.
type Push struct {
	local  string // the commit pushed
	remote string // by name or URL
	ref    string // the ref the commit replaces on remote
	tip    string // the commit the remote holds at ref now, zeros where it holds none
	heldAt string // the ref on remote a commit is held to, as heldRef gives it; "" where none is
}

// Pushes are the refs one push to remote updates, as git's pre-push hook
// reads them from git's stdin, each held as heldRef says.
func Pushes(ctx context.Context, repo git.Repo, remote string, updates []githooks.RefUpdate) ([]Push, error) {
	pushes := make([]Push, len(updates))
	for i, u := range updates {
		pushes[i] = Push{local: u.LocalSHA, remote: remote, ref: u.RemoteRef, tip: u.RemoteSHA}
	}
	held, err := heldRef(ctx, repo, remote, pushes)
	if err != nil {
		return nil, err
	}
	for i := range pushes {
		pushes[i].heldAt = held
	}
	return pushes, nil
}

// heldRef is the ref on remote, by name or URL, that a push is held at:
// the default branch's there. Where git names none, it is main, else
// master, where pushes, all of one push, show the remote holds it, so that
// branch is provably there; else "", so no push is held.
func heldRef(ctx context.Context, repo git.Repo, remote string, pushes []Push) (string, error) {
	name, ok, err := repo.DefaultNameOn(ctx, remote)
	switch {
	case err != nil:
		return "", err
	case ok:
		return "refs/heads/" + name, nil
	}
	for _, ref := range []string{"refs/heads/main", "refs/heads/master"} {
		if slices.ContainsFunc(pushes, func(p Push) bool { return p.ref == ref && p.remoteHolds() }) {
			return ref, nil
		}
	}
	return "", nil
}

// Held reports whether the check of p holds its commit to what the remote
// held: where p replaces the ref it is held at, and the remote holds a
// commit there.
func (p Push) Held() bool {
	return p.heldAt != "" && p.ref == p.heldAt && p.remoteHolds()
}

// remoteHolds reports whether the remote holds a commit at p's ref.
func (p Push) remoteHolds() bool {
	return strings.Trim(p.tip, "0") != ""
}

// Local is the commit p pushes.
func (p Push) Local() string { return p.local }

// Subject is what p's commit holds, pushed as p: held to what the remote
// held, where p is held, else judged as the commit alone. A Push Pushes
// didn't make names no commit, and its check is refused.
func (p Push) Subject() Subject {
	return Subject{rev: p.local, push: &p}
}

// errUnmadePush is the check of a push that names no commit, which only a
// Push Pushes didn't make does.
var errUnmadePush = errors.New("a push names no commit to check: check.Pushes makes each push")

// WorkingTree is the checkout's files as they are.
func WorkingTree() Subject { return Subject{} }

// Index is what the next commit holds.
func Index() Subject { return Subject{index: true} }

// Commit is what the commit rev names holds.
func Commit(rev string) Subject { return Subject{rev: rev} }

// ByHook is s checked by one of git's hooks: its reports leave out that
// Ledger can't confirm git's hooks, as the hook running is one of them.
func (s Subject) ByHook() Subject {
	s.hook = true
	return s
}

// isCommit reports whether the subject is a commit, which has no HEAD of its
// own to keep, and no index to be in conflict.
func (s Subject) isCommit() bool { return !s.index && s.rev != "" }

// FromGit reports whether the subject is read from git, the index or a
// commit, which holds the settings it is judged by.
func (s Subject) FromGit() bool { return s.index || s.isCommit() }

// Checker checks a project's record.
type Checker struct {
	Git git.Runner
}

// Check judges what s names in the project p, by the settings s holds: for
// the index or a commit, p need only be located. An index in conflict is the
// one problem it finds, alone. An index or a commit holding no settings has
// nothing to check, which it reports alone, unless what it keeps holds them,
// when their removal is the one problem. Otherwise it finds every problem
// there is, and reports a page past the settings' page_limit, a heading, an
// evidence path or a research report the log names that isn't there, the
// working tree's log renumbered and not yet committed, and git hooks not
// turned on. Where git names no default branch, it says so only in
// refusing two entries with one id, which renumber needs one to mend. While a rebase is under way, it reports two entries with one id
// rather than refusing them. Its error is a failure to look, never a problem
// found.
func (c Checker) Check(ctx context.Context, p project.Project, s Subject) (Result, error) {
	if s.push != nil && s.rev == "" {
		return Result{}, errUnmadePush
	}
	repo := p.Git(c.Git)
	if !s.isCommit() {
		conflicted, err := repo.Unmerged(ctx)
		if err != nil {
			return Result{}, err
		}
		if len(conflicted) > 0 {
			return Result{Problems: []Finding{inConflict(conflicted)}}, nil
		}
	}
	v, ok, err := view(ctx, repo, p, s)
	if err != nil {
		return Result{}, err
	}
	held, err := lineageOf(ctx, repo, v.p.Settings, s, v.tip)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return unset(v, held)
	}
	if held.renumberedLog, err = renumberedLog(v.p, held); err != nil {
		return Result{}, err
	}
	kept, err := keeps(v.tree, held, v.p.Settings)
	if err != nil {
		return Result{}, err
	}
	blank, err := blankLines(v.tree, held)
	if err != nil {
		return Result{}, err
	}
	judged, err := judge(ctx, v)
	if err != nil {
		return Result{}, err
	}
	renumbered, err := renumbering(ctx, repo, v, held, s)
	if err != nil {
		return Result{}, err
	}
	hooks, err := hooksReport(ctx, repo, s)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Problems: slices.Concat(kept, blank, judged.problems),
		Reports:  slices.Concat(judged.reports, renumbered, hooks),
	}, nil
}

// unset is the check of a subject holding no settings: nothing to check,
// unless what it keeps holds them, when removing them is refused.
func unset(v subjectView, held lineage) (Result, error) {
	removed, err := keptBy(v.tree, settings.File, held, ruleFor(settings.File, settings.Settings{}))
	if err != nil {
		return Result{}, err
	}
	if removed != nil {
		return Result{Problems: []Finding{*removed}}, nil
	}
	return Result{Reports: []Finding{{Text: fmt.Sprintf("nothing to check: %s holds no %s", v.what, settings.File)}}, Nothing: true}, nil
}

func inConflict(paths []string) Finding {
	return Finding{Text: fmt.Sprintf("the index has unmerged entries, a conflict in %s: resolve it, then check again",
		strings.Join(paths, ", "))}
}

// subjectView is what a check judges: the subject's files, the project by
// the settings it holds, and the commit it builds on: HEAD for the working
// tree and the index, where there is one, and the commit itself for a
// commit. The working tree and the index may be in a rebase under way.
type subjectView struct {
	repo     git.Repo
	tree     project.Tree
	holdings project.Holdings // what the subject holds, and why not
	p        project.Project
	tip      string
	what     string // the subject, as a finding names it
	rebasing bool
}

// view is the subject's view, and whether it holds settings. The index and
// a commit are read from git, and only what a check reads: .ledger.toml and
// .ledger/, then the pages, the frozen files and the evidence beyond it
// their settings and log name. The working tree is read from disk, what it
// holds being what git sees there, as the index's is what it lists.
func view(ctx context.Context, repo git.Repo, p project.Project, s Subject) (subjectView, bool, error) {
	v, ok, err := filesOf(ctx, repo, p, s)
	v.repo = repo
	if err != nil || !ok || s.isCommit() {
		return v, ok, err
	}
	v.rebasing, err = repo.Rebasing(ctx)
	return v, true, err
}

func filesOf(ctx context.Context, repo git.Repo, p project.Project, s Subject) (subjectView, bool, error) {
	if !s.FromGit() {
		head, _, err := repo.Commit(ctx, "HEAD")
		if err != nil {
			return subjectView{}, false, err
		}
		tree, err := p.SeenWorkingTree(ctx, repo.Runner, append([]string{project.Dir}, beyondLedger(p.WorkingTree(), p)...), looked(p.WorkingTree(), p))
		if err != nil {
			return subjectView{}, false, err
		}
		return subjectView{tree: tree, holdings: p.WorkingHoldings(repo.Runner, tree), p: p, tip: head, what: "the working tree"}, true, nil
	}
	src, err := sourceOf(ctx, repo, s)
	if err != nil {
		return subjectView{}, false, err
	}
	everything := func(string) bool { return true }
	ledger, err := src.list([]string{settings.File, project.Dir}, everything)
	if err != nil {
		return subjectView{}, false, err
	}
	sp, ok, err := p.As(ledger, src.what)
	if err != nil || !ok {
		return subjectView{tree: ledger, tip: src.tip, what: src.what}, false, err
	}
	beyond, err := src.list(beyondLedger(ledger, sp), checked(sp))
	if err != nil {
		return subjectView{}, false, err
	}
	tree := ledger.Join(beyond)
	holdings := sp.CommitHoldings(tree)
	if s.index {
		holdings = sp.IndexHoldings(repo.Runner, tree)
	}
	return subjectView{tree: tree, holdings: holdings, p: sp, tip: src.tip, what: src.what}, true, nil
}

// source is where the index's or a commit's files are listed from: list
// lists what it holds under paths, reading those want accepts.
type source struct {
	list func(paths []string, want func(string) bool) (git.Tree, error)
	tip  string // the commit the subject builds on
	what string // the subject, as a finding names it
}

func sourceOf(ctx context.Context, repo git.Repo, s Subject) (source, error) {
	if !s.isCommit() {
		head, _, err := repo.Commit(ctx, "HEAD")
		list := func(paths []string, want func(string) bool) (git.Tree, error) {
			return repo.IndexTree(ctx, paths, want)
		}
		return source{list: list, tip: head, what: "the index"}, err
	}
	id, ok, err := repo.Commit(ctx, s.rev)
	if err != nil {
		return source{}, err
	}
	if !ok {
		return source{}, fmt.Errorf("--commit %s names no commit", s.rev)
	}
	list := func(paths []string, want func(string) bool) (git.Tree, error) {
		return repo.CommitTree(ctx, id, paths, want)
	}
	return source{list: list, tip: id, what: "commit " + s.rev}, nil
}

// beyondLedger are the paths beyond .ledger/ a check reads: where the pages
// and frozen files the settings name lie, and the evidence the log names.
func beyondLedger(ledger fs.FS, p project.Project) []string {
	return project.OutsideDir(slices.Concat(p.Pages().Under(), p.Settings.Frozen, evidencePaths(ledger, p.Rules().Kinds)))
}

// evidencePaths are where to list what the log's evidence names, and where
// each would lie read from the repository's root, which a report of it
// missing offers: the folder at the root each lies in, so a submodule it
// lies inside is listed too. None where the log can't be read.
func evidencePaths(tree fs.FS, ks record.Kinds) []string {
	log, err := fs.ReadFile(tree, project.LogPath)
	if err != nil {
		return nil
	}
	lines, err := record.ParseLog(log, ks)
	if err != nil {
		return nil
	}
	var paths []string
	for _, l := range lines {
		for _, e := range l.Entry.Evidence {
			for _, at := range []func(string) (string, bool){record.EvidencePath, record.FromRoot} {
				if p, ok := at(e); ok {
					paths = append(paths, project.Listed(p))
				}
			}
		}
	}
	return paths
}

// looked are the files a check of the working tree looks at on disk, ledger
// being where it reads the log: those it reads, as checked says, and any
// under the frozen files' paths or the evidence's. A file that lies only
// under the pages' folders, and is no page, it takes as git lists it.
func looked(ledger fs.FS, p project.Project) func(string) bool {
	read := checked(p)
	others := project.OutsideDir(slices.Concat(p.Settings.Frozen, evidencePaths(ledger, p.Rules().Kinds)))
	return func(f string) bool {
		return read(f) || slices.ContainsFunc(others, func(o string) bool { return o == "." || f == o || strings.HasPrefix(f, o+"/") })
	}
}

// checked is whether a file is one a check reads: in .ledger/, a page, or
// frozen.
func checked(p project.Project) func(string) bool {
	pages := p.Pages()
	return func(f string) bool {
		return strings.HasPrefix(f, project.Dir+"/") || pages.Holds(f) || p.Settings.Freezes(f)
	}
}

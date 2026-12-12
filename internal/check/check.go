// Package check judges a project's record: its log, its session files and
// its pages, as the working tree, the index or a commit holds them, and
// against the text git already holds. What it finds is a problem, which
// refuses, or a report, which doesn't.
package check

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Finding is one thing a check found: where, and what.
type Finding struct {
	File string // from the repository's root; "" where it is about no one file
	Line int    // from 1; 0 for the file as a whole
	Text string
}

// Result is what a check found: problems, which refuse, and reports, which
// don't.
type Result struct {
	Problems []Finding
	Reports  []Finding
}

// Refused reports whether the check found a problem.
func (r Result) Refused() bool { return len(r.Problems) > 0 }

// Subject is what a check judges: the working tree, the index, or a commit.
type Subject struct {
	index bool
	rev   string // a commit, as the caller named it
	push  *Push  // the push a commit goes in, where the pre-push hook checks it
}

// Push is a push, as git's pre-push hook gives it: the remote, by name or
// URL, the ref there, and the commit the remote holds at it now, zeros
// where it holds none.
type Push struct {
	Remote, Ref, Tip string
}

// WorkingTree is the checkout's files as they are.
func WorkingTree() Subject { return Subject{} }

// Index is what the next commit holds.
func Index() Subject { return Subject{index: true} }

// Commit is what the commit rev names holds.
func Commit(rev string) Subject { return Subject{rev: rev} }

// Pushed is what the commit rev names holds, pushed as p.
func Pushed(rev string, p Push) Subject { return Subject{rev: rev, push: &p} }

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
// there is, and reports a page past the settings' page_limit, the working
// tree's log renumbered and not yet committed, and git hooks not turned on. While a rebase is under way, it reports two entries with
// one id rather than refusing them. Its error is a failure to look, never a
// problem found.
func (c Checker) Check(ctx context.Context, p project.Project, s Subject) (Result, error) {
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
	judged, err := judge(v)
	if err != nil {
		return Result{}, err
	}
	renumbered, err := renumbering(ctx, repo, v, held, s)
	if err != nil {
		return Result{}, err
	}
	hooks, err := hooksReport(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	return Result{
		Problems: slices.Concat(kept, judged.problems),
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
	return Result{Reports: []Finding{{Text: fmt.Sprintf("nothing to check: %s holds no %s", v.what, settings.File)}}}, nil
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
	tree     fs.FS
	p        project.Project
	tip      string
	what     string // the subject, as a finding names it
	rebasing bool
}

// view is the subject's view, and whether it holds settings. The index and
// a commit are read from git, and only what a check reads: .ledger.toml and
// .ledger/, then the pages, the frozen files and the evidence beyond it
// their settings and log name.
func view(ctx context.Context, repo git.Repo, p project.Project, s Subject) (subjectView, bool, error) {
	v, ok, err := filesOf(ctx, repo, p, s)
	if err != nil || !ok || s.isCommit() {
		return v, ok, err
	}
	v.rebasing, err = repo.Rebasing(ctx)
	return v, true, err
}

func filesOf(ctx context.Context, repo git.Repo, p project.Project, s Subject) (subjectView, bool, error) {
	if !s.FromGit() {
		head, _, err := repo.Commit(ctx, "HEAD")
		return subjectView{tree: p.WorkingTree(), p: p, tip: head, what: "the working tree"}, true, err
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
	return subjectView{tree: ledger.Join(beyond), p: sp, tip: src.tip, what: src.what}, true, nil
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

// beyondLedger are the paths beyond .ledger/ a check reads: the pages and
// frozen files the settings name, and the evidence the log names.
func beyondLedger(ledger fs.FS, p project.Project) []string {
	return project.OutsideDir(slices.Concat(p.Pages(), p.Settings.Frozen, evidencePaths(ledger, p.Rules().Kinds)))
}

// evidencePaths are the paths in the repository the log's evidence names;
// none where the log can't be read.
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
			if p, ok := inRepository(e); ok {
				paths = append(paths, p)
			}
		}
	}
	return paths
}

// checked is whether a file is one a check reads: in .ledger/, a page, or
// frozen.
func checked(p project.Project) func(string) bool {
	pages := p.Pages()
	return func(f string) bool {
		return strings.HasPrefix(f, project.Dir+"/") || slices.Contains(pages, f) || p.Settings.Freezes(f)
	}
}

package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Commit is the id of the commit rev names, and whether it names one: a
// branch, a tag, an id or an expression such as HEAD~2.
func (r Repo) Commit(ctx context.Context, rev string) (string, bool, error) {
	out, ok, err := r.query(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if !ok {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// Branch is a branch, by its name, and the commit it names.
type Branch struct {
	Name   string
	Commit string
}

// DefaultBranch is the branch work joins: on the remote, origin, else the
// only remote, the branch its HEAD names, else main, else master.
type DefaultBranch struct {
	// Name is how a finding names it: the remote branch's name where there
	// is one, else the local one's.
	Name string
	// Refs are the refs that hold it, those that exist: the remote branch,
	// then the local one of its name, unless that is what's checked out.
	Refs []Branch
	// Unshared is the local branch of its name, checked out or not, where
	// no remote branch holds it, as before its first push; zero otherwise.
	Unshared Branch
}

// DefaultBranch is the branch work joins, and its refs. The local branch of
// its name counts only where it isn't what's checked out: on the default
// branch itself, the local branch is HEAD, and what was pushed is the
// remote one. Where there are remotes but none is the one work is shared
// through, none of its refs is known: a local main may be far behind the
// remote work joins.
func (r Repo) DefaultBranch(ctx context.Context) (DefaultBranch, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return DefaultBranch{}, err
	}
	remote := pickRemote(remotes)
	name, err := r.defaultName(ctx, remote)
	if err != nil {
		return DefaultBranch{}, err
	}
	d := DefaultBranch{Name: name}
	if unpicked(remote, remotes) {
		return d, nil
	}
	if remote != "" {
		commit, ok, err := r.Commit(ctx, "refs/remotes/"+remote+"/"+name)
		if err != nil {
			return DefaultBranch{}, err
		}
		if ok {
			d.Name = remote + "/" + name
			d.Refs = append(d.Refs, Branch{Name: d.Name, Commit: commit})
		}
	}
	local, ok, err := r.Commit(ctx, "refs/heads/"+name)
	if err != nil || !ok {
		return d, err
	}
	if len(d.Refs) == 0 {
		d.Unshared = Branch{Name: name, Commit: local}
	}
	checkedOut, err := r.checkedOut(ctx)
	if err != nil || checkedOut == "refs/heads/"+name {
		return d, err
	}
	d.Refs = append(d.Refs, Branch{Name: name, Commit: local})
	return d, nil
}

// DefaultTips are the tips of the branch work joins, those that exist: the
// remote branch, then the local one of its name, checked out or not. The
// remote branch counts only where the remote's HEAD names it; where the
// name is guessed, as main or master, there is only the local one, as there
// is where there are remotes but none is the one work is shared through.
func (r Repo) DefaultTips(ctx context.Context) ([]Branch, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return nil, err
	}
	var refs []string
	if remote := pickRemote(remotes); remote != "" {
		name, named, err := r.remoteHead(ctx, remote)
		if err != nil {
			return nil, err
		}
		if named {
			refs = []string{"refs/remotes/" + remote + "/" + name, "refs/heads/" + name}
		}
	}
	if len(refs) == 0 {
		name, err := r.defaultName(ctx, "")
		if err != nil {
			return nil, err
		}
		refs = []string{"refs/heads/" + name}
	}
	var tips []Branch
	for _, ref := range refs {
		commit, ok, err := r.Commit(ctx, ref)
		if err != nil {
			return nil, err
		}
		if ok {
			tips = append(tips, Branch{Name: shortName(ref), Commit: commit})
		}
	}
	return tips, nil
}

// shortName is a branch's name without refs/heads/ or refs/remotes/.
func shortName(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/remotes/")
}

// pickRemote is the remote among remotes work is shared through: origin,
// else the only remote; none where there is neither.
func pickRemote(remotes []string) string {
	switch {
	case slices.Contains(remotes, "origin"):
		return "origin"
	case len(remotes) == 1:
		return remotes[0]
	}
	return ""
}

// unpicked reports whether there are remotes, but remote, the one picked
// from them, is none: no remote is the one work is shared through.
func unpicked(remote string, remotes []string) bool {
	return remote == "" && len(remotes) > 0
}

// remotes are the remotes this clone knows, by name.
func (r Repo) remotes(ctx context.Context) ([]string, error) {
	out, err := r.git(ctx, "remote")
	return strings.Fields(string(out)), err
}

// DefaultNameOn is the default branch's name where a push goes: on remote,
// as git's pre-push hook names it, a remote this clone knows or a URL. It
// is read as the default branch's name is, from that remote where this
// clone knows it, else from this clone alone.
func (r Repo) DefaultNameOn(ctx context.Context, remote string) (string, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return "", err
	}
	if !slices.Contains(remotes, remote) {
		remote = ""
	}
	return r.defaultName(ctx, remote)
}

// defaultName is the default branch's name on remote, one this clone knows:
// the branch the remote's HEAD names, else main, else master, where the
// remote or this clone has one; main where neither has either. With no
// remote, it is read from this clone alone.
func (r Repo) defaultName(ctx context.Context, remote string) (string, error) {
	if remote != "" {
		name, named, err := r.remoteHead(ctx, remote)
		if err != nil || named {
			return name, err
		}
	}
	for _, name := range []string{"main", "master"} {
		refs := []string{"refs/heads/" + name}
		if remote != "" {
			refs = append([]string{"refs/remotes/" + remote + "/" + name}, refs...)
		}
		for _, ref := range refs {
			_, ok, err := r.Commit(ctx, ref)
			if err != nil || ok {
				return name, err
			}
		}
	}
	return "main", nil
}

// remoteHead is the branch remote's HEAD names, as this clone knows it, and
// whether it names one: git clone sets it, and git remote add doesn't.
func (r Repo) remoteHead(ctx context.Context, remote string) (string, bool, error) {
	out, ok, err := r.query(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD")
	if !ok {
		return "", false, err
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), remote+"/"), true, nil
}

// checkedOut is the branch the checkout is on, as a full ref; nothing where
// HEAD names a commit alone, as during a rebase.
func (r Repo) checkedOut(ctx context.Context) (string, error) {
	out, _, err := r.query(ctx, "symbolic-ref", "--quiet", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// DefaultBases are where tip meets the default branch: for each of d's
// refs, in order, the merge base tip has with it, under the ref's name;
// none for a ref that shares no history with tip.
func (r Repo) DefaultBases(ctx context.Context, d DefaultBranch, tip string) ([]Branch, error) {
	var bases []Branch
	for _, ref := range d.Refs {
		base, ok, err := r.MergeBase(ctx, tip, ref.Commit)
		if err != nil {
			return nil, err
		}
		if ok {
			bases = append(bases, Branch{Name: ref.Name, Commit: base})
		}
	}
	return bases, nil
}

// DefaultBase is the default branch's text as tip holds it, from bases as
// DefaultBases gives them: the newest, and whether there is one. A merge
// base doesn't move when a fetch moves its ref. Where the remote ref's and
// the local one's are one commit, or have diverged, it is the remote's.
func (r Repo) DefaultBase(ctx context.Context, bases []Branch) (Branch, bool, error) {
	switch len(bases) {
	case 0:
		return Branch{}, false, nil
	case 1:
		return bases[0], true, nil
	}
	remote, local := bases[0], bases[1]
	if remote.Commit == local.Commit {
		return remote, true, nil
	}
	localNewer, err := r.IsAncestor(ctx, remote.Commit, local.Commit)
	if err != nil {
		return Branch{}, false, err
	}
	if localNewer {
		return local, true, nil
	}
	return remote, true, nil
}

// IsAncestor reports whether the commit a is part of b's history.
func (r Repo) IsAncestor(ctx context.Context, a, b string) (bool, error) {
	_, ok, err := r.query(ctx, "merge-base", "--is-ancestor", "--end-of-options", a, b)
	return ok, err
}

// MergeBase is the newest commit both a and b hold, and whether they share
// one. Where a holds b, it is b.
func (r Repo) MergeBase(ctx context.Context, a, b string) (string, bool, error) {
	out, ok, err := r.query(ctx, "merge-base", "--end-of-options", a, b)
	if !ok {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

// Holds reports whether the commit rev names holds a file at path, from
// the root. A rev naming no commit, such as HEAD before the first, holds
// nothing.
func (r Repo) Holds(ctx context.Context, rev, path string) (bool, error) {
	_, ok, err := r.query(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+":"+path)
	return ok, err
}

// BranchHolding is a branch, local or remote, by its short name, whose tip
// holds a file at path, from the root, and whether any does: the default
// branch where one of its refs does, else the first by name, local
// branches before remote ones.
func (r Repo) BranchHolding(ctx context.Context, path string) (string, bool, error) {
	holding, err := r.branchesHolding(ctx, path)
	if err != nil || len(holding) == 0 {
		return "", false, err
	}
	d, err := r.DefaultBranch(ctx)
	if err != nil {
		return "", false, err
	}
	for _, ref := range d.Refs {
		if slices.Contains(holding, ref.Name) {
			return ref.Name, true, nil
		}
	}
	return holding[0], true, nil
}

// branchesHolding are the branches, local then remote, by their short
// names, whose tips hold a file at path.
func (r Repo) branchesHolding(ctx context.Context, path string) ([]string, error) {
	tips, err := r.tipsAt(ctx, path)
	if err != nil {
		return nil, err
	}
	var holding []string
	for _, t := range tips {
		if t.held != "" {
			holding = append(holding, t.name)
		}
	}
	return holding, nil
}

// TipsHolding are commits at the tips of branches, local and remote, that
// hold something at path, from the root: one for each different thing they
// hold there, the first tip git lists holding it, local branches first. So
// a folder that is the same on every branch is read once, however many
// branches there are. Git is asked in two runs.
func (r Repo) TipsHolding(ctx context.Context, path string) ([]string, error) {
	tips, err := r.tipsAt(ctx, path)
	if err != nil {
		return nil, err
	}
	var commits, held []string
	for _, t := range tips {
		if t.held != "" && !slices.Contains(held, t.held) {
			held = append(held, t.held)
			commits = append(commits, t.commit)
		}
	}
	return commits, nil
}

// tip is a branch's tip, and what it holds at a path: the object's id, ""
// where it holds nothing there.
type tip struct {
	name, commit, held string
}

// tipsAt are the tips of the branches, local then remote, by their short
// names, each with what it holds at path, asked of git in one run however
// many there are. A remote's HEAD, which names another of its branches, is
// skipped.
func (r Repo) tipsAt(ctx context.Context, path string) ([]tip, error) {
	out, err := r.git(ctx, "for-each-ref", "--format=%(objectname) %(refname) %(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	var tips []tip
	var asks strings.Builder
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		tips = append(tips, tip{name: shortName(fields[1]), commit: fields[0]})
		asks.WriteString(fields[0] + ":" + path + "\n")
	}
	if len(tips) == 0 {
		return nil, nil
	}
	found, err := r.gitWith(ctx, []byte(asks.String()), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	answers := strings.Split(strings.TrimSuffix(string(found), "\n"), "\n")
	if len(answers) != len(tips) {
		return nil, fmt.Errorf("git cat-file --batch-check answered %d of %d branches", len(answers), len(tips))
	}
	for i, answer := range answers {
		if !strings.HasSuffix(answer, " missing") {
			tips[i].held, _, _ = strings.Cut(answer, " ")
		}
	}
	return tips, nil
}

// NoDefaultBranchError is a repository where git names no default branch,
// though there are commits: no branch the remote's HEAD names, and no main
// or master, on the remote or in this clone; or remotes, none of them the
// one work is shared through. It says what Ledger looked for.
type NoDefaultBranchError struct {
	Remote  string   // the remote read; "" where none is
	Head    string   // the branch Remote's HEAD names, where it names one neither holds
	Remotes []string // the remotes, where there are many and none is origin, so none is read
}

func (e *NoDefaultBranchError) Error() string {
	return "Ledger can't find the default branch: " + e.Why()
}

// Why is why git names no default branch: what Ledger looked for.
func (e *NoDefaultBranchError) Why() string {
	why := "there's no remote, and no main or master in this clone"
	switch {
	case e.Head != "":
		why = e.Remote + "'s HEAD names " + e.Head + ", which neither " + e.Remote + " nor this clone holds"
	case e.Remote != "":
		why = "it looked for " + e.Remote + "'s HEAD, main and master, on " + e.Remote + " and in this clone, and found none"
	case len(e.Remotes) > 0:
		why = "it reads origin's HEAD, or the only remote's, and of " + strings.Join(e.Remotes, ", ") + " none is origin"
	}
	return why
}

// Fix is what names the default branch: the remote it's on, where none is
// read, then the branch, fetched first where the clone lacks it.
func (e *NoDefaultBranchError) Fix() string {
	switch {
	case e.Remote != "":
		return nameBranch(e.Remote)
	case len(e.Remotes) > 0:
		return "name the remote the work is shared through origin, with git remote rename <remote> origin; then " + nameBranch("origin")
	}
	return "add the remote the work is shared through, with git remote add <remote> <url>; then " + nameBranch("<remote>")
}

// nameBranch is how the default branch on remote is named: fetched first
// where this clone lacks it.
func nameBranch(remote string) string {
	return "where this clone lacks the branch, fetch it with git fetch " + remote + " <branch>:refs/remotes/" + remote + "/<branch>, " +
		"then name it with git remote set-head " + remote + " <branch>"
}

// EnsureDefaultBranch refuses a repository where git names no default
// branch, as NoDefaultBranchError says; where there's nothing committed
// yet, there's nothing to need one.
func (r Repo) EnsureDefaultBranch(ctx context.Context) error {
	if _, ok, err := r.Commit(ctx, "HEAD"); err != nil || !ok {
		return err
	}
	remotes, err := r.remotes(ctx)
	if err != nil {
		return err
	}
	remote := pickRemote(remotes)
	if unpicked(remote, remotes) {
		return &NoDefaultBranchError{Remotes: remotes}
	}
	name, err := r.defaultName(ctx, remote)
	if err != nil {
		return err
	}
	refs := []string{"refs/heads/" + name}
	if remote != "" {
		refs = append(refs, "refs/remotes/"+remote+"/"+name)
	}
	for _, ref := range refs {
		if _, ok, err := r.Commit(ctx, ref); err != nil || ok {
			return err
		}
	}
	none := &NoDefaultBranchError{Remote: remote}
	if remote == "" {
		return none
	}
	_, set, err := r.query(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		return err
	}
	if set {
		none.Head = name
	}
	return none
}

// LFSInstalled reports whether git can run git lfs: git-lfs is installed
// where git finds it.
func (r Repo) LFSInstalled(ctx context.Context) (bool, error) {
	_, ok, err := r.query(ctx, "lfs", "version")
	return ok, err
}

// Unmerged are the paths the index holds unmerged, in a conflict, each once,
// in order.
func (r Repo) Unmerged(ctx context.Context) ([]string, error) {
	out, err := r.git(ctx, "ls-files", "--unmerged", "--full-name", "-z", "--", ":/")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries(out) {
		paths = append(paths, e.path)
	}
	return slices.Compact(paths), nil
}

// HooksPath is core.hooksPath, the folder git runs hooks from, and whether
// it is set.
func (r Repo) HooksPath(ctx context.Context) (string, bool, error) {
	out, ok, err := r.query(ctx, "config", "--get", "core.hooksPath")
	if !ok {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

// Rebasing reports whether a rebase is under way in the checkout: stopped
// on a conflict, or at a step that waits for the person.
func (r Repo) Rebasing(ctx context.Context) (bool, error) {
	out, err := r.git(ctx, "rev-parse", "--git-path", "rebase-merge", "--git-path", "rebase-apply")
	if err != nil {
		return false, err
	}
	for p := range strings.Lines(string(out)) {
		p = strings.TrimSpace(p)
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Dir, p)
		}
		_, err := os.Stat(p)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

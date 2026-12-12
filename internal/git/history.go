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

// DefaultBranch is the branch work joins, as defaultName finds it.
type DefaultBranch struct {
	// Name is how a finding names it: the remote branch's name where there
	// is one, else the local one's; "" where git names none.
	Name string
	// Refs are the refs that hold it, those that exist: the remote branch,
	// then the local one of its name, unless that is what's checked out.
	Refs []Branch
}

// DefaultBranch is the branch work joins, and its refs. The local branch of
// its name counts only where it isn't what's checked out: on the default
// branch itself, the local branch is HEAD, and what was pushed is the
// remote one. Where there are remotes but none is the one work is shared
// through, none of its refs is known: a local main may be far behind the
// remote work joins. Where git names none, it is the zero DefaultBranch.
func (r Repo) DefaultBranch(ctx context.Context) (DefaultBranch, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return DefaultBranch{}, err
	}
	remote := pickRemote(remotes)
	n, err := r.defaultName(ctx, remote)
	if err != nil || n.name == "" {
		return DefaultBranch{}, err
	}
	name := n.name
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
	checkedOut, err := r.checkedOut(ctx)
	if err != nil || checkedOut == "refs/heads/"+name {
		return d, err
	}
	d.Refs = append(d.Refs, Branch{Name: name, Commit: local})
	return d, nil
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

// DefaultName is the default branch's name, as DefaultBranch finds it,
// without its remote: main, not origin/main; and whether git names one.
func (r Repo) DefaultName(ctx context.Context) (string, bool, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return "", false, err
	}
	n, err := r.defaultName(ctx, pickRemote(remotes))
	return n.name, n.name != "", err
}

// DefaultNameOn is the default branch's name where a push goes: on remote,
// as git's pre-push hook names it, a remote this clone knows or a URL; and
// whether git names one. It is read as the default branch's name is, from
// that remote where this clone knows it, else from this clone alone; and a
// name only the remote's HEAD gives, that neither the remote nor this
// clone holds, is none, as NoDefaultBranch says.
func (r Repo) DefaultNameOn(ctx context.Context, remote string) (string, bool, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return "", false, err
	}
	if !slices.Contains(remotes, remote) {
		remote = ""
	}
	n, err := r.defaultName(ctx, remote)
	if err != nil {
		return "", false, err
	}
	none, err := r.whyNone(ctx, remote, n)
	if err != nil || none != nil {
		return "", false, err
	}
	return n.name, true, nil
}

// defaultBranchName is the default branch's name, "" where git names none;
// whether the remote's HEAD named it; whether the repository is bare; and
// the branch a bare repository's own HEAD names, where it was passed over,
// holding no commit.
type defaultBranchName struct {
	name          string
	byRemoteHEAD  bool
	bare          bool
	emptyBareHEAD string
}

// defaultName is the default branch's name on remote, one this clone knows,
// or none; with no remote, it is read from this clone alone. In order: the
// branch the remote's HEAD names; in a bare repository, the one its own
// HEAD names, where it holds a commit; with no branch here or on the
// remote, nothing committed yet, the one HEAD names; main, else master, on
// the remote or here; else none. The one branch a single-branch clone
// holds is never taken for it.
func (r Repo) defaultName(ctx context.Context, remote string) (defaultBranchName, error) {
	if name, ok, err := r.remoteHEAD(ctx, remote); err != nil || ok {
		return defaultBranchName{name: name, byRemoteHEAD: true}, err
	}
	head, bare, err := r.bareHEAD(ctx)
	if err != nil {
		return defaultBranchName{}, err
	}
	n := defaultBranchName{bare: bare}
	if head != "" {
		committed, err := r.holds(ctx, "", head)
		if err != nil || committed {
			return defaultBranchName{name: head, bare: bare}, err
		}
		n.emptyBareHEAD = head
	}
	local, onRemote, err := r.branches(ctx, remote)
	if err != nil {
		return defaultBranchName{}, err
	}
	if len(local) == 0 && len(onRemote) == 0 {
		n.name, err = r.Branch(ctx)
		return n, err
	}
	for _, name := range []string{"main", "master"} {
		if slices.Contains(onRemote, name) || slices.Contains(local, name) {
			n.name = name
			return n, nil
		}
	}
	return n, nil
}

// remoteHEAD is the branch remote's HEAD names, by its name there, and
// whether it names one; none where remote is "". The ref is read whole, as
// a short name can come back disambiguated, as heads/main or
// remotes/origin/main.
func (r Repo) remoteHEAD(ctx context.Context, remote string) (string, bool, error) {
	if remote == "" {
		return "", false, nil
	}
	out, ok, err := r.query(ctx, "symbolic-ref", "--quiet", "refs/remotes/"+remote+"/HEAD")
	if !ok {
		return "", false, err
	}
	name, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "refs/remotes/"+remote+"/")
	return name, ok, nil
}

// bareHEAD is the branch a bare repository's own HEAD names, whichever of
// its worktrees the checkout is, "" where it names a commit alone; and
// whether the repository is bare.
func (r Repo) bareHEAD(ctx context.Context) (string, bool, error) {
	dir, bare, err := r.bareRepository(ctx)
	if err != nil || !bare {
		return "", false, err
	}
	out, ok, err := r.query(ctx, "--git-dir="+dir, "symbolic-ref", "--quiet", "HEAD")
	if !ok {
		return "", true, err
	}
	name, _ := strings.CutPrefix(strings.TrimSpace(string(out)), "refs/heads/")
	return name, true, nil
}

// branches are the branches here, and those on remote, by their names
// there; none on a remote where remote is "".
func (r Repo) branches(ctx context.Context, remote string) (local, onRemote []string, err error) {
	args := []string{"for-each-ref", "--format=%(refname)", "refs/heads"}
	if remote != "" {
		args = append(args, "refs/remotes/"+remote)
	}
	out, err := r.git(ctx, args...)
	if err != nil {
		return nil, nil, err
	}
	for ref := range strings.FieldsSeq(string(out)) {
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			local = append(local, name)
		} else if name, ok := strings.CutPrefix(ref, "refs/remotes/"+remote+"/"); ok && name != "HEAD" {
			onRemote = append(onRemote, name)
		}
	}
	return local, onRemote, nil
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

// Holder is a branch whose tip holds a file, by its short name. ToMerge is
// the checkout being on the default branch, and the holder none of its
// refs: a branch that comes to the default branch by merging, once ready.
type Holder struct {
	Branch  string
	ToMerge bool
}

// BranchHolding is a branch, local or remote, whose tip holds a file at
// path, from the root, and whether any does: the default branch where one
// of its refs does, else the first by name, local branches before remote
// ones.
func (r Repo) BranchHolding(ctx context.Context, path string) (Holder, bool, error) {
	holding, err := r.branchesHolding(ctx, path)
	if err != nil || len(holding) == 0 {
		return Holder{}, false, err
	}
	d, err := r.DefaultBranch(ctx)
	if err != nil {
		return Holder{}, false, err
	}
	for _, ref := range d.Refs {
		if slices.Contains(holding, ref.Name) {
			return Holder{Branch: ref.Name}, true, nil
		}
	}
	onDefault, err := r.onDefaultBranch(ctx)
	return Holder{Branch: holding[0], ToMerge: onDefault}, err == nil, err
}

// onDefaultBranch reports whether the checkout is on the default branch.
func (r Repo) onDefaultBranch(ctx context.Context) (bool, error) {
	branch, err := r.Branch(ctx)
	if err != nil || branch == "" {
		return false, err
	}
	def, named, err := r.DefaultName(ctx)
	return named && branch == def, err
}

// branchesHolding are the branches, local then remote, by their short
// names, whose tips hold a file at path, asked of git in one run however
// many there are. A remote's HEAD, which names another of its branches,
// is skipped.
func (r Repo) branchesHolding(ctx context.Context, path string) ([]string, error) {
	out, err := r.git(ctx, "for-each-ref", "--format=%(objectname) %(refname) %(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	var names []string
	var asks strings.Builder
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		names = append(names, strings.TrimPrefix(strings.TrimPrefix(fields[1], "refs/heads/"), "refs/remotes/"))
		asks.WriteString(fields[0] + ":" + path + "\n")
	}
	if len(names) == 0 {
		return nil, nil
	}
	found, err := r.gitWith(ctx, []byte(asks.String()), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	var holding []string
	answers := strings.Split(strings.TrimSuffix(string(found), "\n"), "\n")
	if len(answers) != len(names) {
		return nil, fmt.Errorf("git cat-file --batch-check answered %d of %d branches", len(answers), len(names))
	}
	for i, answer := range answers {
		if !strings.HasSuffix(answer, " missing") {
			holding = append(holding, names[i])
		}
	}
	return holding, nil
}

// NoDefaultBranchError is a repository where git names no default branch,
// though there are commits: no branch the remote's HEAD names, a bare
// repository's own HEAD naming none that holds a commit, and no main or
// master on the remote or in this clone; or remotes, none of them the one
// work is shared through. It says what Ledger looked for.
type NoDefaultBranchError struct {
	Remote  string   // the remote read; "" where none is
	Head    string   // the branch Remote's HEAD names, where neither Remote nor this clone holds it; or, where Bare, the bare repository's own HEAD, holding no commit, "" where it names a commit alone
	Bare    bool     // the repository is bare, and Head is its own HEAD's, not Remote's
	Remotes []string // the remotes, where there are many and none is origin, so none is read
}

func (e *NoDefaultBranchError) Error() string {
	return e.NeededBy("")
}

// NeededBy is the error said for what needs the default branch, such as
// renumber; for nothing, where what is "".
func (e *NoDefaultBranchError) NeededBy(what string) string {
	lead := "Ledger can't find the default branch"
	if what != "" {
		lead += ", which " + what + " needs"
	}
	return lead + ": " + e.Why()
}

// Why is why git names no default branch: what Ledger looked for.
func (e *NoDefaultBranchError) Why() string {
	why := "there's no remote, and no main or master in this clone"
	switch {
	case e.Bare && e.Head == "":
		why = "the bare repository's HEAD names a commit, not a branch, and there's no main or master"
	case e.Bare:
		why = "the bare repository's HEAD names " + e.Head + ", which holds no commit, and no main or master does"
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
// read, then the branch, fetched first where the clone lacks it; or, in a
// bare repository, its HEAD pointed at the branch.
func (e *NoDefaultBranchError) Fix() string {
	switch {
	case e.Bare:
		return "point the bare repository's HEAD at the default branch, with git symbolic-ref HEAD refs/heads/<branch> run in the bare repository"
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
// branch, or names one that holds no commit, as NoDefaultBranch says;
// where there's nothing committed yet, there's nothing to need one.
func (r Repo) EnsureDefaultBranch(ctx context.Context) error {
	if _, ok, err := r.Commit(ctx, "HEAD"); err != nil || !ok {
		return err
	}
	none, err := r.NoDefaultBranch(ctx)
	if err != nil || none == nil {
		return err
	}
	return none
}

// DefaultNameOrWhy is the default branch's name, as DefaultName gives it;
// or, where git names none, why, as NoDefaultBranch says. Once HEAD holds
// a commit, a name NoDefaultBranch calls none is none here too, so every
// command agrees on it.
func (r Repo) DefaultNameOrWhy(ctx context.Context) (string, *NoDefaultBranchError, error) {
	name, named, err := r.DefaultName(ctx)
	if err != nil {
		return "", nil, err
	}
	_, committed, err := r.Commit(ctx, "HEAD")
	if err != nil || (named && !committed) {
		return name, nil, err
	}
	none, err := r.NoDefaultBranch(ctx)
	switch {
	case err != nil:
		return "", nil, err
	case none != nil:
		return "", none, nil
	case !named:
		return "", nil, errors.New("git names no default branch, and no reason why")
	}
	return name, nil, nil
}

// NoDefaultBranch is why git names no default branch, as
// NoDefaultBranchError says, or names one only by the remote's HEAD that
// neither the remote nor this clone holds; nil where it names one.
func (r Repo) NoDefaultBranch(ctx context.Context) (*NoDefaultBranchError, error) {
	remotes, err := r.remotes(ctx)
	if err != nil {
		return nil, err
	}
	remote := pickRemote(remotes)
	if unpicked(remote, remotes) {
		return &NoDefaultBranchError{Remotes: remotes}, nil
	}
	n, err := r.defaultName(ctx, remote)
	if err != nil {
		return nil, err
	}
	return r.whyNone(ctx, remote, n)
}

// whyNone is why n, the default branch's name on remote as defaultName
// finds it, is none: it is "", or only the remote's HEAD names it, and
// neither the remote nor this clone holds it. It is nil where n names one.
func (r Repo) whyNone(ctx context.Context, remote string, n defaultBranchName) (*NoDefaultBranchError, error) {
	switch {
	case n.name == "":
		return &NoDefaultBranchError{Remote: remote, Head: n.emptyBareHEAD, Bare: n.bare}, nil
	case !n.byRemoteHEAD:
		return nil, nil
	}
	held, err := r.holds(ctx, remote, n.name)
	if err != nil || held {
		return nil, err
	}
	return &NoDefaultBranchError{Remote: remote, Head: n.name}, nil
}

// holds reports whether a ref of name holds a commit: the local branch, or
// the one on remote, where remote isn't "".
func (r Repo) holds(ctx context.Context, remote, name string) (bool, error) {
	refs := []string{"refs/heads/" + name}
	if remote != "" {
		refs = append(refs, "refs/remotes/"+remote+"/"+name)
	}
	for _, ref := range refs {
		if _, ok, err := r.Commit(ctx, ref); err != nil || ok {
			return ok, err
		}
	}
	return false, nil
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

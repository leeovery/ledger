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

// RemoteDefault is the default branch of remote, by its name: the branch
// its HEAD names as this clone knows it, as git clone sets it, where this
// clone holds that branch of it, else as the remote itself answers, asked;
// and whether either names one. A branch renamed on the remote, as master
// to main, leaves an old clone's HEAD naming the old branch, so a HEAD
// naming a branch this clone doesn't hold, as once a fetch prunes it, isn't
// trusted. Where the remote can't be asked, its error matches ErrUnasked.
func (r Repo) RemoteDefault(ctx context.Context, remote string) (string, bool, error) {
	name, named, err := r.remoteHead(ctx, remote)
	if err != nil {
		return "", false, err
	}
	if named {
		if _, held, err := r.Commit(ctx, "refs/remotes/"+remote+"/"+name); err != nil || held {
			return name, held, err
		}
	}
	out, err := r.git(ctx, "ls-remote", "--symref", remote, "HEAD")
	if err != nil && ctx.Err() == nil {
		return "", false, errors.Join(ErrUnasked, err)
	}
	if err != nil {
		return "", false, err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if after, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			name, _, _ := strings.Cut(after, "\t")
			return name, true, nil
		}
	}
	return "", false, nil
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

// Parented is a commit, and its parents.
type Parented struct {
	Commit  string
	Parents []string
}

// Changing are the commits tip or any ref but refs/stash holds, and none
// of not holds, that change the file at path, from the repository's root,
// newest first, each with its parents. Every side of a merge is followed,
// and a merge is among them where the file differs from one of its parents.
// A stash is left out: it holds what was set aside, never what was
// committed.
func (r Repo) Changing(ctx context.Context, tip string, not []string, path string) ([]Parented, error) {
	args := []string{"log", "--full-history", "--format=%H %P", "--exclude=refs/stash", "--all", "--end-of-options", tip}
	for _, n := range not {
		args = append(args, "^"+n)
	}
	out, err := r.git(ctx, append(append(args, "--"), pathspecs([]string{path})...)...)
	if err != nil {
		return nil, err
	}
	var commits []Parented
	for line := range strings.Lines(string(out)) {
		if ids := strings.Fields(line); len(ids) > 0 {
			commits = append(commits, Parented{Commit: ids[0], Parents: ids[1:]})
		}
	}
	return commits, nil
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

// Shallow reports whether the repository is a shallow clone, whose history
// stops short, so lacks commits older than it fetched.
func (r Repo) Shallow(ctx context.Context) (bool, error) {
	out, err := r.git(ctx, "rev-parse", "--is-shallow-repository")
	return strings.TrimSpace(string(out)) == "true", err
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

// branches are the branches, local then remote, by their short names, each
// at its tip. A remote's HEAD, which names another of its branches, is
// skipped.
func (r Repo) branches(ctx context.Context) ([]Branch, error) {
	out, err := r.git(ctx, "for-each-ref", "--format=%(objectname) %(refname) %(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	var branches []Branch
	for line := range strings.Lines(string(out)) {
		if fields := strings.Fields(line); len(fields) == 2 {
			branches = append(branches, Branch{Name: shortName(fields[1]), Commit: fields[0]})
		}
	}
	return branches, nil
}

// tipsAt are the tips of the branches, as branches gives them, each with
// what it holds at path, asked of git in one run however many there are.
func (r Repo) tipsAt(ctx context.Context, path string) ([]tip, error) {
	all, err := r.branches(ctx)
	if err != nil {
		return nil, err
	}
	tips := make([]tip, len(all))
	names := make([]string, len(all))
	for i, b := range all {
		tips[i] = tip{name: b.Name, commit: b.Commit}
		names[i] = b.Commit + ":" + path
	}
	held, err := r.objects(ctx, names)
	if err != nil {
		return nil, err
	}
	for i := range tips {
		tips[i].held = held[i]
	}
	return tips, nil
}

const hexDigits = "0123456789abcdef"

// only reports whether s is one or more of chars.
func only(s, chars string) bool {
	return s != "" && strings.Trim(s, chars) == ""
}

// HoldsEach reports, for each of names, whether the repository holds what
// it names, as <commit>^{commit} names a commit and <commit>:<path> the
// file a commit holds at path, asked of git in one run however many there
// are.
func (r Repo) HoldsEach(ctx context.Context, names []string) ([]bool, error) {
	ids, err := r.objects(ctx, names)
	if err != nil {
		return nil, err
	}
	held := make([]bool, len(ids))
	for i, id := range ids {
		held[i] = id != ""
	}
	return held, nil
}

// objects are the ids of the objects names name, in order, "" for each the
// repository doesn't hold, asked of git in one run.
func (r Repo) objects(ctx context.Context, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	found, err := r.gitWith(ctx, []byte(strings.Join(names, "\n")+"\n"), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	answers := strings.Split(strings.TrimSuffix(string(found), "\n"), "\n")
	if len(answers) != len(names) {
		return nil, fmt.Errorf("git cat-file --batch-check answered %d of %d objects", len(answers), len(names))
	}
	ids := make([]string, len(answers))
	for i, answer := range answers {
		// git answers "<id> <type> <size>" for an object it holds, and the
		// name asked, which may hold spaces, then why, for one it doesn't.
		if fields := strings.Fields(answer); len(fields) == 3 && only(fields[0], hexDigits) && only(fields[2], "0123456789") {
			ids[i] = fields[0]
		}
	}
	return ids, nil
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

// Rebasing reports whether a rebase is under way in the checkout: stopped
// on a conflict, or at a step that waits for the person.
func (r Repo) Rebasing(ctx context.Context) (bool, error) {
	return r.inGitDir(ctx, "rebase-merge", "rebase-apply")
}

// Squashing reports whether the next commit is a squash, as git merge
// --squash leaves one: its message waits in SQUASH_MSG until it's made.
func (r Repo) Squashing(ctx context.Context) (bool, error) {
	return r.inGitDir(ctx, "SQUASH_MSG")
}

// MergedBranch is the branch a merge under way joins, by its full ref, such
// as refs/heads/feat, where git says which for sure; "" where it doesn't.
// Once git has written MERGE_HEAD, it is the one local branch at that
// commit, else the one remote branch there. Before then, as git's hooks of
// a merge run, it is the branch action names, action being
// GIT_REFLOG_ACTION as git sets it for them: "merge feat" names feat; and
// "pull", its options aside, the branch the one checked out pulls from, or,
// given a remote and a branch, as "pull origin main", that remote's branch.
func (r Repo) MergedBranch(ctx context.Context, action string) (string, error) {
	merged, merging, err := r.Commit(ctx, "MERGE_HEAD")
	if err != nil {
		return "", err
	}
	if merging {
		return r.BranchAt(ctx, merged)
	}
	return r.branchActing(ctx, action)
}

// branchActing is the branch action, GIT_REFLOG_ACTION as git sets it for
// the hooks of a merge, names, as MergedBranch reads it before git has
// written MERGE_HEAD.
func (r Repo) branchActing(ctx context.Context, action string) (string, error) {
	verb, args := readAction(action)
	switch {
	case verb == "merge" && len(args) == 1:
		return r.branchNamed(ctx, args[0])
	case verb == "pull" && len(args) == 0:
		return r.upstream(ctx)
	case verb == "pull" && len(args) == 2:
		ref, err := r.branchNamed(ctx, args[0]+"/"+args[1])
		if !strings.HasPrefix(ref, "refs/remotes/") {
			return "", err
		}
		return ref, err
	}
	return "", nil
}

// readAction reads action, GIT_REFLOG_ACTION as git sets it for the hooks
// of a merge, as the command, such as "merge" or "pull", and its arguments,
// its options aside.
func readAction(action string) (verb string, args []string) {
	verb, rest, _ := strings.Cut(action, " ")
	return verb, slices.DeleteFunc(strings.Fields(rest), func(a string) bool { return strings.HasPrefix(a, "-") })
}

// BranchAt is the one local branch at commit, else the one remote
// branch there, by its full ref; "" where there are several, or none. A
// remote's HEAD, which names another of its branches, is skipped.
func (r Repo) BranchAt(ctx context.Context, commit string) (string, error) {
	out, err := r.git(ctx, "for-each-ref", "--points-at="+commit, "--format=%(refname) %(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return "", err
	}
	var local, remote []string
	for line := range strings.Lines(string(out)) {
		switch fields := strings.Fields(line); {
		case len(fields) != 1:
		case strings.HasPrefix(fields[0], "refs/heads/"):
			local = append(local, fields[0])
		default:
			remote = append(remote, fields[0])
		}
	}
	switch {
	case len(local) == 1:
		return local[0], nil
	case len(local) == 0 && len(remote) == 1:
		return remote[0], nil
	}
	return "", nil
}

// branchNamed is the branch, local or remote, that name names as git reads
// it, by its full ref; "" where it names a tag, a commit, or nothing.
func (r Repo) branchNamed(ctx context.Context, name string) (string, error) {
	out, ok, err := r.query(ctx, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", name)
	ref := strings.TrimSpace(string(out))
	if !ok || !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/remotes/") {
		return "", err
	}
	return ref, nil
}

// upstream is the branch the one checked out pulls from, by its full ref;
// "" where it pulls from none, or no branch is checked out.
func (r Repo) upstream(ctx context.Context) (string, error) {
	head, err := r.checkedOut(ctx)
	if err != nil || head == "" {
		return "", err
	}
	out, err := r.git(ctx, "for-each-ref", "--format=%(upstream)", head)
	return strings.TrimSpace(string(out)), err
}

// inGitDir reports whether any of names is in the checkout's git folder.
func (r Repo) inGitDir(ctx context.Context, names ...string) (bool, error) {
	var args []string
	for _, name := range names {
		args = append(args, "--git-path", name)
	}
	out, err := r.git(ctx, append([]string{"rev-parse"}, args...)...)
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

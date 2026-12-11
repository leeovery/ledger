package git

import (
	"context"
	"errors"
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
}

// DefaultBranch is the branch work joins, and its refs. The local branch of
// its name counts only where it isn't what's checked out: on the default
// branch itself, the local branch is HEAD, and what was pushed is the
// remote one.
func (r Repo) DefaultBranch(ctx context.Context) (DefaultBranch, error) {
	remote, err := r.defaultRemote(ctx)
	if err != nil {
		return DefaultBranch{}, err
	}
	name, err := r.defaultName(ctx, remote)
	if err != nil {
		return DefaultBranch{}, err
	}
	d := DefaultBranch{Name: name}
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

// defaultRemote is the remote work is shared through: origin, else the only
// remote; none where there is neither.
func (r Repo) defaultRemote(ctx context.Context) (string, error) {
	remotes, err := r.remotes(ctx)
	switch {
	case err != nil:
		return "", err
	case slices.Contains(remotes, "origin"):
		return "origin", nil
	case len(remotes) == 1:
		return remotes[0], nil
	}
	return "", nil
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
		out, ok, err := r.query(ctx, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+remote+"/HEAD")
		if err != nil {
			return "", err
		}
		if ok {
			return strings.TrimPrefix(strings.TrimSpace(string(out)), remote+"/"), nil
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

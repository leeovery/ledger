package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
)

// hosts are GitHub's, as a remote's URL names them: ssh.github.com over
// port 443, for networks that close port 22.
var hosts = []string{"github.com", "www.github.com", "ssh.github.com"}

// schemes are those a remote on GitHub is reached by, beside ssh's short
// form, user@host:path.
var schemes = []string{"https", "http", "ssh"}

// scpLike is a remote's URL as ssh's short form writes it, user@host:path.
var scpLike = regexp.MustCompile(`^(?:[^@/:]+@)?([^/:]+):(.+)$`)

// repoPath is a repository's path on GitHub: its owner and its name.
var repoPath = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// RepoOf is the repository on GitHub a remote's URL names, as owner/name,
// and whether it names one: on github.com, www.github.com or
// ssh.github.com, by https, http or ssh, in ssh's long form or its short,
// user@github.com:owner/name, with or without .git.
func RepoOf(remote string) (string, bool) {
	at, path, ok := hostAndPath(strings.TrimSpace(remote))
	if !ok || !slices.Contains(hosts, strings.ToLower(at)) {
		return "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if !repoPath.MatchString(path) {
		return "", false
	}
	return path, true
}

// hostAndPath are the host and the path remote names, and whether it names
// them.
func hostAndPath(remote string) (string, string, bool) {
	if u, err := url.Parse(remote); err == nil && slices.Contains(schemes, u.Scheme) {
		return u.Hostname(), u.Path, true
	}
	m := scpLike.FindStringSubmatch(remote)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// onGitHub is the repository on GitHub the check is for, as owner/name,
// with origin's own, where --repo, named, names another: named, where it
// is given, refusing a name that isn't owner/name; else origin's, as
// originOnGitHub reads it, refusing where origin isn't on GitHub.
func onGitHub(ctx context.Context, repo git.Repo, named string) (string, string, error) {
	origin, err := originOnGitHub(ctx, repo)
	if named == "" {
		return origin, "", err
	}
	if !repoPath.MatchString(named) {
		return "", "", &refusedError{why: fmt.Sprintf("--repo %s names no repository on GitHub", named), fix: "name it as OWNER/NAME, such as acme/shop"}
	}
	if _, refused := errors.AsType[*refusedError](err); err != nil && !refused {
		return "", "", err
	}
	if origin == "" || strings.EqualFold(origin, named) {
		return named, "", nil
	}
	return named, origin, nil
}

// originOnGitHub is the repository on GitHub origin names, as owner/name:
// read as it is set, then as git reads it, through any
// url.<base>.insteadOf, whichever reads as on GitHub first. It refuses an
// origin on GitHub read neither way, or none.
func originOnGitHub(ctx context.Context, repo git.Repo) (string, error) {
	set, setThere, err := repo.Setting(ctx, "remote.origin.url")
	if err != nil {
		return "", err
	}
	if name, ok := RepoOf(set.Value); setThere && ok {
		return name, nil
	}
	read, readThere, err := repo.RemoteURL(ctx, "origin")
	if err != nil {
		return "", err
	}
	if name, ok := RepoOf(read); readThere && ok {
		return name, nil
	}
	if !setThere && !readThere {
		return "", &refusedError{
			why: "this repository has no remote named origin, so isn't on GitHub",
			fix: "push it to GitHub with origin naming it there, as git remote add origin git@github.com:OWNER/NAME.git does, or name the repository there with --repo OWNER/NAME",
		}
	}
	return "", &refusedError{
		why: fmt.Sprintf("this repository's remote, origin, %s, isn't on GitHub", cmp.Or(set.Value, read)),
		fix: "point origin at GitHub with git remote set-url origin git@github.com:OWNER/NAME.git, or, where origin reaches GitHub through an ssh host alias, name the repository there with --repo OWNER/NAME",
	}
}

// defaultBranch is the default branch of repo's origin, which the
// workflow checks the pushes to, refusing where neither this clone nor
// origin names one.
func defaultBranch(ctx context.Context, repo git.Repo) (string, error) {
	name, named, err := repo.RemoteDefault(ctx, "origin")
	if errors.Is(err, git.ErrUnasked) {
		return "", &refusedError{
			why: "origin's default branch isn't known: this clone's origin/HEAD names no branch it holds, and origin can't be asked, as when offline",
			fix: "name it with git remote set-head origin BRANCH, BRANCH being the default branch on GitHub, then run the command again",
		}
	}
	if err != nil || named {
		return name, err
	}
	return "", &refusedError{
		why: "origin's default branch isn't known: this clone has no origin/HEAD, and origin named none when asked",
		fix: "set it with git remote set-head origin --auto, then run the command again",
	}
}

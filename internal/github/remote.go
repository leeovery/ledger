package github

import (
	"net/url"
	"regexp"
	"strings"
)

// host is GitHub's, as a remote's URL names it.
const host = "github.com"

// scpLike is a remote's URL as ssh's short form writes it, user@host:path.
var scpLike = regexp.MustCompile(`^(?:[^@/:]+@)?([^/:]+):(.+)$`)

// repoPath is a repository's path on GitHub: its owner and its name.
var repoPath = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// RepoOf is the repository on GitHub a remote's URL names, as owner/name,
// and whether it names one: by https or ssh, in its long form or its short,
// user@github.com:owner/name, with or without .git.
func RepoOf(remote string) (string, bool) {
	at, path, ok := hostAndPath(strings.TrimSpace(remote))
	if !ok || !strings.EqualFold(at, host) {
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
	if u, err := url.Parse(remote); err == nil && (u.Scheme == "https" || u.Scheme == "ssh") {
		return u.Hostname(), u.Path, true
	}
	m := scpLike.FindStringSubmatch(remote)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

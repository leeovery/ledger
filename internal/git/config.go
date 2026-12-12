package git

import (
	"context"
	"strings"
)

// UserName is git's user.name, and whether it is set.
func (r Repo) UserName(ctx context.Context) (string, bool, error) {
	out, ok, err := r.query(ctx, "config", "--get", "user.name")
	if !ok {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

// SetHooksPath sets core.hooksPath, the folder git runs hooks from, in the
// repository's own config.
func (r Repo) SetHooksPath(ctx context.Context, dir string) error {
	_, err := r.git(ctx, "config", "--local", "core.hooksPath", dir)
	return err
}

// HooksDir is the folder git runs hooks from, as a whole path: the one
// core.hooksPath names, read as git reads it, from the home folder or the
// checkout's root; or, where it is unset, git's own hooks folder.
func (r Repo) HooksDir(ctx context.Context) (string, error) {
	out, err := r.git(ctx, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

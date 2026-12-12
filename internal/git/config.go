package git

import (
	"context"
	"strings"
)

// UserName is git's user.name, and whether it is set.
func (r Repo) UserName(ctx context.Context) (string, bool, error) {
	return r.config(ctx, "user.name")
}

// config is the value git's config holds for key, and whether it is set.
func (r Repo) config(ctx context.Context, key string) (string, bool, error) {
	out, ok, err := r.query(ctx, "config", "--get", key)
	if !ok {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), true, nil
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

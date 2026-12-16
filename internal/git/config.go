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

// GlobalSetting is the setting key holds in the person's global git config,
// and whether it holds one: the last value, where it holds several.
func (r Repo) GlobalSetting(ctx context.Context, key string) (string, bool, error) {
	out, ok, err := r.query(ctx, "config", "--global", "--get", key)
	if !ok {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

// GlobalSettings are the settings in the person's global git config whose
// keys match pattern, a regular expression as git config takes it, each the
// last value its key holds. A global config that isn't there holds none.
func (r Repo) GlobalSettings(ctx context.Context, pattern string) (map[string]string, error) {
	out, _, err := r.query(ctx, "config", "--global", "--null", "--get-regexp", pattern)
	if err != nil {
		return nil, err
	}
	held := make(map[string]string)
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if entry != "" {
			key, value, _ := strings.Cut(entry, "\n")
			held[key] = value
		}
	}
	return held, nil
}

// SetGlobal sets key to value in the person's global git config, in place of
// every value it held.
func (r Repo) SetGlobal(ctx context.Context, key, value string) error {
	_, err := r.git(ctx, "config", "--global", "--replace-all", key, value)
	return err
}

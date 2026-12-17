package git

import (
	"context"
	"fmt"
	"slices"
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

// Setting is a value git's config holds, with the scope of the config
// holding it, as git config --show-scope names it: global, local, worktree,
// system or command.
type Setting struct {
	Value string
	Scope string
}

// Setting is the setting key holds as git reads it in the repository, the
// repository's own config over the global one, and whether any holds one:
// the last value, where it holds several.
func (r Repo) Setting(ctx context.Context, key string) (Setting, bool, error) {
	out, ok, err := r.query(ctx, "config", "--show-scope", "--get", key)
	if !ok {
		return Setting{}, false, err
	}
	scope, value, found := strings.Cut(strings.TrimSuffix(string(out), "\n"), "\t")
	if !found {
		return Setting{}, false, fmt.Errorf("git config --show-scope --get %s printed %q, not a scope and a value", key, out)
	}
	return Setting{Value: value, Scope: scope}, true, nil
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
	return r.settings(ctx, "--global", pattern)
}

// LocalSettings are the settings in the repository's own git config, which
// every worktree shares, whose keys match pattern, a regular expression as
// git config takes it, each the last value its key holds.
func (r Repo) LocalSettings(ctx context.Context, pattern string) (map[string]string, error) {
	return r.settings(ctx, "--local", pattern)
}

// settings are the settings in the git config of scope, a git config flag
// such as --global, whose keys match pattern, each the last value its key
// holds, read in one run of git.
func (r Repo) settings(ctx context.Context, scope, pattern string) (map[string]string, error) {
	out, _, err := r.query(ctx, "config", scope, "--null", "--get-regexp", pattern)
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

// SetLocal sets key to value in the repository's own git config, which every
// worktree shares, in place of every value it held.
func (r Repo) SetLocal(ctx context.Context, key, value string) error {
	_, err := r.git(ctx, "config", "--local", "--replace-all", key, value)
	return err
}

// RunsConfigHooks reports whether git runs hooks set in its config, as
// hook.<name>.event and hook.<name>.command: asked of git inside the
// repository with a hook given for the one run, which git hook list names
// where it does. A git without git hook list, which exits 1 for a command
// it doesn't know and 129 for a subcommand, doesn't; nor one that lists no
// hooks, exiting 1.
func (r Repo) RunsConfigHooks(ctx context.Context) (bool, error) {
	out, err := r.git(ctx, "-c", "hook.ledger-probe.event=pre-commit", "-c", "hook.ledger-probe.command=true", "hook", "list", "pre-commit")
	if err != nil && ctx.Err() == nil && (exitedWith(err, 1) || exitedWith(err, 129)) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.Contains(strings.Split(string(out), "\n"), "ledger-probe"), nil
}

// RemoteURL is the URL of remote, by its name, as git reads it, rewritten
// by any url.<base>.insteadOf, and whether the repository has such a
// remote.
func (r Repo) RemoteURL(ctx context.Context, remote string) (string, bool, error) {
	out, err := r.git(ctx, "remote", "get-url", remote)
	if err != nil && ctx.Err() == nil && exitedWith(err, 2) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), true, nil
}

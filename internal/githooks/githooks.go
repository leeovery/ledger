// Package githooks holds the git hooks Ledger installs, so the record is
// checked before every commit, merge and push.
package githooks

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/leeovery/ledger/internal/git"
)

// Dir is the folder at the repository's root the hooks are written to, and
// core.hooksPath names.
const Dir = ".githooks"

// Perm is the hooks' permissions: git runs a hook only if it can execute it.
const Perm fs.FileMode = 0o755

// TurnedOn reports whether hooksPath, core.hooksPath as git holds it, is
// Dir at the root of the checkout at root: absolute, or relative to root, as
// git reads it.
func TurnedOn(hooksPath, root string) bool {
	if !filepath.IsAbs(hooksPath) {
		hooksPath = filepath.Join(root, hooksPath)
	}
	return filepath.Clean(hooksPath) == filepath.Join(root, Dir)
}

// On reports whether the git hooks of the repository, whose checkout's
// root is repo.Dir, check the record: core.hooksPath is Dir at the root, or
// the pre-commit and pre-push hooks git runs in their place, wherever
// core.hooksPath puts them, each call ledger check.
func On(ctx context.Context, repo git.Repo) (bool, error) {
	hooksPath, set, err := repo.HooksPath(ctx)
	if err != nil {
		return false, err
	}
	if set && TurnedOn(hooksPath, repo.Dir) {
		return true, nil
	}
	dir, err := repo.HooksDir(ctx)
	if err != nil {
		return false, err
	}
	return callsCheck(filepath.Join(dir, "pre-commit")) && callsCheck(filepath.Join(dir, "pre-push")), nil
}

// callsCheck reports whether the hook at path is one git runs, a file it
// can execute, that calls ledger check. A hook that can't be read calls
// nothing.
func callsCheck(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return false
	}
	script, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(script), "ledger check")
}

// Hook is one git hook: its file name in Dir, and its script.
type Hook struct {
	Name   string
	Script string
}

// Hooks are the git hooks Ledger installs. pre-commit and pre-merge-commit
// check what the commit will hold, and pre-push each tip it pushes.
func Hooks() []Hook {
	return []Hook{
		{Name: "pre-commit", Script: preCommit},
		{Name: "pre-merge-commit", Script: preMergeCommit},
		{Name: "pre-push", Script: prePush},
	}
}

const preCommit = `#!/bin/sh
# Ledger: refuse a commit that breaks the design record.
exec ledger check --staged
`

const preMergeCommit = `#!/bin/sh
# Ledger: a merge git makes itself skips pre-commit, so the record is checked here too.
exec ledger check --staged
`

// prePush reads git's lines on stdin, one for each ref pushed: its local
// ref, its tip, the remote ref and the remote's tip. A tip of zeros is a ref
// deleted, so there is nothing to check. The remote, its first argument,
// and the remote's ref and tip let the check hold a pushed tip of the
// default branch to what the remote held of it.
const prePush = `#!/bin/sh
# Ledger: rebases run no commit hooks, so each pushed tip is checked as it leaves.
# Only tips: a bad commit followed by one that mends it passes.
status=0
while read -r local_ref local_sha remote_ref remote_sha; do
	case "$local_sha" in
	*[!0]*)
		if ! ledger check --commit "$local_sha" --remote "$1" --remote-ref "$remote_ref" --remote-sha "$remote_sha"; then
			echo "pre-push: $local_ref ($local_sha) fails ledger check" >&2
			status=1
		fi
		;;
	esac
done
exit $status
`

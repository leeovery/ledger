// Package githooks holds the git hooks Ledger installs, so the record is
// checked before every commit, merge and push, and says whether the hooks
// git runs are those, and what to do where they aren't.
package githooks

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Perm is the hooks' permissions: git runs a hook only if it can execute it.
const Perm fs.FileMode = 0o755

// The hooks Ledger installs, by name.
const (
	PreCommit      = "pre-commit"
	PreMergeCommit = "pre-merge-commit"
	PrePush        = "pre-push"
)

// Names are the hooks Ledger installs, in the order git runs them.
func Names() []string {
	return []string{PreCommit, PreMergeCommit, PrePush}
}

// Call is what one of Ledger's hooks runs: the ledger at Binary, and, for
// pre-push alone, Git LFS's pre-push after Ledger's check passes.
type Call struct {
	Binary string // a whole path
	LFS    bool
}

// Script is Ledger's hook of the name making the call: one line after the
// shebang, handing git's call to ledger hook, so the checks live in the
// binary and an upgrade reaches every project.
func (c Call) Script(name string) string {
	return "#!/bin/sh\nexec " + quote(c.Binary) + " " + c.command(name) + "\n"
}

// command is what the hook of the name runs after the binary: ledger hook,
// given what git gives the hook.
func (c Call) command(name string) string {
	switch {
	case name == PrePush && c.LFS:
		return `hook pre-push --lfs "$@"`
	case name == PrePush:
		return `hook pre-push "$@"`
	}
	return "hook " + name
}

// ParseHook reads the script of a hook of the name as one of Ledger's: the
// call it makes, and whether it is Ledger's at all. It is Ledger's only as
// Call.Script writes it, line for line, with any whole path to a binary
// named ledger: a carriage return, a line joined to it or a line after it
// may keep its line from running, or running with git's stdin.
func ParseHook(name string, script []byte) (Call, bool) {
	lines := strings.Split(strings.TrimSuffix(string(script), "\n"), "\n")
	if len(lines) != 2 || lines[0] != "#!/bin/sh" {
		return Call{}, false
	}
	rest, ok := strings.CutPrefix(lines[1], "exec ")
	if !ok {
		return Call{}, false
	}
	binary, rest, ok := unquote(rest)
	if !ok || !filepath.IsAbs(binary) || filepath.Base(binary) != "ledger" {
		return Call{}, false
	}
	for _, c := range []Call{{Binary: binary}, {Binary: binary, LFS: true}} {
		if rest == " "+c.command(name) {
			return c, true
		}
	}
	return Call{}, false
}

// quote is s as one shell word, in single quotes.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// unquote reads the shell word quote writes from the start of s: the
// string it quotes, and what follows it.
func unquote(s string) (string, string, bool) {
	rest, ok := strings.CutPrefix(s, "'")
	if !ok {
		return "", "", false
	}
	var word strings.Builder
	for {
		part, after, found := strings.Cut(rest, "'")
		if !found {
			return "", "", false
		}
		word.WriteString(part)
		next, escaped := strings.CutPrefix(after, `\''`)
		if !escaped {
			return word.String(), after, true
		}
		word.WriteString("'")
		rest = next
	}
}

// IsLFSStock reports whether script is the hook of the name git lfs
// install writes: a shebang, a line that stops where git-lfs isn't on the
// PATH, its wording changing between versions, and git lfs running the
// hook of the name.
func IsLFSStock(name string, script []byte) bool {
	lines := strings.Split(strings.TrimSuffix(string(script), "\n"), "\n")
	return len(lines) == 3 &&
		lines[0] == "#!/bin/sh" &&
		strings.HasPrefix(lines[1], "command -v git-lfs >/dev/null 2>&1 || {") &&
		strings.HasSuffix(lines[1], "exit 2; }") &&
		lines[2] == "git lfs "+name+` "$@"`
}

// There reports whether anything is at path: a file, a folder, or a link,
// even one that leads nowhere, which is there but isn't Ledger's.
func There(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Runnable reports whether the file at path can be run: a file, through
// any link, that is executable.
func Runnable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

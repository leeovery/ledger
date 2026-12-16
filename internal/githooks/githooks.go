// Package githooks holds Ledger's git hooks, entries in the repository's
// git config that check the record before every commit, merge and push,
// and their status: whether they're on, and what to do where they aren't.
package githooks

import (
	"os"
	"strings"
)

// The hooks Ledger's entries run on, by name.
const (
	PreCommit      = "pre-commit"
	PreMergeCommit = "pre-merge-commit"
	PrePush        = "pre-push"
)

// Names are the hooks Ledger's entries run on, in the order git runs them.
func Names() []string {
	return []string{PreCommit, PreMergeCommit, PrePush}
}

// Quote is s as one shell word, in single quotes.
func Quote(s string) string {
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

// Runnable reports whether the file at path can be run: a file, through
// any link, that is executable.
func Runnable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

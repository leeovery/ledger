package check

import (
	"context"
	"fmt"
	"slices"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// keptEncrypted is why a file of a record kept encrypted holds a plain
// line, and the first step of every fix for it.
const keptEncrypted = "in a record kept encrypted, as git ran without Ledger's filter: " +
	"run any ledger command, which sets the filter up, then "

// storedPlain is what a check of the index says of a file git stored with
// a line left plain.
const storedPlain = "stored plain " + keptEncrypted + "git add --renormalize .ledger, and commit"

// renormalize is what stores each file of the record again, through the
// filter, into the commit being rewritten.
const renormalize = "git add --renormalize .ledger && git commit --amend --no-edit"

// plainLines are the files in t, read out of git as it stores them, that
// Ledger's filter seals and that hold a line not in stored form, each named
// by its first such line: a machine without the filter, or without Ledger,
// stored them plain (D104).
func plainLines(t git.Tree) ([]Finding, error) {
	var found []Finding
	for _, f := range t.Files() {
		if !filter.Seals(f) {
			continue
		}
		data, err := t.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if line, ok := crypt.FirstPlain(data); ok {
			found = append(found, Finding{File: f, Line: line, Text: storedPlain})
		}
	}
	return found, nil
}

// StoredPlainSent is the first of the commits a push of local sends that
// stored a file of the record with a line left plain, as git.ChangesSent
// finds them from held, what the remote holds at the ref, on remote: a
// finding naming the file's first such line, the commit, and how to rewrite
// the commit, as history keeps a plain line however many commits cover it
// (D104). It is for a tip whose settings keep the record encrypted; each
// commit is judged by its own settings, and by the files it changed. It is
// false where none stored a plain line.
func StoredPlainSent(ctx context.Context, repo git.Repo, local, held, remote string) (Finding, bool, error) {
	changes, err := repo.ChangesSent(ctx, local, held, remote, []string{project.Dir})
	if err != nil {
		return Finding{}, false, err
	}
	for _, c := range changes {
		found, err := storedPlainBy(ctx, repo, c)
		if err != nil || len(found) > 0 {
			return firstOf(ctx, repo, c.Commit, found, err)
		}
	}
	return Finding{}, false, nil
}

// storedPlainBy are the files c's commit changed, of those the filter seals,
// that it stored with a line left plain, where its own settings keep the
// record encrypted.
func storedPlainBy(ctx context.Context, repo git.Repo, c git.Change) ([]Finding, error) {
	sealed := slices.DeleteFunc(slices.Clone(c.Files), func(f string) bool { return !filter.Seals(f) })
	if len(sealed) == 0 {
		return nil, nil
	}
	t, err := repo.CommitTree(ctx, c.Commit, append([]string{settings.File}, sealed...), everything)
	if err != nil || !project.EncryptedIn(t) {
		return nil, err
	}
	return plainLines(t)
}

// firstOf is the first of found, in commit, worded with how to rewrite it.
func firstOf(ctx context.Context, repo git.Repo, commit string, found []Finding, err error) (Finding, bool, error) {
	if err != nil {
		return Finding{}, false, err
	}
	fix, err := rewriting(ctx, repo, commit)
	if err != nil {
		return Finding{}, false, err
	}
	f := found[0]
	f.Text = fmt.Sprintf("stored plain by commit %s, %s%s", commit, keptEncrypted, fix)
	return f, true, nil
}

// rewriting is how to rewrite commit with the record stored again through
// the filter, rather than cover it with another: amend it where it is
// HEAD, else rebase from it, amending each commit in turn. The rebase
// merges with git's renormalize option: a later commit's change is taken
// against its old parent, whose lines were plain where the rewritten
// parent's are sealed, and without it every such line conflicts.
func rewriting(ctx context.Context, repo git.Repo, commit string) (string, error) {
	head, _, err := repo.Commit(ctx, "HEAD")
	if err != nil {
		return "", err
	}
	if commit == head {
		return "rewrite it: " + renormalize, nil
	}
	from := commit + "^"
	_, hasParent, err := repo.Commit(ctx, from)
	if err != nil {
		return "", err
	}
	if !hasParent {
		from = "--root"
	}
	return fmt.Sprintf("rewrite it and the commits after it: git rebase -X renormalize --exec '%s' %s", renormalize, from), nil
}

func everything(string) bool { return true }

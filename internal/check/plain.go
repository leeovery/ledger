package check

import (
	"context"
	"fmt"
	"slices"
	"strings"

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

// Sent is what a push sends of one ref: the local ref, such as
// refs/heads/main, and its commit, and the commit the remote, by its name,
// holds at the ref it updates, zeros where it holds none.
type Sent struct {
	Ref, Tip, Held, Remote string
}

// StoredPlainSent is the first of the commits a push sends that stored a
// file of the record with a line left plain, as git.ChangesSent finds them:
// those no ref of the remote holds, each judged by the files it changed, a
// merge by those that differ from every parent, as it resolved them. Each
// is judged by its own settings, for a tip whose settings keep the record
// encrypted. It gives a finding naming the file's first such line, the
// commit, and how to rewrite the commit, as history keeps a plain line
// however many commits cover it (D104); false where none stored one.
func StoredPlainSent(ctx context.Context, repo git.Repo, s Sent) (Finding, bool, error) {
	changes, err := repo.ChangesSent(ctx, s.Tip, s.Held, s.Remote, []string{project.Dir})
	if err != nil {
		return Finding{}, false, err
	}
	commit, f, found, err := firstStoredPlain(ctx, repo, changes)
	if !found {
		return Finding{}, false, err
	}
	f, err = rewritten(ctx, repo, commit, s, f)
	return f, err == nil, err
}

// firstStoredPlain is the first of changes, in order, whose commit stored a
// file of the record with a line left plain, by its commit, with the first
// line it left plain, and whether there is one.
func firstStoredPlain(ctx context.Context, repo git.Repo, changes []git.Change) (string, Finding, bool, error) {
	for _, c := range changes {
		found, err := storedPlainBy(ctx, repo, c)
		if err != nil {
			return "", Finding{}, false, err
		}
		if len(found) > 0 {
			return c.Commit, found[0], true, nil
		}
	}
	return "", Finding{}, false, nil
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

// rewritten is f, found in commit, which s sends, worded with how to
// rewrite the commit.
func rewritten(ctx context.Context, repo git.Repo, commit string, s Sent, f Finding) (Finding, error) {
	fix, err := rewriting(ctx, repo, commit, s)
	f.Text = fmt.Sprintf("stored plain by commit %s, %s%s", commit, keptEncrypted, fix)
	return f, err
}

// rewriting is how to rewrite commit, which s sends, with the record stored
// again through the filter, rather than cover it with another. A command is
// given only where s's ref is the branch checked out and no merge lies from
// the commit to its tip, as a rebase flattens merges: amend the tip, else
// rebase the branch from the commit, amending each commit in turn.
// Elsewhere it says to rewrite the branch from the commit.
func rewriting(ctx context.Context, repo git.Repo, commit string, s Sent) (string, error) {
	branch := strings.TrimPrefix(s.Ref, "refs/heads/")
	by := "rewrite " + branch + " from that commit, storing " + project.Dir + "/ again through the filter, before pushing it"
	checkedOut, err := repo.CheckedOut(ctx)
	if err != nil || checkedOut != s.Ref {
		return by, err
	}
	if commit == s.Tip {
		return "rewrite it: " + renormalize, nil
	}
	from, hasParent, err := repo.Commit(ctx, commit+"^")
	if err != nil {
		return "", err
	}
	rebase := commit + "^"
	if !hasParent {
		from, rebase = commit, "--root" // a root commit is never a merge
	}
	merges, err := repo.MergesBetween(ctx, from, s.Tip)
	if err != nil || merges {
		return by, err
	}
	// The rebase merges with git's renormalize option: a later commit's
	// change is taken against its old parent, whose lines were plain where
	// the rewritten parent's are sealed, and without it every such line
	// conflicts.
	return fmt.Sprintf("rewrite it and the commits after it: git rebase -X renormalize --exec '%s' %s %s", renormalize, rebase, branch), nil
}

func everything(string) bool { return true }

package record

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
)

// Commits are the commits of the repository the record is in, which
// entries name.
type Commits interface {
	// Commit is the full hash of the commit c names, given by a hash, short
	// or full, and whether the repository holds one.
	Commit(ctx context.Context, c string) (Commit, bool, error)
	// CommitHolds reports whether the commit c holds a file at path, a path
	// from the repository's root.
	CommitHolds(ctx context.Context, c Commit, path string) (bool, error)
}

// Commit is a commit an entry names in commits, by its full hash: code,
// config included, is named so, never by a path (D8c446).
type Commit string

// fullHash is a commit's full hash: SHA-1's 40 hex digits, or SHA-256's 64.
var fullHash = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// shortLength is how many of a hash's characters show prints.
const shortLength = 12

// Short is the commit's first 12 characters, as show prints it.
func (c Commit) Short() string {
	return string(c[:min(len(c), shortLength)])
}

// formError is the problem with c, if there is one: the record holds a
// commit by its full hash, as add writes it.
func (c Commit) formError() error {
	if !fullHash.MatchString(string(c)) {
		return fmt.Errorf("commits must each be a commit's full hash, as ledger add writes it, not %q", c)
	}
	return nil
}

// resolveCommits is e with each of its commits, given by a hash, short or
// full, or anything git reads as a commit, as its full hash. It refuses one
// the repository doesn't hold, naming it.
func resolveCommits(ctx context.Context, e Entry, repo Commits) (Entry, error) {
	for i, given := range e.Commits {
		full, ok, err := repo.Commit(ctx, string(given))
		switch {
		case err != nil:
			return Entry{}, fmt.Errorf("commits %s can't be read: %w", given, err)
		case !ok:
			return Entry{}, fmt.Errorf("commits %s names no commit this repository holds: give one by its hash, long enough to name only it", given)
		}
		e.Commits[i] = full
	}
	return e, nil
}

// NamesCommits reports whether the entry on any of lines names a commit.
func NamesCommits(lines []Line) bool {
	return slices.ContainsFunc(lines, func(l Line) bool { return len(l.Entry.Commits) > 0 })
}

// Unheld are the problems with the commits the entry on line l names: one
// the repository doesn't hold; and, on a decision naming specs, one holding
// none of them, live or built (D4cez8). A check reports them on any line,
// never refusing it, as a history rewrite can make them true of any line.
func Unheld(ctx context.Context, l Line, repo Commits) []error {
	return unheld(ctx, l, l.Entry.Commits, repo)
}

// Unheld are the problems with the commits the entry on line l names, as
// the package's Unheld finds them, for an entry in force, or a note on one,
// as D71 asks of evidence: the commits of one out of force are history.
func (s *State) Unheld(ctx context.Context, l Line, repo Commits) []error {
	if !s.InForce(l.Entry.ID) {
		return nil
	}
	return unheld(ctx, l, l.Entry.Commits, repo)
}

// unheld are the problems with commits, those the entry on line l names.
func unheld(ctx context.Context, l Line, commits []Commit, repo Commits) []error {
	var found []error
	for _, c := range commits {
		if c.formError() != nil {
			continue // Places refuses it
		}
		if err := commitHeld(ctx, c, l.Entry, repo); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	return found
}

// commitHeld is the problem with c, a commit e names, if there is one: the
// repository doesn't hold it, or e is a decision naming specs and c holds
// none of them, live or built.
func commitHeld(ctx context.Context, c Commit, e Entry, repo Commits) error {
	_, ok, err := repo.Commit(ctx, string(c))
	switch {
	case err != nil:
		return fmt.Errorf("commits %s can't be read: %w", c, err)
	case !ok:
		return fmt.Errorf("commits %s names a commit this repository doesn't hold", c)
	case e.Type != TypeDecision:
		return nil
	}
	return holdsASpec(ctx, c, e.Specs, repo)
}

// holdsASpec is the problem with c, a commit a decision naming specs names,
// if there is one: it holds none of them, live or built. A decision naming
// no specs has none.
func holdsASpec(ctx context.Context, c Commit, specs []SpecName, repo Commits) error {
	var looked []string
	for _, n := range specs {
		if n.formError() != nil {
			continue // Places refuses it
		}
		for _, at := range []string{n.Live(), n.Built()} {
			held, err := repo.CommitHolds(ctx, c, path.Join(Dir, at))
			if err != nil || held {
				return err
			}
			looked = append(looked, at)
		}
	}
	if len(looked) == 0 {
		return nil
	}
	return fmt.Errorf("commits %s holds none of the decision's specs: it holds no %s", c, OrList(looked))
}

func commits(list []string) []Commit {
	if len(list) == 0 {
		return nil
	}
	out := make([]Commit, len(list))
	for i, s := range list {
		out[i] = Commit(s)
	}
	return out
}

func commitStrings(list []Commit) []string {
	if len(list) == 0 {
		return nil
	}
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = string(c)
	}
	return out
}

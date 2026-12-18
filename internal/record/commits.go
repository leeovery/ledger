package record

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Commits are the commits of the repository the record is in, which
// entries name.
type Commits interface {
	// Commit is the full hash of the commit c names, given by a hash, short
	// or full, and whether the repository holds one.
	Commit(ctx context.Context, c string) (Commit, bool, error)
	// Holds reports which of objects the repository holds, asked of it at
	// once however many there are.
	Holds(ctx context.Context, objects []Object) (map[Object]bool, error)
	// Shallow reports whether the repository is a shallow clone, which lacks
	// the commits older than it fetched.
	Shallow(ctx context.Context) (bool, error)
}

// Object is what a commit holds that a check asks after: the commit itself,
// where Path is "", or the file it holds at Path, a path from the
// repository's root.
type Object struct {
	Commit Commit
	Path   string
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
// full, or anything git reads as a commit, as its full hash, each once, in
// the order given, and a moved entry's to, where it moves a commit, as its
// full hash too. It refuses one the repository doesn't hold, naming it, and
// where moves took a full hash it doesn't hold to another, naming that.
func resolveCommits(ctx context.Context, e Entry, repo Commits, moves Moves) (Entry, error) {
	var resolved []Commit
	for _, given := range e.Commits {
		full, err := resolveCommit(ctx, "commits", given, repo, moves)
		if err != nil {
			return Entry{}, err
		}
		if !slices.Contains(resolved, full) {
			resolved = append(resolved, full)
		}
	}
	e.Commits = resolved
	if e.Type == TypeMoved && e.Commit != "" {
		to, err := resolveCommit(ctx, "to", Commit(e.To), repo, moves)
		if err != nil {
			return Entry{}, err
		}
		e.To = string(to)
	}
	return e, nil
}

// resolveCommit is the full hash of the commit given, in field, names, as
// resolveCommits reads each.
func resolveCommit(ctx context.Context, field string, given Commit, repo Commits, moves Moves) (Commit, error) {
	full, ok, err := repo.Commit(ctx, string(given))
	switch {
	case err != nil:
		return "", fmt.Errorf("%s %s can't be read: %w", field, given, err)
	case ok:
		return full, nil
	}
	if to := moves.commit(given, beforeEvery); to != given {
		return "", fmt.Errorf("%s %s names no commit this repository holds; a move took it to %s, after a history rewrite: name that, where it is now",
			field, given, to)
	}
	return "", unresolved(ctx, field, given, repo)
}

// unresolved is the refusal of given, a commit the field names that the
// repository doesn't hold: in a shallow clone, one older than its history
// reaches, it may be.
func unresolved(ctx context.Context, field string, given Commit, repo Commits) error {
	shallow, err := repo.Shallow(ctx)
	switch {
	case err != nil:
		return fmt.Errorf("%s %s can't be read: %w", field, given, err)
	case shallow:
		return fmt.Errorf("%s %s names no commit this repository holds, but it is a shallow clone, "+
			"so the commit may be older than the history it fetched: git fetch --unshallow fetches the rest", field, given)
	}
	return fmt.Errorf("%s %s names no commit this repository holds: give one by its hash, long enough to name only it", field, given)
}

// CommitsTested are the lines among lines whose commits a check tests, of
// a log that doesn't replay, so can't say which entries are in force: each
// naming a commit.
func CommitsTested(lines []Line) []Line {
	return slices.DeleteFunc(slices.Clone(lines), func(l Line) bool { return len(formed(l.Entry.Commits)) == 0 })
}

// CommitsTested are the package's CommitsTested of an entry in force, or a
// note on one, as D71 tests evidence: the commits of an entry out of force
// are history.
func (s *State) CommitsTested(lines []Line) []Line {
	return slices.DeleteFunc(CommitsTested(lines), func(l Line) bool { return !s.InForce(l.Entry.ID) })
}

// Unheld are the problems with the commits the entries on lines name, each
// where moves says it is now: one the repository doesn't hold; and, on a
// sign-off or a scrapping, as SignsOff reads it, one holding none of its
// specs, live or built (D4cez8). Any other entry's code commits are only
// held.
// The repository is asked of them all at once. A check reports them, never
// refusing a line, as a history rewrite can make them true of any line.
func Unheld(ctx context.Context, lines []Line, moves Moves, repo Commits) ([]error, error) {
	var asked []Object
	seen := make(map[Object]bool)
	for _, l := range lines {
		for _, c := range formed(l.Entry.Commits) {
			now := moves.commit(c, l.Entry.line)
			for _, o := range append([]Object{{Commit: now}}, specsTested(now, l.Entry)...) {
				if !seen[o] {
					seen[o] = true
					asked = append(asked, o)
				}
			}
		}
	}
	held, err := repo.Holds(ctx, asked)
	if err != nil {
		return nil, fmt.Errorf("the commits the record names couldn't be tested: %w", err)
	}
	var found []error
	for _, l := range lines {
		for _, c := range formed(l.Entry.Commits) {
			if err := commitHeld(Moved{Recorded: string(c), Now: string(moves.commit(c, l.Entry.line))}, l.Entry, held); err != nil {
				found = append(found, l.refuse(err))
			}
		}
	}
	return found, nil
}

// formed are the commits among commits in their form, each a full hash:
// Places refuses any other, so nothing is asked of it.
func formed(commits []Commit) []Commit {
	return slices.DeleteFunc(slices.Clone(commits), func(c Commit) bool { return c.formError() != nil })
}

// specsTested are the specs, live and built, as c would hold them, that a
// commit e names must hold one of: a sign-off's or a scrapping's, as
// SignsOff reads it; none for any other entry.
func specsTested(c Commit, e Entry) []Object {
	if !SignsOff(e) {
		return nil
	}
	return SpecObjects(c, e.Specs)
}

// commitHeld is the problem with c, a commit e names, if there is one, as
// held says what the repository holds of where c is now: it doesn't hold
// it, or e is a sign-off or a scrapping and it holds none of its specs,
// live or built.
func commitHeld(c Moved, e Entry, held map[Object]bool) error {
	now := Commit(c.Now)
	if !held[Object{Commit: now}] {
		return fmt.Errorf("commits %s names a commit this repository doesn't hold: if a history rewrite replaced it, record the move to the commit "+
			"that took its place, its said the heading of today's session file where the rewrite is talked of: ledger add %s", c, movedInput(offeredMove{Commit: c.Now, To: "<new commit>"}))
	}
	specs := specsTested(now, e)
	if len(specs) == 0 || HoldsASpec(now, e.Specs, held) {
		return nil
	}
	looked := make([]string, len(specs))
	for i, o := range specs {
		looked[i] = strings.TrimPrefix(o.Path, Dir+"/")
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

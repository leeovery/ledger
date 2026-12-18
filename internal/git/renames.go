package git

import (
	"context"
	"strings"
)

// Uncommitted is which changes not yet committed a search for renames
// reads, before the history it builds on.
type Uncommitted int

// The changes a search for renames reads beside history.
const (
	UncommittedNone    Uncommitted = iota // a commit's: none
	UncommittedStaged                     // the index's: what is staged
	UncommittedWorking                    // the working tree's: what git tracks there, staged or not
)

// fileChange is a rename or a deletion git saw, by its paths from the
// repository's root: to is "" for a deletion.
type fileChange struct {
	from, to string
}

// renamesArgs are command's arguments for git to name each file renamed or
// deleted, its status then its paths, from the repository's root, each
// ended by a NUL.
func renamesArgs(command string) []string {
	return []string{command, "-M", "--diff-filter=RD", "--name-status", "--no-relative", "--no-color", "-z"}
}

// Renamed is where git saw each of paths, each from the repository's root,
// renamed to, following a chain of renames to its end: in the changes read
// beside tip, as read says, then in the history tip ends, newest first.
// Git is asked of every path at once, the history only where the changes
// leave some path's rename unseen, so a search is two runs at most,
// whatever the number of paths. A path git saw no rename of, or whose
// chain ends in a file git saw deleted since, is left out.
func (r Repo) Renamed(ctx context.Context, tip string, read Uncommitted, paths []string) (map[string]string, error) {
	found := make(map[string]string)
	if tip == "" || len(paths) == 0 {
		return found, nil
	}
	var seen []fileChange // newest first
	if read != UncommittedNone {
		args := renamesArgs("diff")
		if read == UncommittedStaged {
			args = append(args, "--cached")
		}
		out, err := r.git(ctx, append(args, "--end-of-options", tip, "--")...)
		if err != nil {
			return nil, err
		}
		seen = renamesIn(out)
		found = followRenames(seen, paths)
	}
	if len(found) == len(paths) {
		return found, nil
	}
	out, err := r.git(ctx, append(renamesArgs("log"), "--format=", "--end-of-options", tip, "--")...)
	if err != nil {
		return nil, err
	}
	return followRenames(append(seen, renamesIn(out)...), paths), nil
}

// renamesIn reads the renames and deletions git printed with --name-status
// -z, in order: a rename's status, R and its score, then the path renamed,
// then where to; a deletion's, D, then its path.
func renamesIn(out []byte) []fileChange {
	var fields []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			fields = append(fields, f)
		}
	}
	var found []fileChange
	for i := 0; i+1 < len(fields); {
		switch {
		case strings.HasPrefix(fields[i], "R") && i+2 < len(fields):
			found = append(found, fileChange{from: fields[i+1], to: fields[i+2]})
			i += 3
		case fields[i] == "D":
			found = append(found, fileChange{from: fields[i+1]})
			i += 2
		default:
			return found // nothing else is asked for
		}
	}
	return found
}

// followRenames is where each of paths went, as seen says, newest first:
// its newest change, then each change of where it went made after that
// one, the next after it each time, to the end of the chain. A path whose
// chain ends in a deletion, or that was deleted, not renamed, went nowhere.
func followRenames(seen []fileChange, paths []string) map[string]string {
	found := make(map[string]string)
	for _, p := range paths {
		at := newest(seen, p)
		for at >= 0 && seen[at].to != "" {
			found[p] = seen[at].to
			at = next(seen, at, seen[at].to)
		}
		if at >= 0 {
			delete(found, p)
		}
	}
	return found
}

// newest is the index of the newest change in seen of p: the first; -1
// where none is.
func newest(seen []fileChange, p string) int {
	for i := range seen {
		if seen[i].from == p {
			return i
		}
	}
	return -1
}

// next is the index of the change in seen of p made next after the one at
// index at: the last before it; -1 where none is.
func next(seen []fileChange, at int, p string) int {
	for i := at - 1; i >= 0; i-- {
		if seen[i].from == p {
			return i
		}
	}
	return -1
}

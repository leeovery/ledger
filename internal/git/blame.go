package git

import (
	"context"
	"strconv"
	"strings"
)

// Commits are the full ids of the commits revs name, each given by a hash,
// short or full, or anything git reads as a commit, in order: "" for each
// that names none, or more than one, asked of git in one run however many
// there are.
func (r Repo) Commits(ctx context.Context, revs []string) ([]string, error) {
	names := make([]string, len(revs))
	for i, rev := range revs {
		names[i] = rev + "^{commit}"
	}
	return r.objects(ctx, names)
}

// LineCommits are the commits that last changed each line of the file at
// path, from the root of the checkout Dir is, as the commit rev holds it,
// so first held the line as it reads there: the first line's first. It is
// git blame, read in one run, so reads the file as git stores it, line for
// line. Each commit of past, a full id, is blamed past, as git blame
// --ignore-rev does: a line one of them changed or added is given the
// commit before it that git matches the line to, by likeness and place, and
// one git matches to none stays its own. rev is a commit's id, or HEAD: git
// blame reads no option ending before it.
func (r Repo) LineCommits(ctx context.Context, rev, path string, past []string) ([]string, error) {
	args := []string{"blame", "--porcelain"}
	for _, c := range past {
		args = append(args, "--ignore-rev", c)
	}
	out, err := r.git(ctx, append(args, rev, "--", path)...)
	if err != nil {
		return nil, err
	}
	return blamed(string(out)), nil
}

// CommitDays are the days each of commits, each a commit's full id, was
// written, its author's date, as YYYY-MM-DD in its author's time, which a
// rebase keeps, by the id, read from git log in one run.
func (r Repo) CommitDays(ctx context.Context, commits []string) (map[string]string, error) {
	days := make(map[string]string, len(commits))
	if len(commits) == 0 {
		return days, nil
	}
	out, err := r.gitWith(ctx, []byte(strings.Join(commits, "\n")+"\n"), "log", "--no-walk=unsorted", "--stdin", "--format=%H %as")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(out)) {
		if id, day, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			days[id] = day
		}
	}
	return days, nil
}

// Edit is what a commit changed in a file: the commit and its parents, and
// the lines it removed and those it added, in order, each without its line
// end.
type Edit struct {
	Parented
	Removed, Added []string
}

// Edits are what each commit revs hold changed in the file at path, from
// the repository's root, newest first, read from git log in one run, every
// side of a merge followed. A merge is listed with no lines, as git log
// shows none of its changes.
func (r Repo) Edits(ctx context.Context, revs []string, path string) ([]Edit, error) {
	args := []string{"log", "--full-history", "-p", "-U0", "--format=%H %P", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--end-of-options"}
	args = append(append(args, revs...), "--")
	out, err := r.git(ctx, append(args, pathspecs([]string{path})...)...)
	if err != nil {
		return nil, err
	}
	return edited(string(out)), nil
}

// edited reads git log -p -U0 --format="%H %P"'s answer: each commit's id
// and its parents' on a line of their own, then its diff, whose hunks each
// follow an @@ line, a line removed after a "-", one added after a "+", and
// git's note of a missing line end after a backslash.
func edited(out string) []Edit {
	var edits []Edit
	inHunk := false
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if inHunk && line != "" && strings.ContainsRune("-+\\", rune(line[0])) {
			e := &edits[len(edits)-1]
			switch line[0] {
			case '-':
				e.Removed = append(e.Removed, line[1:])
			case '+':
				e.Added = append(e.Added, line[1:])
			}
			continue
		}
		ids := strings.Fields(line)
		inHunk = strings.HasPrefix(line, "@@") && len(edits) > 0
		if len(ids) > 0 && allHashes(ids) {
			edits = append(edits, Edit{Commit: ids[0], Parents: ids[1:]})
		}
	}
	return edits
}

// allHashes reports whether each of ids is an object's full id.
func allHashes(ids []string) bool {
	for _, id := range ids {
		if !isHash(id) {
			return false
		}
	}
	return true
}

// blamed reads git blame --porcelain's answer: each line's header, its
// commit's id, the line it had there and the line it has now, then the
// commit's details the first time it is named, then the line's text after
// a tab.
func blamed(out string) []string {
	var commits []string
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if strings.HasPrefix(line, "\t") || len(fields) < 3 || !isHash(fields[0]) {
			continue
		}
		final, err := strconv.Atoi(fields[2])
		if err != nil || final < 1 {
			continue
		}
		for len(commits) < final {
			commits = append(commits, "")
		}
		commits[final-1] = fields[0]
	}
	return commits
}

// isHash reports whether s is an object's full id: SHA-1's 40 hex digits,
// or SHA-256's 64.
func isHash(s string) bool {
	return (len(s) == 40 || len(s) == 64) && only(s, hexDigits)
}

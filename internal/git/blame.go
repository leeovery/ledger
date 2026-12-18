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
// line. rev is a commit's id, or HEAD: git blame reads no option ending
// before it.
func (r Repo) LineCommits(ctx context.Context, rev, path string) ([]string, error) {
	out, err := r.git(ctx, "blame", "--porcelain", rev, "--", path)
	if err != nil {
		return nil, err
	}
	return blamed(string(out)), nil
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

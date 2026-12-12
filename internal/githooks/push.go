package githooks

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
)

// RefUpdate is one ref a push sends, as git gives the pre-push hook a line
// for it: the local ref and its commit, and the remote's ref and the commit
// it holds there now, zeros where it holds none.
type RefUpdate struct {
	LocalRef, LocalSHA   string
	RemoteRef, RemoteSHA string
}

// commits says whether a rev names a commit, through any tag.
type commits interface {
	Commit(ctx context.Context, rev string) (string, bool, error)
}

// PushedTips reads git's lines to the pre-push hook, one for each ref the
// push sends, and gives each that pushes a commit: it skips a deletion,
// whose local commit is zeros, and a tag of a tree or a blob, which holds
// no record to check. A line that isn't four fields is refused.
func PushedTips(ctx context.Context, repo commits, r io.Reader) ([]RefUpdate, error) {
	updates, err := readUpdates(r)
	if err != nil {
		return nil, err
	}
	var tips []RefUpdate
	for _, u := range updates {
		if deletes(u) {
			continue
		}
		_, commit, err := repo.Commit(ctx, u.LocalSHA)
		if err != nil {
			return nil, err
		}
		if commit {
			tips = append(tips, u)
		}
	}
	return tips, nil
}

// readUpdates reads git's lines to the pre-push hook, one for each ref the
// push sends.
func readUpdates(r io.Reader) ([]RefUpdate, error) {
	var updates []RefUpdate
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 4 {
			return nil, fmt.Errorf("git's pre-push line %q isn't a local ref, its commit, a remote ref and its commit", lines.Text())
		}
		updates = append(updates, RefUpdate{LocalRef: fields[0], LocalSHA: fields[1], RemoteRef: fields[2], RemoteSHA: fields[3]})
	}
	if err := lines.Err(); err != nil {
		return nil, fmt.Errorf("read git's pre-push lines: %w", err)
	}
	return updates, nil
}

// deletes reports whether the update deletes the remote ref: its local
// commit is all zeros, of whatever length the repository's ids are.
func deletes(u RefUpdate) bool {
	return strings.Trim(u.LocalSHA, "0") == ""
}

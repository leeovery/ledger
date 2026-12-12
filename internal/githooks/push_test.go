package githooks_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

func TestPushedTips(t *testing.T) {
	const (
		tip     = "1111111111111111111111111111111111111111"
		held    = "2222222222222222222222222222222222222222"
		none    = "0000000000000000000000000000000000000000"
		tip256  = "3333333333333333333333333333333333333333333333333333333333333333"
		none256 = "0000000000000000000000000000000000000000000000000000000000000000"
		tree    = "4444444444444444444444444444444444444444" // a tag of a tree
	)
	repo := knownCommits{tip, held, tip256}
	tests := []struct {
		name  string
		stdin string
		want  []githooks.RefUpdate
	}{
		{name: "nothing pushed", stdin: ""},
		{
			name:  "a branch the remote holds",
			stdin: "refs/heads/main " + tip + " refs/heads/main " + held + "\n",
			want:  []githooks.RefUpdate{{LocalRef: "refs/heads/main", LocalSHA: tip, RemoteRef: "refs/heads/main", RemoteSHA: held}},
		},
		{
			name:  "a branch new to the remote, its commit there zeros",
			stdin: "refs/heads/feature " + tip + " refs/heads/feature " + none + "\n",
			want:  []githooks.RefUpdate{{LocalRef: "refs/heads/feature", LocalSHA: tip, RemoteRef: "refs/heads/feature", RemoteSHA: none}},
		},
		{
			name:  "a branch pushed to a ref of another name",
			stdin: "refs/heads/main " + tip + " refs/heads/trunk " + held + "\n",
			want:  []githooks.RefUpdate{{LocalRef: "refs/heads/main", LocalSHA: tip, RemoteRef: "refs/heads/trunk", RemoteSHA: held}},
		},
		{name: "a deletion, skipped", stdin: "(delete) " + none + " refs/heads/gone " + held + "\n"},
		{name: "a deletion in a repository of SHA-256 ids, skipped", stdin: "(delete) " + none256 + " refs/heads/gone " + tip256 + "\n"},
		{
			name: "several refs, a deletion among them, in git's order",
			stdin: "refs/heads/main " + tip + " refs/heads/main " + held + "\n" +
				"(delete) " + none + " refs/heads/gone " + held + "\n" +
				"refs/tags/v1 " + held + " refs/tags/v1 " + none + "\n",
			want: []githooks.RefUpdate{
				{LocalRef: "refs/heads/main", LocalSHA: tip, RemoteRef: "refs/heads/main", RemoteSHA: held},
				{LocalRef: "refs/tags/v1", LocalSHA: held, RemoteRef: "refs/tags/v1", RemoteSHA: none},
			},
		},
		{
			name: "a tag of a tree or a blob, skipped",
			stdin: "refs/tags/tree " + tree + " refs/tags/tree " + none + "\n" +
				"refs/heads/main " + tip + " refs/heads/main " + held + "\n",
			want: []githooks.RefUpdate{{LocalRef: "refs/heads/main", LocalSHA: tip, RemoteRef: "refs/heads/main", RemoteSHA: held}},
		},
		{
			name:  "a blank line, skipped",
			stdin: "\nrefs/heads/main " + tip + " refs/heads/main " + held,
			want:  []githooks.RefUpdate{{LocalRef: "refs/heads/main", LocalSHA: tip, RemoteRef: "refs/heads/main", RemoteSHA: held}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := githooks.PushedTips(t.Context(), repo, strings.NewReader(tt.stdin))

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("PushedTips(%q) = %+v, %v; want %+v", tt.stdin, got, err, tt.want)
			}
		})
	}
}

func TestPushedTipsRefusesALineThatIsntFourFields(t *testing.T) {
	const stdin = "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main\n"

	_, err := githooks.PushedTips(t.Context(), knownCommits{}, strings.NewReader(stdin))

	want := `git's pre-push line "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main" isn't a local ref, its commit, a remote ref and its commit`
	if err == nil || err.Error() != want {
		t.Errorf("PushedTips(%q) error = %v, want %q", stdin, err, want)
	}
}

func TestPushedTipsFailsWhereGitDoes(t *testing.T) {
	const stdin = "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main 0000000000000000000000000000000000000000\n"
	failing := errors.New("git broke")

	_, err := githooks.PushedTips(t.Context(), brokenGit{failing}, strings.NewReader(stdin))

	if !errors.Is(err, failing) {
		t.Errorf("PushedTips() error = %v, want %v", err, failing)
	}
}

// knownCommits is git knowing these commits, and every other id naming
// something else.
type knownCommits []string

func (k knownCommits) Commit(_ context.Context, rev string) (string, bool, error) {
	if slices.Contains(k, rev) {
		return rev, true, nil
	}
	return "", false, nil
}

// brokenGit is git failing.
type brokenGit struct{ err error }

func (b brokenGit) Commit(context.Context, string) (string, bool, error) { return "", false, b.err }

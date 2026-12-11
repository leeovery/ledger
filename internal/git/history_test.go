package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	verifyHEAD = "rev-parse --verify --quiet --end-of-options HEAD^{commit}"
	originHEAD = "symbolic-ref --quiet --short refs/remotes/origin/HEAD"
	mergeBase  = "merge-base --end-of-options main feature"
	unmerged   = "ls-files --unmerged --full-name -z -- :/"
	hooksPath  = "config --get core.hooksPath"
	originMain = "rev-parse --verify --quiet --end-of-options origin/main^{commit}"
	gitPaths   = "rev-parse --git-path rebase-merge --git-path rebase-apply"
	headCommit = "bb3bce3357bc55e7968c8a9bfea672264f410c28"
)

func TestCommitResolvesARevision(t *testing.T) {
	fake := gittest.New().Seed(verifyHEAD, git.Result{Stdout: sample(t, "rev-parse-verify.stdout")}, nil)

	got, ok, err := git.Repo{Runner: fake}.Commit(t.Context(), "HEAD")

	if err != nil || !ok || got != headCommit {
		t.Errorf("Commit(HEAD) = %q, %v, %v; want %q, true", got, ok, err, headCommit)
	}
}

func TestCommitSaysWhenTheRevisionNamesNoCommit(t *testing.T) {
	fake := gittest.New().Exit(verifyHEAD, 1)

	got, ok, err := git.Repo{Runner: fake}.Commit(t.Context(), "HEAD")

	if err != nil || ok || got != "" {
		t.Errorf("Commit(HEAD) with no commits = %q, %v, %v; want nothing, false", got, ok, err)
	}
}

func TestCommitFailsOnAnyOtherExit(t *testing.T) {
	fake := gittest.New().Seed(verifyHEAD, git.Result{Stderr: sample(t, "not-a-repository.stderr")}, &gittest.ExitError{Code: 128})

	_, _, err := git.Repo{Runner: fake}.Commit(t.Context(), "HEAD")

	if !errors.Is(err, git.ErrNoCheckout) {
		t.Errorf("Commit(HEAD) outside a repository error = %v, want ErrNoCheckout", err)
	}
}

const (
	remoteTip  = "1111111111111111111111111111111111111111"
	localTip   = "2222222222222222222222222222222222222222"
	remotes    = "remote"
	checkedOut = "symbolic-ref --quiet HEAD"
	onAFeature = "refs/heads/feature\n"
)

// verify is how Commit asks whether ref names a commit.
func verify(ref string) string {
	return "rev-parse --verify --quiet --end-of-options " + ref + "^{commit}"
}

func TestDefaultBranch(t *testing.T) {
	remote := git.Branch{Name: "origin/main", Commit: remoteTip}
	local := git.Branch{Name: "main", Commit: localTip}
	// origin is a clone with origin, its HEAD not set, and origin/main.
	origin := func() *gittest.Runner {
		return gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).Stdout(verify("refs/remotes/origin/main"), remoteTip+"\n")
	}
	tests := []struct {
		name string
		fake *gittest.Runner
		want git.DefaultBranch
	}{
		{
			"the branch origin's HEAD names",
			gittest.New().Stdout(remotes, "fork\norigin\n").Stdout(originHEAD, "origin/trunk\n").
				Stdout(verify("refs/remotes/origin/trunk"), remoteTip+"\n").Exit(verify("refs/heads/trunk"), 1),
			git.DefaultBranch{Name: "origin/trunk", Refs: []git.Branch{{Name: "origin/trunk", Commit: remoteTip}}},
		},
		{
			"main where origin's HEAD is not set, the remote one, then the local one",
			origin().Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "origin/main", Refs: []git.Branch{remote, local}},
		},
		{
			"not the local main where it's what's checked out",
			origin().Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, "refs/heads/main\n"),
			git.DefaultBranch{Name: "origin/main", Refs: []git.Branch{remote}},
		},
		{
			"the local main where HEAD is detached, as in a rebase",
			origin().Stdout(verify("refs/heads/main"), localTip+"\n").Exit(checkedOut, 1),
			git.DefaultBranch{Name: "origin/main", Refs: []git.Branch{remote, local}},
		},
		{
			"master where the remote has no main",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).
				Exit(verify("refs/remotes/origin/main"), 1).Exit(verify("refs/heads/main"), 1).
				Stdout(verify("refs/remotes/origin/master"), remoteTip+"\n").Exit(verify("refs/heads/master"), 1),
			git.DefaultBranch{Name: "origin/master", Refs: []git.Branch{{Name: "origin/master", Commit: remoteTip}}},
		},
		{
			"the only remote, where it isn't origin",
			gittest.New().Stdout(remotes, "upstream\n").Stdout("symbolic-ref --quiet --short refs/remotes/upstream/HEAD", "upstream/main\n").
				Stdout(verify("refs/remotes/upstream/main"), remoteTip+"\n").Exit(verify("refs/heads/main"), 1),
			git.DefaultBranch{Name: "upstream/main", Refs: []git.Branch{{Name: "upstream/main", Commit: remoteTip}}},
		},
		{
			"none of two remotes, neither origin",
			gittest.New().Stdout(remotes, "fork\nupstream\n").Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "main", Refs: []git.Branch{local}},
		},
		{
			"the local master where there is no remote",
			gittest.New().Stdout(remotes, "").Exit(verify("refs/heads/main"), 1).
				Stdout(verify("refs/heads/master"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "master", Refs: []git.Branch{{Name: "master", Commit: localTip}}},
		},
		{
			"none where there is neither",
			gittest.New().Stdout(remotes, "").Exit(verify("refs/heads/main"), 1).Exit(verify("refs/heads/master"), 1),
			git.DefaultBranch{Name: "main"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := git.Repo{Runner: tt.fake}.DefaultBranch(t.Context())

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("DefaultBranch() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestDefaultNameOnReadsAURLFromThisCloneAlone(t *testing.T) {
	fake := gittest.New().Stdout(remotes, "origin\n").Exit(verify("refs/heads/main"), 1).Stdout(verify("refs/heads/master"), localTip+"\n")

	got, err := git.Repo{Runner: fake}.DefaultNameOn(t.Context(), "https://example.com/x.git")

	if err != nil || got != "master" {
		t.Errorf("DefaultNameOn(a URL) = %q, %v; want master", got, err)
	}
}

func TestDefaultBasesAreWhereTheTipMeetsEachRef(t *testing.T) {
	const tip = "3333333333333333333333333333333333333333"
	d := git.DefaultBranch{Name: "origin/main", Refs: []git.Branch{{Name: "origin/main", Commit: remoteTip}, {Name: "main", Commit: localTip}}}
	fake := gittest.New().
		Stdout("merge-base --end-of-options "+tip+" "+remoteTip, "4444444444444444444444444444444444444444\n").
		Exit("merge-base --end-of-options "+tip+" "+localTip, 1)

	got, err := git.Repo{Runner: fake}.DefaultBases(t.Context(), d, tip)

	want := []git.Branch{{Name: "origin/main", Commit: "4444444444444444444444444444444444444444"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("DefaultBases() = %+v, %v; want %+v, none where tip shares no history with main", got, err, want)
	}
}

func TestDefaultBaseIsTheNewestMergeBase(t *testing.T) {
	remote := git.Branch{Name: "origin/main", Commit: remoteTip}
	local := git.Branch{Name: "main", Commit: localTip}
	localHolds := "merge-base --is-ancestor --end-of-options " + remoteTip + " " + localTip
	tests := []struct {
		name  string
		bases []git.Branch
		fake  *gittest.Runner
		want  git.Branch
		ok    bool
	}{
		{"the local one's, where it holds the remote one's", []git.Branch{remote, local}, gittest.New().Stdout(localHolds, ""), local, true},
		{"the remote one's, where the two have diverged, or the remote one's is newer", []git.Branch{remote, local},
			gittest.New().Exit(localHolds, 1), remote, true},
		{"the remote one's, where both are one commit", []git.Branch{remote, {Name: "main", Commit: remoteTip}}, gittest.New(), remote, true},
		{"the one there is", []git.Branch{local}, gittest.New(), local, true},
		{"none, where there is none", nil, gittest.New(), git.Branch{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.DefaultBase(t.Context(), tt.bases)

			if err != nil || ok != tt.ok || got != tt.want {
				t.Errorf("DefaultBase() = %+v, %v, %v; want %+v, %v", got, ok, err, tt.want, tt.ok)
			}
		})
	}
}

func TestMergeBase(t *testing.T) {
	tests := []struct {
		name   string
		fake   *gittest.Runner
		want   string
		wantOK bool
	}{
		{"is the newest commit both hold", gittest.New().Seed(mergeBase, git.Result{Stdout: sample(t, "merge-base.stdout")}, nil), headCommit, true},
		{"is none where they share no history", gittest.New().Exit(mergeBase, 1), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.MergeBase(t.Context(), "main", "feature")

			if err != nil || got != tt.want || ok != tt.wantOK {
				t.Errorf("MergeBase(main, feature) = %q, %v, %v; want %q, %v", got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

func TestUnmergedNamesEachPathInConflictOnce(t *testing.T) {
	fake := gittest.New().Seed(unmerged, git.Result{Stdout: sample(t, "ls-files-unmerged.stdout")}, nil)

	got, err := git.Repo{Runner: fake}.Unmerged(t.Context())

	if want := []string{".ledger/record.jsonl"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Unmerged() = %q, %v; want %q", got, err, want)
	}
}

func TestHooksPath(t *testing.T) {
	tests := []struct {
		name   string
		fake   *gittest.Runner
		want   string
		wantOK bool
	}{
		{"is core.hooksPath where it is set", gittest.New().Seed(hooksPath, git.Result{Stdout: sample(t, "config-hooks-path.stdout")}, nil), ".githooks", true},
		{"is nothing where it is unset", gittest.New().Exit(hooksPath, 1), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := git.Repo{Runner: tt.fake}.HooksPath(t.Context())

			if err != nil || got != tt.want || ok != tt.wantOK {
				t.Errorf("HooksPath() = %q, %v, %v; want %q, %v", got, ok, err, tt.want, tt.wantOK)
			}
		})
	}
}

func TestHooksPathFailsOnAConfigItCannotRead(t *testing.T) {
	fake := gittest.New().Seed(hooksPath, git.Result{Stderr: sample(t, "config-bad.stderr")}, &gittest.ExitError{Code: 128})

	_, _, err := git.Repo{Runner: fake}.HooksPath(t.Context())

	if want := "git config: fatal: bad config line 8 in file .git/config"; err == nil || err.Error() != want {
		t.Errorf("HooksPath() error = %v, want %q", err, want)
	}
}

func TestRebasingLooksForARebasesState(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  bool
	}{
		{"none under way", "", false},
		{"a rebase stopped", ".git/rebase-merge", true},
		{"a rebase of patches stopped", ".git/rebase-apply", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.state != "" {
				if err := os.MkdirAll(filepath.Join(dir, tt.state), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			fake := gittest.New().Seed(gitPaths, git.Result{Stdout: sample(t, "git-path-rebase.stdout")}, nil)

			got, err := git.Repo{Runner: fake, Dir: dir}.Rebasing(t.Context())

			if err != nil || got != tt.want {
				t.Errorf("Rebasing() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestRebasingReadsAWorktreesOwnState(t *testing.T) {
	gitDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(gitDir, "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().Stdout(gitPaths, filepath.Join(gitDir, "rebase-merge")+"\n"+filepath.Join(gitDir, "rebase-apply")+"\n")

	got, err := git.Repo{Runner: fake, Dir: t.TempDir()}.Rebasing(t.Context())

	if err != nil || !got {
		t.Errorf("Rebasing() of a worktree whose rebase stopped = %v, %v; want true", got, err)
	}
}

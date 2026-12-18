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
			"none of two remotes, neither origin, a local main not taken for it",
			gittest.New().Stdout(remotes, "fork\nupstream\n").Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "main"},
		},
		{
			"the local master where there is no remote",
			gittest.New().Stdout(remotes, "").Exit(verify("refs/heads/main"), 1).
				Stdout(verify("refs/heads/master"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "master", Refs: []git.Branch{{Name: "master", Commit: localTip}}, Unshared: git.Branch{Name: "master", Commit: localTip}},
		},
		{
			"the local main unshared where it's what's checked out and the remote has none",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).Exit(verify("refs/remotes/origin/main"), 1).
				Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, "refs/heads/main\n"),
			git.DefaultBranch{Name: "main", Unshared: local},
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

func TestDefaultTips(t *testing.T) {
	remote := git.Branch{Name: "origin/main", Commit: remoteTip}
	local := git.Branch{Name: "main", Commit: localTip}
	tests := []struct {
		name string
		fake *gittest.Runner
		want []git.Branch
	}{
		{
			"the remote branch, then the local one, though it's what's checked out",
			gittest.New().Stdout(remotes, "origin\n").Stdout(originHEAD, "origin/main\n").
				Stdout(verify("refs/remotes/origin/main"), remoteTip+"\n").Stdout(verify("refs/heads/main"), localTip+"\n"),
			[]git.Branch{remote, local},
		},
		{
			"the local branch alone where origin's HEAD names none, as main is only guessed",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).
				Stdout(verify("refs/remotes/origin/main"), remoteTip+"\n").Stdout(verify("refs/heads/main"), localTip+"\n"),
			[]git.Branch{local},
		},
		{
			"the local branch alone where there's no remote",
			gittest.New().Stdout(remotes, "").Stdout(verify("refs/heads/main"), localTip+"\n"),
			[]git.Branch{local},
		},
		{
			"the local branch alone where no remote is the one work is shared through",
			gittest.New().Stdout(remotes, "fork\nupstream\n").Stdout(verify("refs/heads/main"), localTip+"\n"),
			[]git.Branch{local},
		},
		{
			"none before the first commit",
			gittest.New().Stdout(remotes, "").Exit(verify("refs/heads/main"), 1).Exit(verify("refs/heads/master"), 1),
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := git.Repo{Runner: tt.fake}.DefaultTips(t.Context())

			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("DefaultTips() = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

// git answers a name it holds nothing at with the name, then why: a name
// holding spaces is read as one, and asking nothing runs no git.
func TestHoldsEachReadsGitsAnswerToEachNameInOneRun(t *testing.T) {
	names := []string{"c0ffee^{commit}", "c0ffee:my notes.md", "c0ffee:a b.md", "beef^{commit}"}
	answers := "c0ffee commit 230\n" + "c0ffee:my notes.md missing\n" + "1111 blob 20\n" + "beef^{commit} ambiguous\n"
	fake := gittest.New().Stdout("cat-file --batch-check", answers)

	got, err := git.Repo{Runner: fake}.HoldsEach(t.Context(), names)
	none, noneErr := git.Repo{Runner: gittest.New()}.HoldsEach(t.Context(), nil)

	if want := []bool{true, false, true, false}; err != nil || !slices.Equal(got, want) || len(fake.Ran()) != 1 {
		t.Errorf("HoldsEach(%q) = %v, %v, in %d runs; want %v, in one", names, got, err, len(fake.Ran()), want)
	}
	if noneErr != nil || len(none) != 0 {
		t.Errorf("HoldsEach(nothing) = %v, %v; want nothing, git unasked", none, noneErr)
	}
}

func TestHolds(t *testing.T) {
	const holds = "rev-parse --verify --quiet --end-of-options HEAD:.ledger.toml"
	tests := []struct {
		name string
		fake *gittest.Runner
		want bool
	}{
		{"HEAD holds it", gittest.New().Stdout(holds, "abc\n"), true},
		{"HEAD doesn't, or names no commit yet", gittest.New().Exit(holds, 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := (git.Repo{Runner: tt.fake}).Holds(t.Context(), "HEAD", ".ledger.toml"); err != nil || got != tt.want {
				t.Errorf("Holds(HEAD) = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestBranchHolding(t *testing.T) {
	const (
		refs  = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"
		batch = "cat-file --batch-check"
		has   = "1111111111111111111111111111111111111111 blob 20\n"
	)
	listed := "aaaa refs/heads/develop \n" +
		"bbbb refs/heads/old \n" +
		"cccc refs/remotes/origin/HEAD refs/remotes/origin/develop\n" +
		"aaaa refs/remotes/origin/develop \n"
	tests := []struct {
		name    string
		fake    *gittest.Runner
		want    string
		holding bool
	}{
		{
			"the default branch, where it holds it",
			gittest.New().Stdout(refs, listed).Stdout(batch, has+"bbbb:.ledger.toml missing\n"+has).
				Stdout(remotes, "origin\n").Stdout(originHEAD, "origin/develop\n").Stdout(verify("refs/remotes/origin/develop"), "aaaa\n").
				Exit(verify("refs/heads/develop"), 1),
			"origin/develop", true,
		},
		{
			"the first by name, where the default branch doesn't",
			gittest.New().Stdout(refs, listed).Stdout(batch, "aaaa:.ledger.toml missing\n"+has+"aaaa:.ledger.toml missing\n").
				Stdout(remotes, "").Exit(verify("refs/heads/main"), 1).Exit(verify("refs/heads/master"), 1),
			"old", true,
		},
		{
			"none, where no tip holds it",
			gittest.New().Stdout(refs, listed).Stdout(batch, "aaaa:.ledger.toml missing\nbbbb:.ledger.toml missing\naaaa:.ledger.toml missing\n"),
			"", false,
		},
		{"none, where there's no branch", gittest.New().Stdout(refs, ""), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, holding, err := git.Repo{Runner: tt.fake}.BranchHolding(t.Context(), ".ledger.toml")

			if err != nil || got != tt.want || holding != tt.holding {
				t.Errorf("BranchHolding() = %q, %v, %v; want %q, %v", got, holding, err, tt.want, tt.holding)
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

func TestChangingReadsEachCommitAndItsParents(t *testing.T) {
	const (
		tip    = "3333333333333333333333333333333333333333"
		merge  = "5555555555555555555555555555555555555555"
		parent = "6666666666666666666666666666666666666666"
		root   = "7777777777777777777777777777777777777777"
	)
	fake := gittest.New().Stdout("log --full-history --format=%H %P --exclude=refs/stash --all --end-of-options "+tip+" ^"+remoteTip+" ^"+localTip+" -- :(top,literal).ledger.toml",
		merge+" "+parent+" "+tip+"\n"+root+"\n")

	got, err := git.Repo{Runner: fake}.Changing(t.Context(), tip, []string{remoteTip, localTip}, ".ledger.toml")

	want := []git.Parented{{Commit: merge, Parents: []string{parent, tip}}, {Commit: root, Parents: []string{}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Changing() = %+v, %v; want %+v", got, err, want)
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

func TestSquashingLooksForTheSquashsMessage(t *testing.T) {
	for _, waiting := range []bool{false, true} {
		t.Run(map[bool]string{false: "none waiting", true: "a squash's message waiting"}[waiting], func(t *testing.T) {
			dir := t.TempDir()
			if waiting {
				if err := os.WriteFile(filepath.Join(dir, "SQUASH_MSG"), []byte("Squashed commit\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fake := gittest.New().Stdout("rev-parse --git-path SQUASH_MSG", filepath.Join(dir, "SQUASH_MSG")+"\n")

			got, err := git.Repo{Runner: fake, Dir: t.TempDir()}.Squashing(t.Context())

			if err != nil || got != waiting {
				t.Errorf("Squashing() = %v, %v; want %v", got, err, waiting)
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

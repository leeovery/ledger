package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	verifyHEAD = "rev-parse --verify --quiet --end-of-options HEAD^{commit}"
	originHEAD = "symbolic-ref --quiet refs/remotes/origin/HEAD"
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

const (
	// bareHEAD is how the default branch's rule reads the bare
	// repository /work/shop.git's own HEAD.
	bareHEAD = "--git-dir=/work/shop.git symbolic-ref --quiet HEAD"
)

// branchList is how the default branch's rule lists the branches here,
// and on remote, where it isn't "".
func branchList(remote string) string {
	if remote == "" {
		return "for-each-ref --format=%(refname) refs/heads"
	}
	return "for-each-ref --format=%(refname) refs/heads refs/remotes/" + remote
}

// aBareRepository is the bare repository /work/shop.git, its HEAD naming
// head, with no remote.
func aBareRepository(head string) *gittest.Runner {
	return gittest.New().Stdout(remotes, "").BareRepository("/work/shop.git").Stdout(bareHEAD, "refs/heads/"+head+"\n")
}

func TestDefaultBranch(t *testing.T) {
	remote := git.Branch{Name: "origin/main", Commit: remoteTip}
	local := git.Branch{Name: "main", Commit: localTip}
	// origin is a clone with origin, its HEAD not set, and main, here and
	// on origin.
	origin := func() *gittest.Runner {
		return gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").
			Stdout(branchList("origin"), "refs/heads/feature\nrefs/heads/main\nrefs/remotes/origin/main\n").
			Stdout(verify("refs/remotes/origin/main"), remoteTip+"\n")
	}
	// noRemote is a clone with no remote and the branches here.
	noRemote := func(branches string) *gittest.Runner {
		return gittest.New().Stdout(remotes, "").GitFolder("/work/shop/.git").Stdout(branchList(""), branches)
	}
	tests := []struct {
		name string
		fake *gittest.Runner
		want git.DefaultBranch
	}{
		{
			"the branch origin's HEAD names",
			gittest.New().Stdout(remotes, "fork\norigin\n").Stdout(originHEAD, "refs/remotes/origin/trunk\n").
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
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").
				Stdout(branchList("origin"), "refs/heads/feature\nrefs/remotes/origin/master\n").
				Stdout(verify("refs/remotes/origin/master"), remoteTip+"\n").Exit(verify("refs/heads/master"), 1),
			git.DefaultBranch{Name: "origin/master", Refs: []git.Branch{{Name: "origin/master", Commit: remoteTip}}},
		},
		{
			"the only remote, where it isn't origin",
			gittest.New().Stdout(remotes, "upstream\n").Stdout("symbolic-ref --quiet refs/remotes/upstream/HEAD", "refs/remotes/upstream/main\n").
				Stdout(verify("refs/remotes/upstream/main"), remoteTip+"\n").Exit(verify("refs/heads/main"), 1),
			git.DefaultBranch{Name: "upstream/main", Refs: []git.Branch{{Name: "upstream/main", Commit: remoteTip}}},
		},
		{
			"none of two remotes, neither origin, a local main not taken for it",
			gittest.New().Stdout(remotes, "fork\nupstream\n").GitFolder("/work/shop/.git").Stdout(branchList(""), "refs/heads/feature\nrefs/heads/main\n"),
			git.DefaultBranch{Name: "main"},
		},
		{
			"the local master where there is no remote",
			noRemote("refs/heads/feature\nrefs/heads/master\n").Stdout(verify("refs/heads/master"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "master", Refs: []git.Branch{{Name: "master", Commit: localTip}}},
		},
		{
			"none where there is one branch, but not main or master, as in a single-branch clone",
			noRemote("refs/heads/trunk\n"),
			git.DefaultBranch{},
		},
		{
			"the branch a bare repository's HEAD names, where it holds a commit",
			aBareRepository("trunk").Stdout(verify("refs/heads/trunk"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.DefaultBranch{Name: "trunk", Refs: []git.Branch{{Name: "trunk", Commit: localTip}}},
		},
		{
			"the branch HEAD names, where nothing is committed yet",
			noRemote("").Stdout(checkedOut, "refs/heads/trunk\n").Exit(verify("refs/heads/trunk"), 1),
			git.DefaultBranch{Name: "trunk"},
		},
		{
			"none where there are branches, but none is main or master, or alone",
			noRemote("refs/heads/feature\nrefs/heads/trunk\n"),
			git.DefaultBranch{},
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

func TestDefaultNameFollowsGitsRuleInOrder(t *testing.T) {
	tests := []struct {
		name  string
		fake  *gittest.Runner
		want  string
		named bool
	}{
		{"the branch origin's HEAD names", gittest.New().Stdout(remotes, "origin\n").Stdout(originHEAD, "refs/remotes/origin/trunk\n"), "trunk", true},
		{
			"a bare repository's own HEAD, holding a commit, before main",
			aBareRepository("trunk").Stdout(verify("refs/heads/trunk"), localTip+"\n"),
			"trunk", true,
		},
		{
			"past a bare repository's HEAD where its branch holds no commit, to main",
			aBareRepository("master").Exit(verify("refs/heads/master"), 1).Stdout(branchList(""), "refs/heads/feature\nrefs/heads/main\n"),
			"main", true,
		},
		{
			"past a bare repository's HEAD where it holds no commit, to HEAD's branch, nothing committed at all",
			aBareRepository("trunk").Exit(verify("refs/heads/trunk"), 1).Stdout(branchList(""), "").Stdout(checkedOut, onAFeature),
			"feature", true,
		},
		{
			"past a bare repository's HEAD where it names a commit alone",
			gittest.New().Stdout(remotes, "").BareRepository("/work/shop.git").Exit(bareHEAD, 1).
				Stdout(branchList(""), "refs/heads/feature\nrefs/heads/main\n"),
			"main", true,
		},
		{
			"the branch HEAD names, nothing committed yet here or on origin",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").Stdout(branchList("origin"), "").
				Stdout(checkedOut, "refs/heads/trunk\n"),
			"trunk", true,
		},
		{
			"main on origin before master here",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").
				Stdout(branchList("origin"), "refs/heads/master\nrefs/remotes/origin/main\n"),
			"main", true,
		},
		{
			"main here before master on origin",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").
				Stdout(branchList("origin"), "refs/heads/main\nrefs/remotes/origin/master\n"),
			"main", true,
		},
		{
			"none where a single-branch clone holds feature alone",
			gittest.New().Stdout(remotes, "origin\n").Exit(originHEAD, 1).GitFolder("/work/shop/.git").
				Stdout(branchList("origin"), "refs/heads/feature\nrefs/remotes/origin/feature\n"),
			"", false,
		},
		{
			"none, where there are branches, but none is main or master, or alone",
			gittest.New().Stdout(remotes, "").GitFolder("/work/shop/.git").Stdout(branchList(""), "refs/heads/feature\nrefs/heads/trunk\n"),
			"", false,
		},
		{
			"none, where HEAD names a commit alone, and there's no branch",
			gittest.New().Stdout(remotes, "").GitFolder("/work/shop/.git").Stdout(branchList(""), "").Exit(checkedOut, 1),
			"", false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, named, err := git.Repo{Runner: tt.fake}.DefaultName(t.Context())

			if err != nil || got != tt.want || named != tt.named {
				t.Errorf("DefaultName() = %q, %v, %v; want %q, %v", got, named, err, tt.want, tt.named)
			}
		})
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
	// onlyOld is git with old's tip alone holding the file.
	onlyOld := func() *gittest.Runner {
		return gittest.New().Stdout(refs, listed).Stdout(batch, "aaaa:.ledger.toml missing\n"+has+"aaaa:.ledger.toml missing\n").
			Stdout(remotes, "").GitFolder("/work/shop/.git")
	}
	tests := []struct {
		name    string
		fake    *gittest.Runner
		want    git.Holder
		holding bool
	}{
		{
			"the default branch, where it holds it",
			gittest.New().Stdout(refs, listed).Stdout(batch, has+"bbbb:.ledger.toml missing\n"+has).
				Stdout(remotes, "origin\n").Stdout(originHEAD, "refs/remotes/origin/develop\n").Stdout(verify("refs/remotes/origin/develop"), "aaaa\n").
				Exit(verify("refs/heads/develop"), 1),
			git.Holder{Branch: "origin/develop"}, true,
		},
		{
			"the first by name, where the default branch doesn't",
			onlyOld().Stdout(branchList(""), "refs/heads/develop\nrefs/heads/main\nrefs/heads/old\n").
				Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, onAFeature),
			git.Holder{Branch: "old"}, true,
		},
		{
			"one to merge, where the checkout is on the default branch",
			onlyOld().Stdout(branchList(""), "refs/heads/develop\nrefs/heads/main\nrefs/heads/old\n").
				Stdout(verify("refs/heads/main"), localTip+"\n").Stdout(checkedOut, "refs/heads/main\n"),
			git.Holder{Branch: "old", ToMerge: true}, true,
		},
		{
			"none to merge, where git names no default branch",
			onlyOld().Stdout(branchList(""), "refs/heads/develop\nrefs/heads/old\n").Stdout(checkedOut, "refs/heads/develop\n"),
			git.Holder{Branch: "old"}, true,
		},
		{
			"none, where no tip holds it",
			gittest.New().Stdout(refs, listed).Stdout(batch, "aaaa:.ledger.toml missing\nbbbb:.ledger.toml missing\naaaa:.ledger.toml missing\n"),
			git.Holder{}, false,
		},
		{"none, where there's no branch", gittest.New().Stdout(refs, ""), git.Holder{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, holding, err := git.Repo{Runner: tt.fake}.BranchHolding(t.Context(), ".ledger.toml")

			if err != nil || got != tt.want || holding != tt.holding {
				t.Errorf("BranchHolding() = %+v, %v, %v; want %+v, %v", got, holding, err, tt.want, tt.holding)
			}
		})
	}
}

func TestEnsureDefaultBranch(t *testing.T) {
	// none is git holding no main or master, on the remote where there is
	// one, and two branches here, with commits.
	none := func(remote string) *gittest.Runner {
		fake := gittest.New().Stdout(verifyHEAD, headCommit+"\n").GitFolder("/work/shop/.git").
			Stdout(branchList(remote), "refs/heads/feature\nrefs/heads/trunk\n")
		if remote == "" {
			return fake
		}
		return fake.Stdout(remotes, remote+"\n").Exit("symbolic-ref --quiet refs/remotes/"+remote+"/HEAD", 1)
	}
	tests := []struct {
		name string
		fake *gittest.Runner
		want error
	}{
		{"origin's HEAD unset, and no main or master", none("origin"), &git.NoDefaultBranchError{Remote: "origin"}},
		{"a fork's one remote, its HEAD unset, and no main or master", none("fork"), &git.NoDefaultBranchError{Remote: "fork"}},
		{
			"origin's HEAD naming a branch neither holds",
			none("origin").Stdout(originHEAD, "refs/remotes/origin/develop\n").Exit(verify("refs/remotes/origin/develop"), 1).Exit(verify("refs/heads/develop"), 1),
			&git.NoDefaultBranchError{Remote: "origin", Head: "develop"},
		},
		{
			"a bare repository's HEAD naming a branch that holds no commit, and no main or master",
			aBareRepository("trunk").Stdout(verifyHEAD, headCommit+"\n").Exit(verify("refs/heads/trunk"), 1).
				Stdout(branchList(""), "refs/heads/feature\nrefs/heads/other\n"),
			&git.NoDefaultBranchError{Head: "trunk", Bare: true},
		},
		{
			"a bare repository's HEAD naming a commit alone, and no main or master",
			gittest.New().Stdout(remotes, "").BareRepository("/work/shop.git").Exit(bareHEAD, 1).Stdout(verifyHEAD, headCommit+"\n").
				Stdout(branchList(""), "refs/heads/feature\nrefs/heads/other\n"),
			&git.NoDefaultBranchError{Bare: true},
		},
		{
			"a bare repository's HEAD naming a branch that holds no commit, and main",
			aBareRepository("master").Stdout(verifyHEAD, headCommit+"\n").Exit(verify("refs/heads/master"), 1).
				Stdout(branchList(""), "refs/heads/main\n"),
			nil,
		},
		{"many remotes, none origin", none("").Stdout(remotes, "fork\nupstream\n"), &git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}}},
		{
			"many remotes, none origin, and main here",
			none("").Stdout(remotes, "fork\nupstream\n").Stdout(branchList(""), "refs/heads/main\n"),
			&git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}},
		},
		{"no remote, and two branches here, neither main nor master", none("").Stdout(remotes, ""), &git.NoDefaultBranchError{}},
		{"no remote, and nothing committed yet", none("").Stdout(remotes, "").Exit(verifyHEAD, 1), nil},
		{
			"no remote, and main here",
			none("").Stdout(remotes, "").Stdout(branchList(""), "refs/heads/main\nrefs/heads/trunk\n").Stdout(verify("refs/heads/main"), localTip+"\n"),
			nil,
		},
		{
			"no remote, and trunk alone here",
			none("").Stdout(remotes, "").Stdout(branchList(""), "refs/heads/trunk\n"),
			&git.NoDefaultBranchError{},
		},
		{"origin's HEAD set", none("origin").Stdout(originHEAD, "refs/remotes/origin/develop\n").Exit(verify("refs/heads/develop"), 1).
			Stdout(verify("refs/remotes/origin/develop"), remoteTip+"\n"), nil},
		{
			"origin's main",
			none("origin").Stdout(branchList("origin"), "refs/remotes/origin/main\n").Exit(verify("refs/heads/main"), 1).
				Stdout(verify("refs/remotes/origin/main"), remoteTip+"\n"),
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := (git.Repo{Runner: tt.fake}).EnsureDefaultBranch(t.Context()); !reflect.DeepEqual(err, tt.want) {
				t.Errorf("EnsureDefaultBranch() = %#v; want %#v", err, tt.want)
			}
		})
	}
}

func TestNoDefaultBranchErrorSaysWhatLedgerLookedForAndHowToNameIt(t *testing.T) {
	tests := []struct {
		err       git.NoDefaultBranchError
		want, fix string
	}{
		{
			git.NoDefaultBranchError{Remote: "origin"},
			"Ledger can't find the default branch: it looked for origin's HEAD, main and master, on origin and in this clone, and found none",
			"where this clone lacks the branch, fetch it with git fetch origin <branch>:refs/remotes/origin/<branch>, then name it with git remote set-head origin <branch>",
		},
		{
			git.NoDefaultBranchError{Remote: "origin", Head: "develop"},
			"Ledger can't find the default branch: origin's HEAD names develop, which neither origin nor this clone holds",
			"where this clone lacks the branch, fetch it with git fetch origin <branch>:refs/remotes/origin/<branch>, then name it with git remote set-head origin <branch>",
		},
		{
			git.NoDefaultBranchError{Head: "trunk", Bare: true},
			"Ledger can't find the default branch: the bare repository's HEAD names trunk, which holds no commit, and no main or master does",
			"point the bare repository's HEAD at the default branch, with git symbolic-ref HEAD refs/heads/<branch> run in the bare repository",
		},
		{
			git.NoDefaultBranchError{Bare: true},
			"Ledger can't find the default branch: the bare repository's HEAD names a commit, not a branch, and there's no main or master",
			"point the bare repository's HEAD at the default branch, with git symbolic-ref HEAD refs/heads/<branch> run in the bare repository",
		},
		{
			git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}},
			"Ledger can't find the default branch: it reads origin's HEAD, or the only remote's, and of fork, upstream none is origin",
			"name the remote the work is shared through origin, with git remote rename <remote> origin; then where this clone lacks the branch, " +
				"fetch it with git fetch origin <branch>:refs/remotes/origin/<branch>, then name it with git remote set-head origin <branch>",
		},
		{
			git.NoDefaultBranchError{},
			"Ledger can't find the default branch: there's no remote, and no main or master in this clone",
			"add the remote the work is shared through, with git remote add <remote> <url>; then where this clone lacks the branch, " +
				"fetch it with git fetch <remote> <branch>:refs/remotes/<remote>/<branch>, then name it with git remote set-head <remote> <branch>",
		},
	}
	for _, tt := range tests {
		if tt.err.Error() != tt.want || tt.err.Fix() != tt.fix {
			t.Errorf("%+v = %q, fix %q;\nwant %q, fix %q", tt.err, tt.err.Error(), tt.err.Fix(), tt.want, tt.fix)
		}
		if strings.Contains(tt.err.Fix(), "git branch") {
			t.Errorf("%+v's fix %q renames a branch", tt.err, tt.err.Fix())
		}
	}
}

func TestNoDefaultBranchErrorSaysWhatNeedsTheDefaultBranch(t *testing.T) {
	err := git.NoDefaultBranchError{Remote: "origin"}
	const want = "Ledger can't find the default branch, which renumber needs: it looked for origin's HEAD, main and master, on origin and in this clone, and found none"

	if got := err.NeededBy("renumber"); got != want {
		t.Errorf("NeededBy(renumber) = %q; want %q", got, want)
	}
}

func TestDefaultNameOrWhyAgreesWithNoDefaultBranchOnceSomethingIsCommitted(t *testing.T) {
	// develop is origin's HEAD naming develop, which neither origin nor
	// this clone holds, HEAD holding a commit.
	develop := func() *gittest.Runner {
		return gittest.New().Stdout(remotes, "origin\n").Stdout(originHEAD, "refs/remotes/origin/develop\n").
			Exit(verify("refs/remotes/origin/develop"), 1).Exit(verify("refs/heads/develop"), 1).Stdout(verifyHEAD, headCommit+"\n")
	}
	tests := []struct {
		name string
		fake *gittest.Runner
		want string
		none *git.NoDefaultBranchError
	}{
		{
			"origin's HEAD naming a branch neither holds is none",
			develop(),
			"", &git.NoDefaultBranchError{Remote: "origin", Head: "develop"},
		},
		{
			"origin's HEAD naming a branch neither holds is the default, nothing committed yet",
			develop().Exit(verifyHEAD, 1),
			"develop", nil,
		},
		{
			"origin's HEAD naming a branch origin holds is the default",
			develop().Stdout(verify("refs/remotes/origin/develop"), remoteTip+"\n"),
			"develop", nil,
		},
		{
			"two remotes, neither origin, a local main not taken for it",
			gittest.New().Stdout(remotes, "fork\nupstream\n").GitFolder("/work/shop/.git").Stdout(branchList(""), "refs/heads/main\n").
				Stdout(verifyHEAD, headCommit+"\n"),
			"", &git.NoDefaultBranchError{Remotes: []string{"fork", "upstream"}},
		},
		{
			"no remote and no main or master, nothing committed yet",
			gittest.New().Stdout(remotes, "").GitFolder("/work/shop/.git").Stdout(branchList(""), "refs/heads/trunk\n").Exit(verifyHEAD, 1),
			"", &git.NoDefaultBranchError{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, none, err := git.Repo{Runner: tt.fake}.DefaultNameOrWhy(t.Context())

			if err != nil || got != tt.want || !reflect.DeepEqual(none, tt.none) {
				t.Errorf("DefaultNameOrWhy() = %q, %#v, %v; want %q, %#v", got, none, err, tt.want, tt.none)
			}
		})
	}
}

func TestDefaultNameOnReadsAURLFromThisCloneAlone(t *testing.T) {
	fake := gittest.New().Stdout(remotes, "origin\n").GitFolder("/work/shop/.git").Stdout(branchList(""), "refs/heads/feature\nrefs/heads/master\n")

	got, named, err := git.Repo{Runner: fake}.DefaultNameOn(t.Context(), "https://example.com/x.git")

	if err != nil || !named || got != "master" {
		t.Errorf("DefaultNameOn(a URL) = %q, %v, %v; want master", got, named, err)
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

func TestDefaultNameLeavesOutTheRemote(t *testing.T) {
	fake := gittest.New().Stdout(remotes, "origin\n").Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/trunk\n")

	got, named, err := git.Repo{Runner: fake}.DefaultName(t.Context())

	if err != nil || !named || got != "trunk" {
		t.Errorf("DefaultName() with origin/HEAD at origin/trunk = %q, %v, %v; want trunk", got, named, err)
	}
}

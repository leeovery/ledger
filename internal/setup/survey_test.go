package setup_test

import (
	"errors"
	"io/fs"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

func (r repo) initialiser() setup.Initialiser {
	return setup.Initialiser{Git: r.git, Format: record.Format, Binary: r.binary, Self: r.self}
}

func (r repo) survey(t *testing.T) (setup.Survey, error) {
	t.Helper()
	return r.initialiser().Survey(t.Context())
}

// notARepository has git find no repository from the folder.
func (r repo) notARepository() {
	r.git.Seed(locate, git.Result{Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, &gittest.ExitError{Code: 128})
}

// linked has git find the checkout a linked worktree of the repository
// whose main checkout is /work/shop.
func linked(fake *gittest.Runner) {
	fake.Stdout(gitDirs, "/work/shop/.git/worktrees/wt\n/work/shop/.git\n").
		Stdout(worktrees, "worktree /work/shop\nHEAD 1111111111111111111111111111111111111111\nbranch refs/heads/main\n\nworktree /work/wt\n").
		GitFolder("/work/shop/.git")
}

// linkedToABareRepository has git find the checkout a linked worktree,
// /work/wt, of the bare repository /work/shop.git, on branch, whose HEAD
// names main, the default branch.
func linkedToABareRepository(fake *gittest.Runner, branch string) {
	fake.Stdout(gitDirs, "/work/shop.git/worktrees/wt\n/work/shop.git\n").
		Stdout(worktrees, "worktree /work/shop.git\nbare\n\nworktree /work/wt\nbranch refs/heads/"+branch+"\n").BareRepository("/work/shop.git").
		Stdout(headRef, "refs/heads/"+branch+"\n").
		Stdout("--git-dir=/work/shop.git symbolic-ref --quiet HEAD", "refs/heads/main\n").Stdout(verify("refs/heads/main"), "1111111111111111111111111111111111111111\n")
}

const worktrees = "worktree list --porcelain"

// insideAGitFolder has git find a repository, but no working tree.
func (r repo) insideAGitFolder() {
	r.git.Seed(locate, git.Result{Stderr: []byte("fatal: this operation must be run in a work tree\n")}, &gittest.ExitError{Code: 128})
}

// holding writes each of files, by its path from the root, and each of
// hooks, executable, by its name in .git/hooks, LEDGER in its script
// standing for the ledger on the PATH.
func (r repo) holding(t *testing.T, files, hooks map[string]string) {
	t.Helper()
	for name, text := range files {
		r.write(t, name, text)
	}
	for name, script := range hooks {
		r.gitHook(t, name, strings.ReplaceAll(script, "LEDGER", r.binary))
	}
}

func TestSurveyShowsWhatInitThenDoesWritingNothing(t *testing.T) {
	settings := map[string]string{".ledger.toml": "format = 1\nowner = \"Lee\"\n"}
	tests := []struct {
		name  string
		files map[string]string // written before the survey, by path from the root
		hooks map[string]string // in .git/hooks, executable, by name
		git   func(r repo)
	}{
		{name: "a fresh repository"},
		{name: "a fresh clone", files: settings, hooks: map[string]string{githooks.PreCommit: "#!/bin/sh\nexec 'LEDGER' hook pre-commit\n"}},
		{name: "another hook of one of Ledger's names", hooks: map[string]string{githooks.PrePush: "#!/bin/sh\nmake lint\n"}},
		{name: "Git LFS's own pre-push", hooks: map[string]string{githooks.PrePush: lfsPrePush}},
		{
			name:  "Git LFS in use, but not installed",
			files: map[string]string{".gitattributes": "*.bin filter=lfs diff=lfs merge=lfs -text\n"},
			git:   func(r repo) { r.git.Exit(lfsVersion, 1) },
		},
		{name: "core.hooksPath set", git: func(r repo) { r.hooksAt(".husky") }},
		{name: "core.hooksPath empty", git: func(r repo) { r.git.Stdout(hooksPath, "\n") }},
		{name: "Ledger's hook calling a ledger that's gone", files: settings, hooks: map[string]string{githooks.PrePush: "#!/bin/sh\nexec '/nowhere/ledger' hook pre-push \"$@\"\n"}},
		{name: "a linked worktree of a bare repository, on the default branch", git: func(r repo) { linkedToABareRepository(r.git, "main") }},
		{name: "a linked worktree, set up already", files: settings, git: func(r repo) { linked(r.git) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.holding(t, tt.files, tt.hooks)
			if tt.git != nil {
				tt.git(r)
			}
			before := r.snapshot(t)

			surveyed, err := r.survey(t)

			if err != nil || surveyed.Refusal != nil {
				t.Fatalf("Survey() = %+v, %v; want init's report", surveyed, err)
			}
			if after := r.snapshot(t); !maps.Equal(after, before) {
				t.Errorf("Survey() wrote %v, want nothing", after)
			}
			r.setsNoConfig(t)
			got, err := r.init(t, "")
			if err != nil || !reflect.DeepEqual(surveyed.Init, got) {
				t.Errorf("Survey() shows init reporting %+v\nwant what Init() then reported, %+v, %v", surveyed.Init, got, err)
			}
			if onDisk, err := githooks.Read(t.Context(), git.Repo{Runner: r.git, Dir: r.root}); err != nil || !reflect.DeepEqual(surveyed.Init.Hooks, onDisk) {
				t.Errorf("Survey() shows git's hooks as %q, want them as init left them, %q, %v", surveyed.Init.Hooks.InitReports(r.binary), onDisk.InitReports(r.binary), err)
			}
		})
	}
}

func TestSurveyShowsInitsRefusalWritingNothing(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string // written before the survey, by path from the root
		links   map[string]string // made before the survey, by path, to their targets
		arrange func(r *repo)
	}{
		{name: "no git repository", arrange: func(r *repo) { r.notARepository() }},
		{name: "inside a git folder", arrange: func(r *repo) { r.insideAGitFolder() }},
		{name: "a linked worktree", arrange: func(r *repo) { linked(r.git) }},
		{name: "a linked worktree of a bare repository, off the default branch", arrange: func(r *repo) { linkedToABareRepository(r.git, "feature") }},
		{name: "a .ledger folder that isn't Ledger's", files: map[string]string{".ledger/notes.md": "mine\n"}},
		{name: "a branch from before Ledger", arrange: func(r *repo) { r.onABranchFromBeforeLedger() }},
		{name: "ledger not on the PATH", arrange: func(r *repo) { r.binary = "" }},
		{name: ".claude a link to nothing", links: map[string]string{".claude": "nowhere"}},
		{name: "CLAUDE.md a link to itself", links: map[string]string{"CLAUDE.md": "CLAUDE.md"}},
		{name: ".ledger.toml a link to nothing", links: map[string]string{".ledger.toml": "nowhere.toml"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.holding(t, tt.files, nil)
			r.linking(t, tt.links)
			if tt.arrange != nil {
				tt.arrange(&r)
			}
			before := r.snapshot(t)

			surveyed, err := r.survey(t)

			if after := r.snapshot(t); err != nil || !maps.Equal(after, before) {
				t.Errorf("Survey() = %v, and wrote %v; want nothing written", err, after)
			}
			_, refused := r.init(t, "")
			if got := surveyed.Refusal; got == nil || refused == nil || got.Error() != refused.Error() || fixOf(got) != fixOf(refused) {
				t.Errorf("Survey() refusal = %v, fix %q; want Init()'s, %v, fix %q", got, fixOf(got), refused, fixOf(refused))
			}
		})
	}
}

func TestSurveySaysWhatItSeesOfTheFolder(t *testing.T) {
	inWorkingTree := func(r repo) setup.Survey {
		return setup.Survey{Location: setup.LocationWorkingTree, Root: r.root, Branch: "main", DefaultBranch: "main", GitOwner: "Lee", OnPath: r.binary, Callable: true}
	}
	tests := []struct {
		name    string
		files   map[string]string // written before the survey, by path from the root
		arrange func(r *repo)
		want    func(r repo) setup.Survey // what it sees, Init and Refusal aside
	}{
		{name: "a fresh repository", want: inWorkingTree},
		{
			name:    "a fresh repository with no user.name",
			arrange: func(r *repo) { r.git.Exit(userName, 1) },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.GitOwner, s.AsksOwner = "", true
				s.NoOwner = errors.New("no owner: --owner isn't given, and git's user.name is unset")
				return s
			},
		},
		{
			name:    "a user.name init can't take",
			arrange: func(r *repo) { r.git.Stdout(userName, "Claude Code\n") },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.GitOwner, s.AsksOwner = "", true
				s.NoOwner = errors.New("the owner can't be Claude: Claude's calls wait on the owner's agreement")
				return s
			},
		},
		{
			name:  "set up already, at a newer format",
			files: map[string]string{".ledger.toml": "format = 99\nowner = \"Dalia\"\nlater = true\n"},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.SetUp, s.Owner, s.GitOwner = true, "Dalia", ""
				s.Newer = errors.New(".ledger.toml: the record is format 99, newer than this Ledger, which knows format 1 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it")
				return s
			},
		},
		{
			name:    "a linked worktree",
			arrange: func(r *repo) { linked(r.git) },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Linked, s.Main = true, git.Main{Path: "/work/shop", Branch: "main"}
				return s
			},
		},
		{
			name:    "a linked worktree of a bare repository",
			arrange: func(r *repo) { linkedToABareRepository(r.git, "feature") },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Linked, s.Main, s.Branch = true, git.Main{Bare: true}, "feature"
				return s
			},
		},
		{
			name: "a linked worktree of a bare repository, the default branch checked out in another",
			arrange: func(r *repo) {
				linkedToABareRepository(r.git, "feature")
				r.git.Stdout(worktrees, "worktree /work/shop.git\nbare\n\nworktree /work/main\nbranch refs/heads/main\n\nworktree /work/wt\nbranch refs/heads/feature\n")
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Linked, s.Main, s.Branch = true, git.Main{Bare: true}, "feature"
				s.DefaultWorktree = git.Worktree{Path: "/work/main", Branch: "main"}
				return s
			},
		},
		{
			name: "a linked worktree of a bare repository, the default branch's worktree folder gone",
			arrange: func(r *repo) {
				linkedToABareRepository(r.git, "feature")
				r.git.Stdout(worktrees, "worktree /work/shop.git\nbare\n\nworktree /work/main\nbranch refs/heads/main\n"+
					"prunable gitdir file points to non-existent location\n\nworktree /work/wt\nbranch refs/heads/feature\n")
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Linked, s.Main, s.Branch = true, git.Main{Bare: true}, "feature"
				s.DefaultWorktree = git.Worktree{Path: "/work/main", Branch: "main", Prunable: true}
				return s
			},
		},
		{
			name: "a linked worktree of a bare repository whose HEAD names an empty branch, and git names none",
			arrange: func(r *repo) {
				linkedToABareRepository(r.git, "feature")
				r.git.Exit(verify("refs/heads/main"), 1).Stdout(branchList, "refs/heads/feature\nrefs/heads/other\n")
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Linked, s.Main, s.Branch, s.DefaultBranch = true, git.Main{Bare: true}, "feature", ""
				s.NoDefault = &git.NoDefaultBranchError{Head: "main", Bare: true}
				return s
			},
		},
		{
			name: "a set up repository whose settings can't be read",
			files: map[string]string{
				".ledger.toml": "format = 1\nowner = \"Dalia\"\npages = 3\n",
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.SetUp, s.Owner, s.GitOwner = true, "Dalia", ""
				s.Unreadable = errors.New(`.ledger.toml: toml: line 3 (last key "pages"): incompatible types: TOML value has type int64; destination has type slice`)
				return s
			},
		},
		{
			name:    "on no branch",
			arrange: func(r *repo) { r.git.Exit(headRef, 1).Stdout(branchList, "refs/heads/main\n") },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Branch = ""
				return s
			},
		},
		{
			name: "no default branch",
			arrange: func(r *repo) {
				r.git.Stdout(headRef, "refs/heads/feature\n").Stdout(branchList, "refs/heads/feature\nrefs/heads/trunk\n")
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Branch, s.DefaultBranch = "feature", ""
				s.NoDefault = &git.NoDefaultBranchError{}
				return s
			},
		},
		{
			name: "origin's HEAD naming a branch neither origin nor this clone holds, with commits",
			arrange: func(r *repo) {
				r.git.Stdout(remotes, "origin\n").Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/develop\n").
					Exit(verify("refs/remotes/origin/develop"), 1).Exit(verify("refs/heads/develop"), 1).
					Stdout(verify("HEAD"), "1111111111111111111111111111111111111111\n")
			},
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.DefaultBranch = ""
				s.NoDefault = &git.NoDefaultBranchError{Remote: "origin", Head: "develop"}
				return s
			},
		},
		{
			name:    "a branch from before Ledger",
			arrange: func(r *repo) { r.onABranchFromBeforeLedger() },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.SetUpOn, s.Branch = "main", "old"
				return s
			},
		},
		{
			name:    "no git repository",
			arrange: func(r *repo) { r.notARepository() },
			want: func(r repo) setup.Survey {
				return setup.Survey{Location: setup.LocationNoRepository, OnPath: r.binary, Callable: true}
			},
		},
		{
			name:    "inside a git folder",
			arrange: func(r *repo) { r.insideAGitFolder() },
			want: func(r repo) setup.Survey {
				return setup.Survey{Location: setup.LocationGitFolder, OnPath: r.binary, Callable: true}
			},
		},
		{
			name:    "no ledger on the PATH",
			arrange: func(r *repo) { r.binary = "" },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.OnPath, s.Callable = "", false
				return s
			},
		},
		{
			name:    "another ledger first on the PATH",
			arrange: func(r *repo) { r.self = "/usr/local/bin/ledger" },
			want: func(r repo) setup.Survey {
				s := inWorkingTree(r)
				s.Callable = false
				return s
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.holding(t, tt.files, nil)
			if tt.arrange != nil {
				tt.arrange(&r)
			}

			got, err := r.survey(t)

			got.Init, got.Refusal = setup.Report{}, nil // what init would do is tested apart
			want := tt.want(r)
			if err != nil || !sameSurvey(got, want) {
				t.Errorf("Survey() = %+v, %v\nwant %+v", got, err, want)
			}
		})
	}
}

// sameSurvey reports whether a and b see the same, their errors compared
// by their words, which are what setup shows.
func sameSurvey(a, b setup.Survey) bool {
	words := func(err error) string {
		if err == nil {
			return ""
		}
		return err.Error()
	}
	for _, pair := range [][2]*error{{&a.Newer, &b.Newer}, {&a.NoOwner, &b.NoOwner}, {&a.Unreadable, &b.Unreadable}} {
		if words(*pair[0]) != words(*pair[1]) {
			return false
		}
		*pair[0], *pair[1] = nil, nil
	}
	return reflect.DeepEqual(a, b)
}

func TestSurveyOfSettingsItCantReadSaysSoAsInitRefuses(t *testing.T) {
	skipAsRoot(t)
	r := newRepo(t)
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Dalia\"\n")
	r.chmod(t, ".ledger.toml", 0o000)

	got, err := r.survey(t)

	if err != nil || got.NotSetUp() || got.Owner != "" || !errors.Is(got.Unreadable, fs.ErrPermission) {
		t.Errorf("Survey() of unreadable settings = %+v, %v; want them unreadable, no owner named, and the directions for setting up withheld", got, err)
	}
	if got.Refusal == nil || got.Unreadable == nil || got.Refusal.Error() != got.Unreadable.Error() || fixOf(got.Refusal) != "mend or move .ledger.toml, then ledger setup again" {
		t.Errorf("Survey() refusal = %v, fix %q; want init refusing, as the settings line says: %v", got.Refusal, fixOf(got.Refusal), got.Unreadable)
	}
}

func TestSurveyPreviewsInitWithTheOwnerToAskWhereGitGivesNone(t *testing.T) {
	r := newRepo(t)
	r.git.Exit(userName, 1)

	got, err := r.survey(t)

	want, wantErr := r.init(t, setup.OwnerToAsk)
	if err != nil || wantErr != nil || got.Refusal != nil || !reflect.DeepEqual(got.Init, want) {
		t.Errorf("Survey() = %+v, %v; want Init to be what Init(%q) then reports, %+v, %v", got, err, setup.OwnerToAsk, want, wantErr)
	}
}

func TestSurveyWithNoOwnerStillShowsALaterRefusal(t *testing.T) {
	r := newRepo(t)
	r.git.Exit(userName, 1)
	r.binary = ""

	got, err := r.survey(t)

	want := "ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing"
	if err != nil || !got.AsksOwner || got.Refusal == nil || got.Refusal.Error() != want {
		t.Errorf("Survey() = %+v, %v; want the owner asked for, and the refusal %q", got, err, want)
	}
}

func TestSurveyHoldsInitsRefusalInPlaceOfItsReport(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".ledger/notes.md", "mine\n")

	got, err := r.survey(t)

	want := ".ledger/ is already at " + r.root + ", with no .ledger.toml beside it, so it isn't Ledger's, and init writes nothing over it"
	if err != nil || got.Refusal == nil || got.Refusal.Error() != want || fixOf(got.Refusal) != "move .ledger/ aside, then ledger setup again" ||
		!reflect.DeepEqual(got.Init, setup.Report{}) {
		t.Errorf("Survey() = %+v, %v; want the refusal %q, and no report", got, err, want)
	}
}

func TestSurveyOutsideAnyRepositoryHoldsTheNotSetUpRefusal(t *testing.T) {
	r := newRepo(t)
	r.notARepository()

	got, err := r.survey(t)

	if err != nil || !errors.Is(got.Refusal, project.ErrNotSetUp) || fixOf(got.Refusal) != "git init, then ledger setup" {
		t.Errorf("Survey() = %+v, %v; want the refusal to say the project isn't set up, fixed by git init, then ledger setup", got, err)
	}
}

func TestSurveyInsideAGitFolderHoldsItsRefusal(t *testing.T) {
	r := newRepo(t)
	r.insideAGitFolder()

	got, err := r.survey(t)

	want := "the folder is inside a git folder or a bare repository, which has no working tree for Ledger to work in"
	if err != nil || !errors.Is(got.Refusal, git.ErrNoWorkTree) || !errors.Is(got.Refusal, project.ErrNotSetUp) ||
		got.Refusal.Error() != want || fixOf(got.Refusal) != "run it from the repository's working tree" {
		t.Errorf("Survey() = %+v, %v; want the refusal %q, fixed by running it from the working tree", got, err, want)
	}
}

func TestSurveyFailsWhereItCantAskGit(t *testing.T) {
	r := newRepo(t)
	r.git.Seed(locate, git.Result{Stderr: []byte("fatal: unsafe repository\n")}, &gittest.ExitError{Code: 128})

	_, err := r.survey(t)

	if err == nil || fixOf(err) != "" || !strings.Contains(err.Error(), "unsafe repository") {
		t.Errorf("Survey() error = %v, want git's failure, with no fix", err)
	}
}

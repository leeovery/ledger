package setup_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

const (
	locate       = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	gitDirs      = "rev-parse --path-format=absolute --git-dir --git-common-dir"
	userName     = "config --get user.name"
	hooksPath    = "config --get core.hooksPath"
	setHooksPath = "config --local core.hooksPath .githooks"
)

// repo is a repository's main checkout in a folder of its own, its git
// faked: user.name Lee Overy, core.hooksPath unset.
type repo struct {
	root string
	git  *gittest.Runner
}

func newRepo(t *testing.T) repo {
	t.Helper()
	root := t.TempDir()
	gitDir := filepath.Join(root, ".git")
	if err := os.Mkdir(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout(locate, root+"\n"+gitDir+"\n").
		Stdout(gitDirs, gitDir+"\n"+gitDir+"\n").
		Stdout(userName, "Lee Overy\n").
		Exit(hooksPath, 1).
		Stdout(setHooksPath, "")
	return repo{root: root, git: fake}
}

func (r repo) init(t *testing.T, owner string) (setup.Report, error) {
	t.Helper()
	return setup.Initialiser{Git: r.git, Format: record.Format}.Init(t.Context(), owner)
}

func (r repo) write(t *testing.T, name, text string) {
	t.Helper()
	p := filepath.Join(r.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// hook puts an executable hook of git's own in .git/hooks.
func (r repo) hook(t *testing.T, name string) {
	t.Helper()
	r.write(t, ".git/hooks/"+name, "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(r.root, ".git", "hooks", name), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (r repo) read(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(r.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// ran are the git commands run, by their arguments.
func (r repo) ran() []string {
	var out []string
	for _, c := range r.git.Ran() {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

// snapshot is every file and folder under the root but .git, each with its
// mode and text.
func (r repo) snapshot(t *testing.T) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(r.root, p) // p is under the root WalkDir was given
		if rel == ".git" {
			return fs.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		text := ""
		if !d.IsDir() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text = string(b)
		}
		out[rel] = fmt.Sprintf("%v %q", info.Mode(), text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInitSetsUpAFreshRepository(t *testing.T) {
	r := newRepo(t)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	created := func(p string) setup.Step { return setup.Step{Path: p, Action: setup.ActionCreated} }
	want := setup.Report{
		Owner: "Lee",
		Steps: []setup.Step{
			created(".ledger.toml"),
			created(".ledger/record.jsonl"),
			created(".ledger/sessions/"),
			created(".ledger/research/"),
			created(".ledger/product.md"),
			created(".ledger/plan.md"),
			created(".ledger/glossary.md"),
			created(".githooks/pre-commit"),
			created(".githooks/pre-merge-commit"),
			created(".githooks/pre-push"),
			created(".claude/settings.json"),
			created("CLAUDE.md"),
		},
		HooksPath: setup.HooksPathSet,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Init() = %+v\nwant %+v", got, want)
	}
	if ran := r.ran(); !slices.Contains(ran, setHooksPath) {
		t.Errorf("Init() ran %q, want core.hooksPath set", ran)
	}
}

func TestInitWritesEachFilesText(t *testing.T) {
	r := newRepo(t)
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	tests := []struct {
		file string
		want string
	}{
		{".ledger.toml", "format = 1\nowner = \"Lee\"\n"},
		{".ledger/record.jsonl", ""},
		{".ledger/product.md", "# Product\n"},
		{".ledger/plan.md", "# Plan\n\n## Where we are\n"},
		{".ledger/glossary.md", "# Glossary\n"},
		{"CLAUDE.md", "## The design record\n\nThe design record is kept with Ledger, in `.ledger/`.\n\n" +
			"- `ledger agent` prints how to keep it; the session-start hook prints the same at each start and after each compaction.\n" +
			"- Only `ledger add` writes the record. Never edit `.ledger/record.jsonl`.\n"},
		{".githooks/pre-commit", "#!/bin/sh\n# Ledger: refuse a commit that breaks the design record.\nexec ledger check --staged\n"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			if got := r.read(t, tt.file); got != tt.want {
				t.Errorf("%s = %q, want %q", tt.file, got, tt.want)
			}
		})
	}
}

func TestInitMakesTheHooksExecutableAndTheFoldersEmpty(t *testing.T) {
	r := newRepo(t)
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, hook := range []string{"pre-commit", "pre-merge-commit", "pre-push"} {
		if info, err := os.Stat(filepath.Join(r.root, ".githooks", hook)); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf(".githooks/%s: %v, %v; want it executable", hook, info, err)
		}
	}
	for _, dir := range []string{"sessions", "research"} {
		if entries, err := os.ReadDir(filepath.Join(r.root, ".ledger", dir)); err != nil || len(entries) != 0 {
			t.Errorf(".ledger/%s = %v, %v; want an empty folder", dir, entries, err)
		}
	}
}

func TestInitLeavesCoreHooksPathUnsetWhereGitsOwnHooksWouldStop(t *testing.T) {
	r := newRepo(t)
	r.hook(t, "pre-commit")
	r.hook(t, "pre-push.sample")
	r.write(t, ".git/hooks/pre-merge-commit", "#!/bin/sh\n") // not executable, so git never runs it

	got, err := r.init(t, "")

	if err != nil || got.HooksPath != setup.HooksPathLeftUnset || !slices.Equal(got.GitHooks, []string{"pre-commit"}) || got.GitHooksDir != ".git/hooks" {
		t.Errorf("Init() = %v, %q in %q, %v; want core.hooksPath left unset, naming pre-commit in .git/hooks", got.HooksPath, got.GitHooks, got.GitHooksDir, err)
	}
	if slices.Contains(r.ran(), setHooksPath) {
		t.Errorf("Init() ran %q, want core.hooksPath left unset", r.ran())
	}
}

func TestInitSetsCoreHooksPathWhereGitsOwnHooksAreOnlySamples(t *testing.T) {
	r := newRepo(t)
	r.hook(t, "pre-commit.sample")

	got, err := r.init(t, "")

	if err != nil || got.HooksPath != setup.HooksPathSet || !slices.Contains(r.ran(), setHooksPath) {
		t.Errorf("Init() = %v, %v, ran %q; want core.hooksPath set", got.HooksPath, err, r.ran())
	}
}

// Not parallel: the umask is the process's.
func TestInitMakesItsFoldersOpenToReadWhateverTheUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	r := newRepo(t)

	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, dir := range []string{".ledger", ".ledger/sessions", ".ledger/research", ".githooks", ".claude"} {
		if info, err := os.Stat(filepath.Join(r.root, dir)); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("%s: %v, %v; want it 0755", dir, info, err)
		}
	}
}

func TestInitTakesTheOwnerGivenOverGits(t *testing.T) {
	r := newRepo(t)

	got, err := r.init(t, "Dalia")

	if err != nil || got.Owner != "Dalia" || r.read(t, ".ledger.toml") != "format = 1\nowner = \"Dalia\"\n" {
		t.Errorf("Init(Dalia) = %+v, %v, settings %q; want Dalia the owner", got, err, r.read(t, ".ledger.toml"))
	}
	if slices.Contains(r.ran(), userName) {
		t.Errorf("Init(Dalia) ran %q, want user.name left unread", r.ran())
	}
}

func TestInitLeavesWhatIsAlreadyThere(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".githooks/pre-push", "#!/bin/sh\nmake test\n")
	r.write(t, ".claude/settings.json", `{"model": "opus"}`)
	r.write(t, "CLAUDE.md", "# Shop\n\nBuild with make.")
	r.git.Stdout(hooksPath, ".husky\n")

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := []setup.Step{
		{Path: ".githooks/pre-push", Action: setup.ActionSkipped, Detail: "a hook of that name is already there, so Ledger's isn't installed"},
		{Path: ".claude/settings.json", Action: setup.ActionMerged, Detail: "added Ledger's SessionStart and PreToolUse hooks"},
		{Path: "CLAUDE.md", Action: setup.ActionAppended, Detail: "Ledger's section on the design record"},
	}
	if steps := got.Steps[9:]; !reflect.DeepEqual(steps, want) {
		t.Errorf("Init() steps from the hooks on = %+v\nwant %+v", steps, want)
	}
	if got.HooksPath != setup.HooksPathElsewhere || got.HooksPathWas != ".husky" || slices.Contains(r.ran(), setHooksPath) {
		t.Errorf("Init() hooks path = %v, was %q, ran %q; want .husky reported and left", got.HooksPath, got.HooksPathWas, r.ran())
	}
	if hook := r.read(t, ".githooks/pre-push"); hook != "#!/bin/sh\nmake test\n" {
		t.Errorf(".githooks/pre-push = %q, want it as it was", hook)
	}
	if claude := r.read(t, "CLAUDE.md"); !strings.HasPrefix(claude, "# Shop\n\nBuild with make.\n\n## The design record\n\n") {
		t.Errorf("CLAUDE.md = %q, want Ledger's section after a blank line", claude)
	}
}

func TestInitAddsToALinkedFileThroughItsLink(t *testing.T) {
	r := newRepo(t)
	r.write(t, "AGENTS.md", "# Agents\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(r.root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if link, err := os.Readlink(filepath.Join(r.root, "CLAUDE.md")); err != nil || link != "AGENTS.md" {
		t.Errorf("CLAUDE.md links to %q, %v; want the link kept", link, err)
	}
	if agents := r.read(t, "AGENTS.md"); !strings.HasPrefix(agents, "# Agents\n\n## The design record\n") {
		t.Errorf("AGENTS.md = %q, want Ledger's section added to it", agents)
	}
}

func TestInitCountsALinkThatLeadsNowhereAsAHookThere(t *testing.T) {
	r := newRepo(t)
	if err := os.MkdirAll(filepath.Join(r.root, ".githooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../tools/pre-commit", filepath.Join(r.root, ".githooks", "pre-commit")); err != nil {
		t.Fatal(err)
	}

	got, err := r.init(t, "")

	if err != nil || got.Steps[7].Path != ".githooks/pre-commit" || got.Steps[7].Action != setup.ActionSkipped {
		t.Errorf("Init() = %+v, %v; want .githooks/pre-commit skipped", got.Steps, err)
	}
}

func TestInitWritesNoSectionOrHooksTwice(t *testing.T) {
	r := newRepo(t)
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := os.RemoveAll(filepath.Join(r.root, ".ledger")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(r.root, ".ledger.toml")); err != nil {
		t.Fatal(err)
	}
	r.git.Stdout(hooksPath, ".githooks\n")
	claude, settings := r.read(t, "CLAUDE.md"), r.read(t, ".claude/settings.json")

	got, err := r.init(t, "")

	if err != nil || got.HooksPath != setup.HooksPathKept {
		t.Fatalf("Init() again = %+v, %v; want core.hooksPath kept", got, err)
	}
	for _, s := range got.Steps[7:] {
		if s.Action != setup.ActionSkipped {
			t.Errorf("Init() again: %s %v, want it skipped", s.Path, s.Action)
		}
	}
	if r.read(t, "CLAUDE.md") != claude || r.read(t, ".claude/settings.json") != settings {
		t.Errorf("Init() again changed CLAUDE.md or the settings, want each as it was")
	}
}

func TestInitReportsARepositoryAlreadySetUpAndWritesNothing(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
	before := r.snapshot(t)

	got, err := r.init(t, "")

	if err != nil || !reflect.DeepEqual(got, setup.Report{AlreadySetUp: true, HooksPath: setup.HooksPathSet}) {
		t.Errorf("Init() = %+v, %v; want already set up, its hooks turned on", got, err)
	}
	if after := r.snapshot(t); !maps.Equal(after, before) {
		t.Errorf("Init() wrote %v, want nothing", after)
	}
	if !slices.Contains(r.ran(), setHooksPath) {
		t.Errorf("Init() ran %q, want core.hooksPath set, as in a fresh clone", r.ran())
	}
}

func TestInitInARepositoryAlreadySetUpFollowsTheHooksRules(t *testing.T) {
	tests := []struct {
		name string
		git  func(fake *gittest.Runner)
		hook string // in git's own hooks folder
		want setup.HooksPathChange
	}{
		{name: "hooks already on", git: func(fake *gittest.Runner) { fake.Stdout(hooksPath, ".githooks\n") }, want: setup.HooksPathKept},
		{name: "core.hooksPath elsewhere", git: func(fake *gittest.Runner) { fake.Stdout(hooksPath, ".husky\n") }, want: setup.HooksPathElsewhere},
		{name: "a hook of git's own", hook: "pre-commit", want: setup.HooksPathLeftUnset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
			if tt.git != nil {
				tt.git(r.git)
			}
			if tt.hook != "" {
				r.hook(t, tt.hook)
			}

			got, err := r.init(t, "")

			if err != nil || !got.AlreadySetUp || got.HooksPath != tt.want || slices.Contains(r.ran(), setHooksPath) {
				t.Errorf("Init() = %+v, %v, ran %q; want already set up, hooks %v, core.hooksPath not set", got, err, r.ran(), tt.want)
			}
		})
	}
}

func TestInitRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string // written before init runs
		git     func(fake *gittest.Runner)
		want    string
		wantFix string
	}{
		{
			name:    "a .ledger folder that isn't Ledger's",
			files:   map[string]string{".ledger/notes.md": "mine\n"},
			want:    ".ledger/ is already at ROOT, with no .ledger.toml beside it, so it isn't Ledger's, and init writes nothing over it",
			wantFix: "move .ledger/ aside, then ledger init",
		},
		{
			name:    "a linked worktree",
			git:     func(fake *gittest.Runner) { fake.Stdout(gitDirs, "/work/shop/.git/worktrees/wt\n/work/shop/.git\n") },
			want:    "this is a linked worktree, and ledger init sets up the repository from its main checkout",
			wantFix: "run ledger init in the repository's main checkout",
		},
		{
			name:    "no owner given, and no user.name",
			git:     func(fake *gittest.Runner) { fake.Exit(userName, 1) },
			want:    "no owner: --owner isn't given, and git's user.name is unset",
			wantFix: "ledger init --owner NAME, NAME being whose agreement Claude's calls wait on",
		},
		{
			name:    "Claude as the owner",
			git:     func(fake *gittest.Runner) { fake.Stdout(userName, "Claude Code\n") },
			want:    "the owner can't be Claude: Claude's calls wait on the owner's agreement",
			wantFix: "ledger init --owner NAME, NAME being whose agreement Claude's calls wait on",
		},
		{
			name:    "Claude's settings that aren't JSON",
			files:   map[string]string{".claude/settings.json": `{"model": "opus"`},
			want:    "can't add Ledger's hooks to Claude Code's settings, so nothing was written: .claude/settings.json: not JSON: it ends before the object does",
			wantFix: "mend .claude/settings.json, then ledger init",
		},
		{
			name:    "Claude's settings that aren't a file",
			files:   map[string]string{".claude/settings.json/x": ""},
			want:    ".claude/settings.json isn't a file, so init can't add Ledger's part to it, and wrote nothing",
			wantFix: "move .claude/settings.json aside, then ledger init",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			for name, text := range tt.files {
				r.write(t, name, text)
			}
			if tt.git != nil {
				tt.git(r.git)
			}
			before := r.snapshot(t)

			_, err := r.init(t, "")

			want := strings.ReplaceAll(tt.want, "ROOT", r.root)
			if err == nil || err.Error() != want || fixOf(err) != tt.wantFix {
				t.Errorf("Init() error = %v, fix %q; want %q, fix %q", err, fixOf(err), want, tt.wantFix)
			}
			if after := r.snapshot(t); !maps.Equal(after, before) {
				t.Errorf("Init() refused, but wrote %v", after)
			}
			if slices.Contains(r.ran(), setHooksPath) {
				t.Errorf("Init() refused, but set core.hooksPath")
			}
		})
	}
}

func TestInitRefusesOutsideAnyRepository(t *testing.T) {
	r := newRepo(t)
	r.git.Seed(locate, git.Result{Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, &gittest.ExitError{Code: 128})

	_, err := r.init(t, "")

	if want := "this project isn't set up for Ledger: the folder is in no git repository"; err == nil || err.Error() != want || fixOf(err) != "git init, then ledger init" {
		t.Errorf("Init() error = %v, fix %q; want %q", err, fixOf(err), want)
	}
}

func TestInitThatFailsWhileWritingLeavesNothingWritten(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".claude/settings.json", "{}")
	claude := filepath.Join(r.root, ".claude")
	if err := os.Chmod(claude, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(claude, 0o755) }) // so TempDir can remove it
	before := r.snapshot(t)

	_, err := r.init(t, "")

	if err == nil || !strings.HasSuffix(err.Error(), "nothing was changed") {
		t.Errorf("Init() error = %v, want a failure that changed nothing", err)
	}
	if after := r.snapshot(t); !maps.Equal(after, before) {
		t.Errorf("Init() failed, but left %v", after)
	}
	if slices.Contains(r.ran(), setHooksPath) {
		t.Errorf("Init() failed, but set core.hooksPath")
	}
}

func fixOf(err error) string {
	if f, ok := errors.AsType[interface {
		error
		Fix() string
	}](err); ok {
		return f.Fix()
	}
	return ""
}

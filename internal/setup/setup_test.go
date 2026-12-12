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
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

const (
	locate    = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	gitDirs   = "rev-parse --path-format=absolute --git-dir --git-common-dir"
	userName  = "config --get user.name"
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
	remotes   = "remote"
	// headHolds and branchTips are how git is asked whether HEAD, or a
	// branch's tip, holds settings.
	headHolds  = "rev-parse --verify --quiet --end-of-options HEAD:.ledger.toml"
	branchTips = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"
)

// repo is a repository's main checkout in a folder of its own, its git
// faked: user.name Lee Overy, core.hooksPath unset, so git runs hooks from
// .git/hooks, no branch holding settings, and main checked out, the
// default branch, with no commit yet and no remote. A ledger is at binary, as
// found on the PATH, and self, this ledger, is it.
type repo struct {
	root   string
	git    *gittest.Runner
	binary string
	self   string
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
		Stdout(hooksDir, filepath.Join(gitDir, "hooks")+"\n").
		Exit(headHolds, 1).Stdout(branchTips, "").
		Stdout(lfsVersion, "git-lfs/3.8.1\n").
		Stdout(headRef, "refs/heads/main\n").Stdout(remotes, "").Stdout(branchList, "").Exit(verify("HEAD"), 1).
		GitFolder(gitDir)
	binary := fakeLedger(t)
	return repo{root: root, git: fake, binary: binary, self: binary}
}

// headRef is how git is asked which branch is checked out.
const headRef = "symbolic-ref --quiet HEAD"

// lfsVersion is how git is asked whether git-lfs is installed.
const lfsVersion = "lfs version"

// fakeLedger is a ledger, executable, in a folder of its own.
func fakeLedger(t *testing.T) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "ledger")
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"), githooks.Perm); err != nil {
		t.Fatal(err)
	}
	return at
}

// branchList is how git is asked for the branches here, as the default
// branch's rule asks.
const branchList = "for-each-ref --format=%(refname) refs/heads"

// verify is how git is asked whether ref names a commit.
func verify(ref string) string {
	return "rev-parse --verify --quiet --end-of-options " + ref + "^{commit}"
}

// onABranchFromBeforeLedger has git hold a local main, the default
// branch, not checked out, whose commit holds .ledger.toml.
func (r repo) onABranchFromBeforeLedger() {
	const main = "1111111111111111111111111111111111111111"
	r.git.Stdout(branchTips, main+" refs/heads/main \n").Stdout("cat-file --batch-check", "2222222222222222222222222222222222222222 blob 20\n").
		Stdout(remotes, "").Stdout(branchList, "refs/heads/main\nrefs/heads/old\n").Stdout(verify("refs/heads/main"), main+"\n").
		Stdout(headRef, "refs/heads/old\n")
}

// hooksAt has git hold core.hooksPath as dir, a folder at the root.
func (r repo) hooksAt(dir string) {
	r.git.Stdout(hooksPath, dir+"\n").Stdout(hooksDir, filepath.Join(r.root, dir)+"\n")
}

// ledgersHook puts Ledger's own hook of the name in .git/hooks, calling
// the ledger at binary.
func (r repo) ledgersHook(t *testing.T, name, binary string) {
	t.Helper()
	r.gitHook(t, name, githooks.Call{Binary: binary}.Script(name))
}

func (r repo) init(t *testing.T, owner string) (setup.Report, error) {
	t.Helper()
	return setup.Initialiser{Git: r.git, Format: record.Format, Binary: r.binary, Self: r.self}.Init(t.Context(), owner)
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

// setUp makes the repository one set up for Ledger, owned by Lee, its
// record's folders there.
func (r repo) setUp(t *testing.T) {
	t.Helper()
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
	for _, dir := range []string{".ledger/sessions", ".ledger/research"} {
		if err := os.MkdirAll(filepath.Join(r.root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// linking makes each of links, by its path from the root, to its target.
func (r repo) linking(t *testing.T, links map[string]string) {
	t.Helper()
	for at, target := range links {
		if err := os.Symlink(target, filepath.Join(r.root, at)); err != nil {
			t.Fatal(err)
		}
	}
}

// gitHook puts an executable hook of the name in .git/hooks.
func (r repo) gitHook(t *testing.T, name, script string) {
	t.Helper()
	r.write(t, ".git/hooks/"+name, script)
	if err := os.Chmod(filepath.Join(r.root, ".git", "hooks", name), githooks.Perm); err != nil {
		t.Fatal(err)
	}
}

// lfsNote is what init says where Ledger's pre-push takes in Git LFS's.
const lfsNote = "; git lfs install will now say the pre-push hook already exists, which is expected"

// lfsPrePush is the pre-push hook git lfs install writes, in git-lfs 3.8.1.
const lfsPrePush = "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { printf >&2 \"\\n%s\\n\\n\" \"This repository is configured for Git LFS but 'git-lfs' was not found on your path. If you no longer wish to use Git LFS, remove this hook by deleting the 'pre-push' file in the hooks directory (set by 'core.hookspath'; usually '.git/hooks').\"; exit 2; }\ngit lfs pre-push \"$@\"\n"

// setsNoConfig fails the test where init set anything in git's config,
// core.hooksPath above all.
func (r repo) setsNoConfig(t *testing.T) {
	t.Helper()
	for _, c := range r.ran() {
		if strings.HasPrefix(c, "config --local") && !strings.Contains(c, " --get ") {
			t.Errorf("Init() ran %q, want git's config left alone", c)
		}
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

// snapshot is every file, folder and link under the root but those of
// .git outside .git/hooks, each with its mode and text.
func (r repo) snapshot(t *testing.T) map[string]string {
	t.Helper()
	out := make(map[string]string)
	err := filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(r.root, p) // p is under the root WalkDir was given
		hooks := filepath.Join(".git", "hooks")
		switch {
		case rel == ".git":
			return nil
		case rel != hooks && strings.HasPrefix(rel, ".git"+string(filepath.Separator)) && !strings.HasPrefix(rel, hooks+string(filepath.Separator)):
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		text, err := snapshotText(p, d)
		if err != nil {
			return err
		}
		out[rel] = fmt.Sprintf("%v %q", info.Mode(), text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// snapshotText is what a snapshot holds of the entry at p: a file's text,
// where a link leads, and nothing for a folder.
func snapshotText(p string, d fs.DirEntry) (string, error) {
	switch {
	case d.IsDir():
		return "", nil
	case d.Type()&fs.ModeSymlink != 0:
		target, err := os.Readlink(p)
		return "link to " + target, err
	}
	b, err := os.ReadFile(p)
	return string(b), err
}

func TestInitSetsUpAFreshRepository(t *testing.T) {
	r := newRepo(t)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	created := func(p string) setup.Step { return setup.Step{Path: p, Action: setup.ActionCreated} }
	want := setup.Report{
		Owner:  "Lee",
		Binary: r.binary,
		Steps: []setup.Step{
			created(".ledger.toml"),
			created(".ledger/record.jsonl"),
			created(".ledger/sessions/"),
			created(".ledger/research/"),
			created(".ledger/product.md"),
			created(".ledger/plan.md"),
			created(".ledger/glossary.md"),
			created(".git/hooks/pre-commit"),
			created(".git/hooks/pre-merge-commit"),
			created(".git/hooks/pre-push"),
			created(".claude/settings.json"),
			created("CLAUDE.md"),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Init() = %+v\nwant %+v", got, want)
	}
	r.setsNoConfig(t)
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
		{".git/hooks/pre-commit", "#!/bin/sh\nexec '" + r.binary + "' hook pre-commit\n"},
		{".git/hooks/pre-push", "#!/bin/sh\nexec '" + r.binary + "' hook pre-push \"$@\"\n"},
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
		if info, err := os.Stat(filepath.Join(r.root, ".git", "hooks", hook)); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf(".git/hooks/%s: %v, %v; want it executable", hook, info, err)
		}
	}
	for _, dir := range []string{"sessions", "research"} {
		if entries, err := os.ReadDir(filepath.Join(r.root, ".ledger", dir)); err != nil || len(entries) != 0 {
			t.Errorf(".ledger/%s = %v, %v; want an empty folder", dir, entries, err)
		}
	}
}

func TestInitWritesLedgersHooksBesideGitsSamples(t *testing.T) {
	r := newRepo(t)
	r.gitHook(t, "pre-commit.sample", "#!/bin/sh\n")

	got, err := r.init(t, "")

	if err != nil || got.Steps[7] != (setup.Step{Path: ".git/hooks/pre-commit", Action: setup.ActionCreated}) || !got.Hooks.On() {
		t.Errorf("Init() = %+v, %v; want .git/hooks/pre-commit created, and the hooks on", got, err)
	}
	if sample := r.read(t, ".git/hooks/pre-commit.sample"); sample != "#!/bin/sh\n" {
		t.Errorf(".git/hooks/pre-commit.sample = %q, want it as it was", sample)
	}
}

func TestInitPutsLedgersPrePushInPlaceOfGitLFSs(t *testing.T) {
	r := newRepo(t)
	r.gitHook(t, "pre-push", lfsPrePush)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := setup.Step{Path: ".git/hooks/pre-push", Action: setup.ActionReplaced, Detail: "Git LFS's, with Ledger's, which runs Git LFS's once its check passes" + lfsNote}
	if got.Steps[9] != want || !got.Hooks.On() {
		t.Errorf("Init() = %+v, hooks %q; want %+v, and the hooks on", got.Steps[9], strings.Join(got.Hooks.InitReports(r.binary), "\n"), want)
	}
	if hook, want := r.read(t, ".git/hooks/pre-push"), "#!/bin/sh\nexec '"+r.binary+"' hook pre-push --lfs \"$@\"\n"; hook != want {
		t.Errorf(".git/hooks/pre-push = %q, want %q", hook, want)
	}
}

func TestInitLeavesAHookOfThatNameAndSaysLedgerCantConfirmIt(t *testing.T) {
	r := newRepo(t)
	own := lfsPrePush + "make lint\n"
	r.gitHook(t, "pre-push", own)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := []setup.Step{
		{Path: ".git/hooks/pre-commit", Action: setup.ActionCreated},
		{Path: ".git/hooks/pre-merge-commit", Action: setup.ActionCreated},
		{Path: ".git/hooks/pre-push", Action: setup.ActionSkipped, Detail: "a hook of that name is already there, and isn't Ledger's"},
	}
	if steps := got.Steps[7:10]; !reflect.DeepEqual(steps, want) {
		t.Errorf("Init() hooks' steps = %+v\nwant %+v", steps, want)
	}
	if hook := r.read(t, ".git/hooks/pre-push"); hook != own {
		t.Errorf(".git/hooks/pre-push = %q, want the project's as it was", hook)
	}
	if wantReport := "Ledger can't confirm git's hooks check the record: .git/hooks/pre-push isn't Ledger's; make .git/hooks/pre-push run `'" + r.binary + "' hook pre-push"; !strings.HasPrefix(strings.Join(got.Hooks.InitReports(r.binary), "\n"), wantReport) {
		t.Errorf("Init() hooks = %q, want it to open %q", strings.Join(got.Hooks.InitReports(r.binary), "\n"), wantReport)
	}
}

func TestInitRewritesLedgersHooksThatCallAnotherLedger(t *testing.T) {
	tests := []struct {
		name   string
		before string // the pre-push there, calling OLD
		want   string // the pre-push after, calling NEW
	}{
		{"Ledger's pre-push", "#!/bin/sh\nexec 'OLD' hook pre-push \"$@\"\n", "#!/bin/sh\nexec 'NEW' hook pre-push \"$@\"\n"},
		{"Ledger's pre-push running Git LFS's", "#!/bin/sh\nexec 'OLD' hook pre-push --lfs \"$@\"\n", "#!/bin/sh\nexec 'NEW' hook pre-push --lfs \"$@\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.setUp(t)
			r.ledgersHook(t, "pre-commit", r.binary)
			r.ledgersHook(t, "pre-merge-commit", r.binary)
			old := "/usr/local/Cellar/ledger/0.1.0/bin/ledger"
			r.gitHook(t, "pre-push", strings.ReplaceAll(tt.before, "OLD", old))

			got, err := r.init(t, "")

			want := []setup.Step{
				{Path: ".git/hooks/pre-commit", Action: setup.ActionSkipped, Detail: "Ledger's hook is already there"},
				{Path: ".git/hooks/pre-merge-commit", Action: setup.ActionSkipped, Detail: "Ledger's hook is already there"},
				{Path: ".git/hooks/pre-push", Action: setup.ActionRewritten, Detail: "Ledger's, to call " + r.binary},
			}
			if err != nil || !reflect.DeepEqual(got.Steps, want) || !got.Hooks.On() {
				t.Errorf("Init() = %+v, %v, hooks %q; want %+v, and the hooks on", got.Steps, err, strings.Join(got.Hooks.InitReports(r.binary), "\n"), want)
			}
			if hook, want := r.read(t, ".git/hooks/pre-push"), strings.ReplaceAll(tt.want, "NEW", r.binary); hook != want {
				t.Errorf(".git/hooks/pre-push = %q, want %q", hook, want)
			}
		})
	}
}

func TestInitWritesLedgersHooksOnlyWhereTheLedgerOnThePathIsThisOne(t *testing.T) {
	const (
		none  = "ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing"
		noFix = "put ledger on the PATH, then ledger setup again"
		other = "the ledger first on the PATH is OTHER, not this one, SELF, so the git hooks init writes would run another, and it wrote nothing"
		oFix  = "put this ledger first on the PATH, or run the one there, then ledger setup again"
	)
	tests := []struct {
		name    string
		onPath  string // the ledger on the PATH: "" for none, "other" for another, "link" for a link to this one
		setUp   bool   // .ledger.toml there, with each of Ledger's hooks
		lost    bool   // pre-commit, of those, calling a ledger that's gone
		want    string
		wantFix string
	}{
		{name: "none on the PATH", want: none, wantFix: noFix},
		{name: "another first on the PATH", onPath: "other", want: other, wantFix: oFix},
		{name: "none on the PATH, and a hook of Ledger's calling one that's gone", setUp: true, lost: true, want: none, wantFix: noFix},
		{name: "a link on the PATH to this one", onPath: "link"},
		{name: "none on the PATH, and Ledger's hooks there, calling one that is", setUp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			if tt.setUp {
				r.setUp(t)
				for _, name := range githooks.Names() {
					r.ledgersHook(t, name, r.binary)
				}
			}
			if tt.lost {
				r.ledgersHook(t, "pre-commit", "/nowhere/ledger")
			}
			switch tt.onPath {
			case "":
				r.binary = ""
			case "other":
				r.binary = fakeLedgerIn(t, r.root, "other")
			case "link":
				r.binary = linkTo(t, r.self, filepath.Join(r.root, "bin", "ledger"))
			}
			before := r.snapshot(t)

			_, err := r.init(t, "")

			want := strings.NewReplacer("OTHER", r.binary, "SELF", r.self).Replace(tt.want)
			if tt.want == "" {
				if err != nil {
					t.Errorf("Init() error = %v, want none", err)
				}
				return
			}
			if err == nil || err.Error() != want || fixOf(err) != tt.wantFix {
				t.Errorf("Init() error = %v, fix %q; want %q, fix %q", err, fixOf(err), want, tt.wantFix)
			}
			if after := r.snapshot(t); !maps.Equal(after, before) {
				t.Errorf("Init() refused, but wrote %v", after)
			}
		})
	}
}

func TestInitWritesPrePushToRunGitLFSsWhereTheRepositoryUsesIt(t *testing.T) {
	t.Run("in a fresh set-up", func(t *testing.T) {
		r := newRepo(t)
		r.write(t, ".gitattributes", "*.bin filter=lfs diff=lfs merge=lfs -text\n")

		got, err := r.init(t, "")

		if err != nil || got.Steps[9] != (setup.Step{Path: ".git/hooks/pre-push", Action: setup.ActionCreated}) || !got.Hooks.On() {
			t.Errorf("Init() = %+v, %v; want pre-push created, and the hooks on", got, err)
		}
		if hook, want := r.read(t, ".git/hooks/pre-push"), "#!/bin/sh\nexec '"+r.binary+"' hook pre-push --lfs \"$@\"\n"; hook != want {
			t.Errorf(".git/hooks/pre-push = %q, want %q", hook, want)
		}
	})
	t.Run("where git-lfs isn't installed", func(t *testing.T) {
		r := newRepo(t)
		r.git.Exit(lfsVersion, 1)
		r.write(t, ".gitattributes", "*.bin filter=lfs diff=lfs merge=lfs -text\n")

		got, err := r.init(t, "")

		want := []string{
			"git hooks: on, so ledger hook checks the record before each commit, merge and push",
			"report: Git LFS is used here, but git-lfs isn't installed, so a push sends no LFS objects; install git-lfs, then run ledger init",
		}
		if lines := got.Hooks.InitLines(r.binary); err != nil || got.Steps[9] != (setup.Step{Path: ".git/hooks/pre-push", Action: setup.ActionCreated}) || !slices.Equal(lines, want) {
			t.Errorf("Init() = %+v, %v, saying %q; want pre-push created, saying %q", got.Steps, err, lines, want)
		}
		if hook, want := r.read(t, ".git/hooks/pre-push"), "#!/bin/sh\nexec '"+r.binary+"' hook pre-push \"$@\"\n"; hook != want {
			t.Errorf(".git/hooks/pre-push = %q, want the plain hook, %q", hook, want)
		}
	})
	t.Run("where Git LFS came after Ledger", func(t *testing.T) {
		r := newRepo(t)
		r.setUp(t)
		for _, name := range githooks.Names() {
			r.ledgersHook(t, name, r.binary)
		}
		r.gitHook(t, "post-checkout", strings.ReplaceAll(lfsPrePush, "pre-push", "post-checkout"))

		got, err := r.init(t, "")

		want := setup.Step{Path: ".git/hooks/pre-push", Action: setup.ActionRewritten, Detail: "Ledger's, to run Git LFS's too" + lfsNote}
		if err != nil || got.Steps[2] != want || !got.Hooks.On() {
			t.Errorf("Init() = %+v, %v; want %+v, and the hooks on", got.Steps, err, want)
		}
		if hook, want := r.read(t, ".git/hooks/pre-push"), "#!/bin/sh\nexec '"+r.binary+"' hook pre-push --lfs \"$@\"\n"; hook != want {
			t.Errorf(".git/hooks/pre-push = %q, want %q", hook, want)
		}
	})
}

// fakeLedgerIn is a ledger, executable, in the folder name under root.
func fakeLedgerIn(t *testing.T, root, name string) string {
	t.Helper()
	at := filepath.Join(root, name, "ledger")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"), githooks.Perm); err != nil {
		t.Fatal(err)
	}
	return at
}

// linkTo is a link at at to target.
func linkTo(t *testing.T, target, at string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, at); err != nil {
		t.Fatal(err)
	}
	return at
}

// Not parallel: the umask is the process's.
func TestInitMakesItsFoldersOpenToReadWhateverTheUmask(t *testing.T) {
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	r := newRepo(t)

	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, dir := range []string{".ledger", ".ledger/sessions", ".ledger/research", ".git/hooks", ".claude"} {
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
	r.write(t, ".claude/settings.json", `{"model": "opus"}`)
	r.write(t, "CLAUDE.md", "# Shop\n\nBuild with make.")

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := []setup.Step{
		{Path: ".claude/settings.json", Action: setup.ActionMerged, Detail: "added Ledger's SessionStart and PreToolUse hooks"},
		{Path: "CLAUDE.md", Action: setup.ActionAppended, Detail: "Ledger's section on the design record"},
	}
	if steps := got.Steps[10:]; !reflect.DeepEqual(steps, want) {
		t.Errorf("Init() steps after the hooks = %+v\nwant %+v", steps, want)
	}
	if claude := r.read(t, "CLAUDE.md"); !strings.HasPrefix(claude, "# Shop\n\nBuild with make.\n\n## The design record\n\n") {
		t.Errorf("CLAUDE.md = %q, want Ledger's section after a blank line", claude)
	}
}

func TestInitWritesNoGitHooksWhereCoreHooksPathIsSet(t *testing.T) {
	r := newRepo(t)
	r.hooksAt(".husky/_")

	got, err := r.init(t, "")

	const wrote = "wrote no git hooks: core.hooksPath is .husky/_, where git runs the project's own"
	if lines := got.Hooks.InitLines(r.binary); err != nil || len(lines) == 0 || lines[0] != wrote {
		t.Fatalf("Init() = %q, %v; want it to open %q", lines, err, wrote)
	}
	for _, s := range got.Steps {
		if strings.Contains(s.Path, "hooks/") || strings.HasPrefix(s.Path, ".husky") {
			t.Errorf("Init() planned %s, want no git hook", s.Path)
		}
	}
	for _, dir := range []string{".husky", ".git/hooks"} {
		if _, err := os.Stat(filepath.Join(r.root, dir)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s after init: %v, want it never made", dir, err)
		}
	}
	if got.Hooks.On() {
		t.Errorf("Init() hooks on, want Ledger unable to confirm husky's")
	}
	r.setsNoConfig(t)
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
	if err := os.MkdirAll(filepath.Join(r.root, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../tools/pre-commit", filepath.Join(r.root, ".git", "hooks", "pre-commit")); err != nil {
		t.Fatal(err)
	}

	got, err := r.init(t, "")

	if err != nil || got.Steps[7].Path != ".git/hooks/pre-commit" || got.Steps[7].Action != setup.ActionSkipped {
		t.Errorf("Init() = %+v, %v; want .git/hooks/pre-commit skipped", got.Steps, err)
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
	claude, settings := r.read(t, "CLAUDE.md"), r.read(t, ".claude/settings.json")

	got, err := r.init(t, "")

	if err != nil || !got.Hooks.On() {
		t.Fatalf("Init() again = %+v, %v; want the hooks on", got, err)
	}
	for _, s := range got.Steps[7:] {
		if s.Action != setup.ActionSkipped {
			t.Errorf("Init() again: %s %v, want it skipped", s.Path, s.Action)
		}
	}
	if s := got.Steps[7]; s.Detail != "Ledger's hook is already there" {
		t.Errorf("Init() again: %s skipped as %q, want it Ledger's", s.Path, s.Detail)
	}
	if r.read(t, "CLAUDE.md") != claude || r.read(t, ".claude/settings.json") != settings {
		t.Errorf("Init() again changed CLAUDE.md or the settings, want each as it was")
	}
}

func TestInitInAFreshCloneWritesLedgersHooksAndTheFoldersGitDroppedAndNothingElse(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
	r.write(t, ".ledger/record.jsonl", "")
	r.write(t, ".ledger/sessions/2026-12-01.md", "# 1 Dec 2026\n")
	r.ledgersHook(t, "pre-commit", r.binary)
	before := r.snapshot(t)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := setup.Report{
		AlreadySetUp: true,
		Binary:       r.binary,
		Steps: []setup.Step{
			{Path: ".ledger/research/", Action: setup.ActionCreated},
			{Path: ".git/hooks/pre-commit", Action: setup.ActionSkipped, Detail: "Ledger's hook is already there"},
			{Path: ".git/hooks/pre-merge-commit", Action: setup.ActionCreated},
			{Path: ".git/hooks/pre-push", Action: setup.ActionCreated},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Init() = %+v\nwant %+v", got, want)
	}
	after := r.snapshot(t)
	for _, name := range []string{".git/hooks/pre-merge-commit", ".git/hooks/pre-push", ".ledger/research"} {
		delete(after, filepath.FromSlash(name))
	}
	if !maps.Equal(after, before) {
		t.Errorf("Init() wrote %v, want only the two missing hooks and the research folder, empty", after)
	}
	if entries, err := os.ReadDir(filepath.Join(r.root, ".ledger", "research")); err != nil || len(entries) != 0 {
		t.Errorf(".ledger/research holds %v, %v; want it made, and empty", entries, err)
	}
	r.setsNoConfig(t)
}

func TestInitInARepositoryAlreadySetUpNamesAHookThatIsntLedgers(t *testing.T) {
	r := newRepo(t)
	r.setUp(t)
	r.gitHook(t, "pre-commit", "#!/bin/sh\nmake lint\n")

	got, err := r.init(t, "")

	skipped := setup.Step{Path: ".git/hooks/pre-commit", Action: setup.ActionSkipped, Detail: "a hook of that name is already there, and isn't Ledger's"}
	if err != nil || len(got.Steps) != 3 || got.Steps[0] != skipped {
		t.Errorf("Init() steps = %+v, %v; want first %+v", got.Steps, err, skipped)
	}
	want := "Ledger can't confirm git's hooks check the record: .git/hooks/pre-commit isn't Ledger's; " +
		"make .git/hooks/pre-commit run `'" + r.binary + "' hook pre-commit || exit 1`, before anything else"
	if strings.Join(got.Hooks.InitReports(r.binary), "\n") != want {
		t.Errorf("Init() hooks = %q, want %q", strings.Join(got.Hooks.InitReports(r.binary), "\n"), want)
	}
}

func TestInitInARepositoryAlreadySetUpWritesNoHooksWhereCoreHooksPathIsSet(t *testing.T) {
	r := newRepo(t)
	r.setUp(t)
	r.hooksAt(".husky")
	before := r.snapshot(t)

	got, err := r.init(t, "")

	if lines := got.Hooks.InitLines(r.binary); err != nil || len(got.Steps) != 0 || len(lines) == 0 || !strings.Contains(lines[0], "core.hooksPath is .husky,") {
		t.Errorf("Init() = %+v, %v; want no steps, and .husky reported", got, err)
	}
	if after := r.snapshot(t); !maps.Equal(after, before) {
		t.Errorf("Init() wrote %v, want nothing", after)
	}
	r.setsNoConfig(t)
}

func TestInitWritesNoGitHooksWhereCoreHooksPathIsEmpty(t *testing.T) {
	r := newRepo(t)
	r.git.Stdout(hooksPath, "\n")

	got, err := r.init(t, "")

	const want = "git hooks are off, so nothing checks the record before a commit or a push: core.hooksPath is empty, so git runs no hooks; " +
		"unset it with git config --unset core.hooksPath, then run ledger init"
	if err != nil || len(got.Steps) != 9 || strings.Join(got.Hooks.InitReports(r.binary), "\n") != want {
		t.Errorf("Init() = %+v, %v; want no hooks written, and %q", got, err, want)
	}
	r.setsNoConfig(t)
}

func TestInitRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string // written before init runs
		dirs    []string          // folders made before init runs, empty
		links   map[string]string // links made before init runs, by path, to their targets
		git     func(fake *gittest.Runner)
		want    string
		wantFix string
	}{
		{
			name:    "a .ledger folder that isn't Ledger's",
			files:   map[string]string{".ledger/notes.md": "mine\n"},
			want:    ".ledger/ is already at ROOT, with no .ledger.toml beside it, so it isn't Ledger's, and init writes nothing over it",
			wantFix: "move .ledger/ aside, then ledger setup again",
		},
		{
			name:    "a working tree whose settings are gone, though HEAD holds them",
			git:     func(fake *gittest.Runner) { fake.Stdout(headHolds, "abc\n") },
			want:    ".ledger.toml is gone from the working tree, though HEAD holds it",
			wantFix: "restore it with git restore .ledger.toml",
		},
		{
			name:    "a branch from before Ledger was set up on the default branch",
			git:     func(fake *gittest.Runner) { repo{git: fake}.onABranchFromBeforeLedger() },
			want:    "this branch is from before Ledger was set up: main holds .ledger.toml, and this checkout doesn't",
			wantFix: "rebase onto main, or merge it, rather than start a second record",
		},
		{
			name:    "a branch from before Ledger, an empty .ledger/research/ left over",
			dirs:    []string{".ledger/research"},
			git:     func(fake *gittest.Runner) { repo{git: fake}.onABranchFromBeforeLedger() },
			want:    "this branch is from before Ledger was set up: main holds .ledger.toml, and this checkout doesn't",
			wantFix: "rebase onto main, or merge it, rather than start a second record",
		},
		{
			name:    "a linked worktree",
			git:     linked,
			want:    "this is a linked worktree, and ledger init sets up the repository from its main checkout",
			wantFix: "run ledger setup again in the repository's main checkout",
		},
		{
			name: "a bare repository's worktree off the default branch, which no worktree has",
			git:  func(fake *gittest.Runner) { linkedToABareRepository(fake, "feature") },
			want: "this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, main, which no worktree has checked out",
			wantFix: "add a worktree on it with git worktree add <path> main, then ledger setup again in the worktree on main",
		},
		{
			name: "a bare repository's worktree off the default branch, whose worktree's folder is gone",
			git: func(fake *gittest.Runner) {
				linkedToABareRepository(fake, "feature")
				fake.Stdout(worktrees, "worktree /work/shop.git\nbare\n\nworktree /work/main\nbranch refs/heads/main\n"+
					"prunable gitdir file points to non-existent location\n\nworktree /work/wt\nbranch refs/heads/feature\n")
			},
			want: "this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, main, checked out at /work/main, a folder that's gone",
			wantFix: "run git worktree prune, then git worktree add <path> main, then ledger setup again in the worktree on main",
		},
		{
			name: "a bare repository's worktree on no branch",
			git: func(fake *gittest.Runner) {
				linkedToABareRepository(fake, "feature")
				fake.Exit(headRef, 1)
			},
			want: "this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, main, which no worktree has checked out",
			wantFix: "add a worktree on it with git worktree add <path> main, then ledger setup again in the worktree on main",
		},
		{
			name: "a bare repository's worktree, the repository's HEAD naming no branch, and git naming none",
			git: func(fake *gittest.Runner) {
				linkedToABareRepository(fake, "feature")
				fake.Exit("--git-dir=/work/shop.git symbolic-ref --quiet HEAD", 1).Stdout(branchList, "refs/heads/feature\nrefs/heads/other\n")
			},
			want: "this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, but Ledger can't find the default branch: the bare repository's HEAD names a commit, " +
				"not a branch, and there's no main or master",
			wantFix: "point the bare repository's HEAD at the default branch, with git symbolic-ref HEAD refs/heads/<branch> run in the " +
				"bare repository, then ledger setup again in the worktree on the default branch",
		},
		{
			name: "a bare repository's worktree, the repository's HEAD naming a branch with no commit, and git naming none",
			git: func(fake *gittest.Runner) {
				linkedToABareRepository(fake, "feature")
				fake.Exit(verify("refs/heads/main"), 1).Stdout(branchList, "refs/heads/feature\nrefs/heads/other\n")
			},
			want: "this is a linked worktree of a bare repository, which has no main checkout, so ledger init sets the repository up " +
				"from the worktree on the default branch, but Ledger can't find the default branch: the bare repository's HEAD names main, " +
				"which holds no commit, and no main or master does",
			wantFix: "point the bare repository's HEAD at the default branch, with git symbolic-ref HEAD refs/heads/<branch> run in the " +
				"bare repository, then ledger setup again in the worktree on the default branch",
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
			wantFix: "mend .claude/settings.json, then ledger setup again",
		},
		{
			name:    "CLAUDE.md a link to a file that isn't there",
			links:   map[string]string{"CLAUDE.md": "AGENTS.md"},
			want:    "CLAUDE.md is a link to something that isn't there, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move CLAUDE.md, then ledger setup again",
		},
		{
			name:    "CLAUDE.md a link to itself",
			links:   map[string]string{"CLAUDE.md": "CLAUDE.md"},
			want:    "CLAUDE.md is a link that leads round to itself, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move CLAUDE.md, then ledger setup again",
		},
		{
			name:    ".claude a link to nothing",
			links:   map[string]string{".claude": "nowhere"},
			want:    ".claude is a link to something that isn't there, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move .claude, then ledger setup again",
		},
		{
			name:    ".claude a file",
			files:   map[string]string{".claude": "notes\n"},
			want:    ".claude is a file where init needs a folder, so it can't set the project up, and wrote nothing",
			wantFix: "move .claude aside, then ledger setup again",
		},
		{
			name:    "git's hooks folder a file",
			files:   map[string]string{".git/hooks": "notes\n"},
			want:    ".git/hooks is a file where init needs a folder, so it can't set the project up, and wrote nothing",
			wantFix: "move .git/hooks aside, then ledger setup again",
		},
		{
			name:    "git's hooks folder a link to nothing",
			links:   map[string]string{".git/hooks": "nowhere"},
			want:    ".git/hooks is a link to something that isn't there, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move .git/hooks, then ledger setup again",
		},
		{
			name:    "set up already, .ledger a file",
			files:   map[string]string{".ledger.toml": "format = 1\nowner = \"Lee\"\n", ".ledger": "notes\n"},
			want:    ".ledger is a file where init needs a folder, so it can't set the project up, and wrote nothing",
			wantFix: "move .ledger aside, then ledger setup again",
		},
		{
			name:    ".ledger.toml a link to nothing",
			links:   map[string]string{".ledger.toml": "nowhere.toml"},
			want:    ".ledger.toml is a link to something that isn't there, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move .ledger.toml, then ledger setup again",
		},
		{
			name:    ".ledger.toml a link to itself",
			links:   map[string]string{".ledger.toml": ".ledger.toml"},
			want:    ".ledger.toml at ROOT can't be read: too many levels of symbolic links, so Ledger can't read its settings",
			wantFix: "mend or move .ledger.toml, then ledger setup again",
		},
		{
			name:    ".ledger.toml a folder",
			dirs:    []string{".ledger.toml"},
			want:    ".ledger.toml at ROOT isn't a file, so Ledger can't read its settings",
			wantFix: "mend or move .ledger.toml, then ledger setup again",
		},
		{
			name:    "Claude's settings that aren't a file",
			files:   map[string]string{".claude/settings.json/x": ""},
			want:    ".claude/settings.json isn't a file, so init can't add Ledger's part to it, and wrote nothing",
			wantFix: "move .claude/settings.json aside, then ledger setup again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			for name, text := range tt.files {
				r.write(t, name, text)
			}
			for _, dir := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(r.root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			r.linking(t, tt.links)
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
			r.setsNoConfig(t)
		})
	}
}

// skipAsRoot skips a test of permissions, which root passes whatever they
// are.
func skipAsRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which reads and writes whatever the permissions say")
	}
}

// chmod sets the permissions of name, from r's root, to perm, returning
// what puts them back as they were; the test's end puts them back too, so
// TempDir can remove it.
func (r repo) chmod(t *testing.T, name string, perm fs.FileMode) func() {
	t.Helper()
	at := filepath.Join(r.root, name)
	info, err := os.Lstat(at)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(at, perm); err != nil {
		t.Fatal(err)
	}
	restore := func() { _ = os.Chmod(at, info.Mode().Perm()) }
	t.Cleanup(restore)
	return restore
}

func TestInitRefusesAPathItCantReadOrWriteIn(t *testing.T) {
	skipAsRoot(t)
	tests := []struct {
		name    string
		files   map[string]string
		at      string
		perm    fs.FileMode
		set     bool
		want    string
		wantFix string
	}{
		{
			name: "a file it can't read", files: map[string]string{"CLAUDE.md": "# Shop\n"}, at: "CLAUDE.md", perm: 0o000,
			want:    "CLAUDE.md can't be read, as its permissions stand, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move CLAUDE.md, then ledger setup again",
		},
		{
			name: "a folder it can't look in", files: map[string]string{".claude/settings.json": "{}"}, at: ".claude", perm: 0o000,
			want:    ".claude can't be read, as its permissions stand, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move .claude, then ledger setup again",
		},
		{
			name: "a folder it can't write in", files: map[string]string{".claude/settings.json": "{}"}, at: ".claude", perm: 0o555,
			want:    ".claude is a folder init can't write in, as its permissions stand, so it wrote nothing",
			wantFix: "mend the permissions of .claude, then ledger setup again",
		},
		{
			name: "git's hooks folder it can't look in", files: map[string]string{".git/hooks/README": "x\n"}, at: ".git/hooks", perm: 0o000,
			want:    ".git/hooks can't be read, as its permissions stand, so init can't set the project up, and wrote nothing",
			wantFix: "mend or move .git/hooks, then ledger setup again",
		},
		{
			name: "git's hooks folder it can't write in", files: map[string]string{".git/hooks/README": "x\n"}, at: ".git/hooks", perm: 0o500,
			want:    ".git/hooks is a folder init can't write in, as its permissions stand, so it wrote nothing",
			wantFix: "mend the permissions of .git/hooks, then ledger setup again",
		},
		{
			name: "set up already, the record's folder it can't write in", set: true,
			files: map[string]string{".ledger/record.jsonl": ""}, at: ".ledger", perm: 0o555,
			want:    ".ledger is a folder init can't write in, as its permissions stand, so it wrote nothing",
			wantFix: "mend the permissions of .ledger, then ledger setup again",
		},
		{
			name: "settings it can't read", files: map[string]string{".ledger.toml": "format = 1\nowner = \"Lee\"\n"}, at: ".ledger.toml", perm: 0o000,
			want:    ".ledger.toml at ROOT can't be read: permission denied, so Ledger can't read its settings",
			wantFix: "mend or move .ledger.toml, then ledger setup again",
		},
		{
			name: "the repository's root it can't write in", at: ".", perm: 0o555,
			want:    "ROOT is a folder init can't write in, as its permissions stand, so it wrote nothing",
			wantFix: "mend the permissions of ROOT, then ledger setup again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			if tt.set {
				r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
			}
			for name, text := range tt.files {
				r.write(t, name, text)
			}
			before := r.snapshot(t)
			restore := r.chmod(t, tt.at, tt.perm)

			_, err := r.init(t, "")

			want, wantFix := strings.ReplaceAll(tt.want, "ROOT", r.root), strings.ReplaceAll(tt.wantFix, "ROOT", r.root)
			if err == nil || err.Error() != want || fixOf(err) != wantFix {
				t.Errorf("Init() error = %v, fix %q; want %q, fix %q", err, fixOf(err), want, wantFix)
			}
			restore()
			if after := r.snapshot(t); !maps.Equal(after, before) {
				t.Errorf("Init() refused, but left %v", after)
			}
		})
	}
}

func TestInitRefusesOutsideAnyRepository(t *testing.T) {
	r := newRepo(t)
	r.git.Seed(locate, git.Result{Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, &gittest.ExitError{Code: 128})

	_, err := r.init(t, "")

	if want := "this project isn't set up for Ledger: the folder is in no git repository"; err == nil || err.Error() != want || fixOf(err) != "git init, then ledger setup" {
		t.Errorf("Init() error = %v, fix %q; want %q", err, fixOf(err), want)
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

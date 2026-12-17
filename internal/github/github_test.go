package github_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// The people of the project a world holds, by id, and the id of its
// service, GitHub checks, where it lists one.
const (
	lee          = "p4tq8n"
	githubChecks = "s4abcd"
)

// How git is asked for origin's URL, which branch origin's HEAD names, and
// to stage the workflow and its removal.
const (
	originRead     = "config --show-scope --get remote.origin.url"
	originURL      = "remote get-url origin"
	originHead     = "symbolic-ref --quiet --short refs/remotes/origin/HEAD"
	askOriginHead  = "ls-remote --symref origin HEAD"
	originMain     = "rev-parse --verify --quiet --end-of-options refs/remotes/origin/main^{commit}"
	stagedRead     = "diff --cached --name-only --no-renames -z -- :(top,literal).ledger :(top,literal)" + github.WorkflowPath
	stageWorkflow  = "add -- :(top,literal)" + github.WorkflowPath
	stageTakenFlow = "rm --cached --quiet --ignore-unmatch -- :(top,literal)" + github.WorkflowPath
)

// encrypted is the setting of a record kept encrypted.
const encrypted = "encrypt = true\n"

// thePeople is a world's people file, listing Lee alone, and no service.
const thePeople = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n]\n\ncontacts = [\n]\n\nservices = [\n]\n"

// serving is a world's people file listing GitHub checks, marked as
// mark gives it: "" for a service not removed.
func serving(mark string) string {
	return strings.Replace(thePeople, "services = [\n]", "services = [\n  { id = \""+githubChecks+"\", name = \"GitHub checks\""+mark+" },\n\n]", 1)
}

// world is a project of this Ledger's format in a folder of its own, its
// origin on GitHub as acme/shop, whose HEAD names main, with git faked.
type world struct {
	root string
	git  *gittest.Runner
}

func newWorld(t *testing.T, beside string) *world {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), fmt.Sprintf("format = %d\n%s", record.Format, beside))
	write(t, filepath.Join(root, ".ledger", "people.toml"), thePeople)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Stdout(originRead, "local\tgit@github.com:acme/shop.git\n").
		Stdout(originHead, "origin/main\n").
		Stdout(originMain, "0123456789abcdef0123456789abcdef01234567\n").
		Stdout(stageWorkflow, "").
		Stdout(stageTakenFlow, "").
		Stdout(stagedRead, github.WorkflowPath+"\x00").
		Index(map[string]string{})
	return &world{root: root, git: fake}
}

// listing writes the world's people file as people.
func (w *world) listing(t *testing.T, people string) *world {
	t.Helper()
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), people)
	return w
}

func (w *world) project(t *testing.T) project.Project {
	t.Helper()
	p, err := project.Open(t.Context(), git.Repo{Runner: w.git}, record.Format)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return p
}

// files are the world's files, each by its path from the root, with its
// text.
func (w *world) files(t *testing.T) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(w.root, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(at)
		rel, _ := filepath.Rel(w.root, at)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// workflow is the text of the world's workflow, and whether it has one.
func (w *world) workflow(t *testing.T) (string, bool) {
	t.Helper()
	text, ok := w.files(t)[github.WorkflowPath]
	return text, ok
}

// ran is each git command the world's git ran.
func (w *world) ran() []string {
	var out []string
	for _, c := range w.git.Ran() {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeGitHub is a fake of gh: signed in, unless signedOut says why not;
// setting and deleting secrets, unless setErr or deleteErr says why not;
// noting each call, and each secret's value.
type fakeGitHub struct {
	signedOut, setErr, deleteErr, listErr error
	calls                                 []string
	values                                map[string][]byte
}

func (f *fakeGitHub) ListSecrets(_ context.Context, repo string) error {
	f.calls = append(f.calls, "list secrets of "+repo)
	return f.listErr
}

func (f *fakeGitHub) SignedIn(context.Context) error {
	f.calls = append(f.calls, "signed in")
	return f.signedOut
}

func (f *fakeGitHub) SetSecret(_ context.Context, repo, name string, value []byte) error {
	f.calls = append(f.calls, "set "+name+" of "+repo)
	if f.setErr != nil {
		return f.setErr
	}
	if f.values == nil {
		f.values = make(map[string][]byte)
	}
	f.values[repo+" "+name] = value
	return nil
}

func (f *fakeGitHub) DeleteSecret(_ context.Context, repo, name string) error {
	f.calls = append(f.calls, "delete "+name+" of "+repo)
	return f.deleteErr
}

func TestTheWorkflowIsPinned(t *testing.T) {
	got := string(github.Workflow("1.4.1", "main"))

	golden := filepath.Join("testdata", "ledger.yml")
	if *update {
		write(t, golden, got)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("Workflow(1.4.1, main) =\n%s\nwant\n%s", got, want)
	}
}

func TestTheWorkflowNamesItsVersionOnceAndItsBranchQuoted(t *testing.T) {
	got := string(github.Workflow("2.0.0", "trunk"))

	if strings.Count(got, "2.0.0") != 1 || !strings.Contains(got, "  LEDGER_VERSION: v2.0.0\n") || !strings.Contains(got, "branches: [\"trunk\"]\n") {
		t.Errorf("Workflow(2.0.0, trunk) =\n%s\nwant v2.0.0 named once, as LEDGER_VERSION, and pushes to \"trunk\" checked", got)
	}
}

func TestRepin(t *testing.T) {
	ledgers := string(github.Workflow("1.4.1", "main"))
	tests := []struct {
		name        string
		text        string
		want        string
		wantChanged bool
	}{
		{"Ledger's, at another version", ledgers, strings.Replace(ledgers, "v1.4.1", "v1.5.0", 1), true},
		{"Ledger's, at this version", strings.Replace(ledgers, "v1.4.1", "v1.5.0", 1), strings.Replace(ledgers, "v1.4.1", "v1.5.0", 1), false},
		{"one Ledger didn't write", "name: Ours\nenv:\n  LEDGER_VERSION: v1.4.1\n", "name: Ours\nenv:\n  LEDGER_VERSION: v1.4.1\n", false},
		{"Ledger's, its version line gone", strings.Replace(ledgers, "  LEDGER_VERSION: v1.4.1\n", "", 1), strings.Replace(ledgers, "  LEDGER_VERSION: v1.4.1\n", "", 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := github.Repin([]byte(tt.text), "1.5.0")

			if string(got) != tt.want || changed != tt.wantChanged {
				t.Errorf("Repin(%q, 1.5.0) = %q, %v; want %q, %v", tt.text, got, changed, tt.want, tt.wantChanged)
			}
		})
	}
}

func TestRepoOf(t *testing.T) {
	tests := []struct {
		remote string
		want   string
		wantOK bool
	}{
		{"git@github.com:acme/shop.git", "acme/shop", true},
		{"git@github.com:acme/shop", "acme/shop", true},
		{"https://github.com/acme/shop.git", "acme/shop", true},
		{"https://github.com/acme/shop", "acme/shop", true},
		{"https://sam@github.com/acme/shop.git/", "acme/shop", true},
		{"ssh://git@github.com/acme/shop.git", "acme/shop", true},
		{"ssh://git@GitHub.com:22/acme/shop.git", "acme/shop", true},
		{"ssh://git@ssh.github.com:443/acme/shop.git", "acme/shop", true},
		{"http://github.com/acme/shop", "acme/shop", true},
		{"https://www.github.com/acme/shop.git", "acme/shop", true},
		{"git@github-work:acme/shop.git", "", false},
		{"git@gitlab.com:acme/shop.git", "", false},
		{"https://github.example.com/acme/shop.git", "", false},
		{"/srv/git/shop.git", "", false},
		{"file:///srv/git/shop.git", "", false},
		{"https://github.com/acme", "", false},
		{"https://github.com/acme/shop/tree/main", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.remote, func(t *testing.T) {
			got, ok := github.RepoOf(tt.remote)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("RepoOf(%q) = %q, %v; want %q, %v", tt.remote, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestReleased(t *testing.T) {
	tests := []struct {
		version string
		want    bool
	}{
		{"0.9.0", true},
		{"1.12.3", true},
		{"1.0.0-rc.1", true},
		{"dev", false},
		{"v0.9.0", false},
		{"0.9", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			if got := github.Released(tt.version); got != tt.want {
				t.Errorf("Released(%q) = %v, want %v", tt.version, got, tt.want)
			}
		})
	}
}

// sameFiles fails the test where the world's files differ from before.
func sameFiles(t *testing.T, w *world, before map[string]string, did string) {
	t.Helper()
	if after := w.files(t); !maps.Equal(after, before) {
		t.Errorf("%s changed the files: %v, want %v", did, slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before)))
	}
}

func TestRepinnerRewritesTheVersionOfLedgersWorkflowAndStagesIt(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, github.WorkflowPath), string(github.Workflow("0.9.0", "main")))

	rewrote, err := github.Repinner{Git: w.git, Version: "0.10.0"}.Repin(t.Context(), w.project(t))

	got, _ := w.workflow(t)
	if err != nil || !rewrote || got != string(github.Workflow("0.10.0", "main")) || !slices.Contains(w.ran(), stageWorkflow) {
		t.Errorf("Repin() at 0.10.0 = %v, %v, the workflow %q, ran %q; want it rewritten to v0.10.0, and staged", rewrote, err, got, w.ran())
	}
}

func TestRepinnerLeavesAProjectWithoutLedgersWorkflowAlone(t *testing.T) {
	w := newWorld(t, "")

	rewrote, err := github.Repinner{Git: w.git, Version: "0.10.0"}.Repin(t.Context(), w.project(t))

	if err != nil || rewrote {
		t.Errorf("Repin() with no workflow = %v, %v; want false, nil", rewrote, err)
	}
}

func TestRepinnerRefusesADevelopmentBuildWritingNothing(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, github.WorkflowPath), string(github.Workflow("0.9.0", "main")))
	before := w.files(t)

	rewrote, err := github.Repinner{Git: w.git, Version: "dev"}.Repin(t.Context(), w.project(t))

	if err == nil || rewrote || !strings.Contains(err.Error(), "development build") {
		t.Errorf("Repin() by a development build = %v, %v; want it refused, as a development build", rewrote, err)
	}
	sameFiles(t, w, before, "Repin() by a development build")
}

func TestErrorsFromGhPassThrough(t *testing.T) {
	cause := errors.New("gh is not signed in to GitHub")
	w := newWorld(t, encrypted)

	_, err := github.Enabler{Git: w.git, GitHub: &fakeGitHub{signedOut: cause}, Service: &adding{}, Version: "1.4.1"}.Enable(t.Context(), w.project(t), github.On{})

	if !errors.Is(err, cause) {
		t.Errorf("Enable() with gh signed out = %v, want gh's error kept", err)
	}
}

func TestKeylessIsAWorkflowLedgerWroteWithNoServiceListed(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(t *testing.T) *world
		want  bool
	}{
		{"no workflow", func(t *testing.T) *world { t.Helper(); return newWorld(t, "") }, false},
		{"Ledger's workflow, no service", func(t *testing.T) *world { t.Helper(); return newWorld(t, "").withWorkflow(t) }, true},
		{"Ledger's workflow, the service listed", servingWithWorkflow, false},
		{"Ledger's workflow, the service removed", func(t *testing.T) *world {
			t.Helper()
			return newWorld(t, encrypted).listing(t, serving(", removed = 2026-12-17")).withWorkflow(t)
		}, true},
		{"a workflow of someone else's at the path", func(t *testing.T) *world {
			t.Helper()
			w := newWorld(t, "")
			write(t, filepath.Join(w.root, github.WorkflowPath), "name: Ledger\n")
			return w
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := tt.setUp(t)

			if got, err := github.Keyless(w.project(t)); err != nil || got != tt.want {
				t.Errorf("Keyless() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

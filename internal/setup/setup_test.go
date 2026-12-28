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

	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
)

const (
	locate   = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	gitDirs  = "rev-parse --path-format=absolute --git-dir --git-common-dir"
	userName = "config --get user.name"
	// folderIgnored, filesIgnored and ignoredUnder are how git is asked
	// what of the record it ignores: the folder, the files named, and the
	// files under the folder it doesn't track.
	folderIgnored = "check-ignore --verbose --stdin -z --no-index"
	filesIgnored  = "check-ignore --verbose --stdin -z"
	ignoredUnder  = "ls-files --others --ignored --exclude-standard --full-name -z -- :(top,literal).ledger"
	remotes       = "remote"
	// headHolds and branchTips are how git is asked whether HEAD, or a
	// branch's tip, holds settings.
	headHolds  = "rev-parse --verify --quiet --end-of-options HEAD:.ledger.toml"
	branchTips = "for-each-ref --format=%(objectname) %(refname) %(symref) refs/heads refs/remotes"
)

// repo is a repository's main checkout in a folder of its own, its git
// faked: user.name Lee Overy, a git that runs config hooks, nothing in the
// repository's own config, and no branch holding settings. Git is asked
// nothing else of its hooks, so a question about core.hooksPath or the
// hooks folder fails init. A ledger is at binary, as found on the PATH, and
// self, this ledger, is it.
type repo struct {
	root   string
	git    *gittest.Runner
	binary string
	self   string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	binary := fakeLedger(t)
	return repo{root: root, git: gitFor(root), binary: binary, self: binary}
}

// gitFor is the fake git of a repository whose main checkout is at root,
// as repo says.
func gitFor(root string) *gittest.Runner {
	gitDir := filepath.Join(root, ".git")
	return gittest.New().
		Stdout(locate, root+"\n"+gitDir+"\n").
		Stdout(gitDirs, gitDir+"\n"+gitDir+"\n").
		Stdout(userName, "Lee Overy\n").
		Exit(personRead, 1).Exit(globalPersonRead, 1).Stdout(seat, "").
		Stdout(githookstest.Probe, "ledger-probe\n").
		Local(nil).
		Exit(folderIgnored, 1).Exit(filesIgnored, 1).Stdout(ignoredUnder, "").
		Exit(headHolds, 1).Stdout(branchTips, "")
}

// The new person init draws, and how git is asked for the machine's person,
// in git's order and in the global config alone, and to set it there.
const (
	newPerson        = "p4tq8n"
	personRead       = "config --show-scope --get ledger.person"
	globalPersonRead = "config --global --get ledger.person"
	seat             = "config --global --replace-all ledger.person " + newPerson
)

// fakeLedger is a ledger, executable, in a folder of its own.
func fakeLedger(t *testing.T) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "ledger")
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return at
}

// verify is how git is asked whether ref names a commit.
func verify(ref string) string {
	return "rev-parse --verify --quiet --end-of-options " + ref + "^{commit}"
}

// onABranchFromBeforeLedger has git hold a local main, the default
// branch, not checked out, whose commit holds .ledger.toml.
func (r repo) onABranchFromBeforeLedger() {
	const main = "1111111111111111111111111111111111111111"
	r.git.Stdout(branchTips, main+" refs/heads/main \n").Stdout("cat-file --batch-check", "2222222222222222222222222222222222222222 blob 20\n").
		Stdout(remotes, "").Stdout(verify("refs/heads/main"), main+"\n").Stdout("symbolic-ref --quiet HEAD", "refs/heads/old\n")
}

// entries are Ledger's entries for the hooks, as git's config holds them
// by key, each calling the ledger at binary.
func entries(binary string, hooks ...string) map[string]string {
	held := make(map[string]string)
	for _, hook := range hooks {
		held[githooks.Entry(hook)+".event"] = hook
		held[githooks.Entry(hook)+".command"] = githooks.Command(binary, hook)
	}
	return held
}

// config is what the repository's own git config holds of Ledger's
// entries.
func (r repo) config(t *testing.T) map[string]string {
	t.Helper()
	held, err := git.Repo{Runner: r.git}.LocalSettings(t.Context(), githooks.EntryPattern)
	if err != nil {
		t.Fatal(err)
	}
	return held
}

// setEntry is how init sets key to value in the repository's own config.
func setEntry(key, value string) string {
	return "config --local --replace-all " + key + " " + value
}

// wrote and kept are init's steps for Ledger's entry for the hook, written,
// or left as Ledger's own already.
func wrote(hook string) setup.Step {
	return setup.Step{Path: "git config " + githooks.Entry(hook), Action: setup.ActionWritten}
}

func kept(hook string) setup.Step {
	return setup.Step{Path: "git config " + githooks.Entry(hook), Action: setup.ActionSkipped, Detail: "Ledger's entry is already there"}
}

// allWritten are init's steps where it wrote each of Ledger's entries.
var allWritten = []setup.Step{wrote(githooks.PreCommit), wrote(githooks.PreMergeCommit), wrote(githooks.PrePush)}

func (r repo) init(t *testing.T, name string) (setup.Report, error) {
	t.Helper()
	in := setup.Initialiser{Git: r.git, Format: record.Format, Binary: r.binary, Self: r.self, NewPerson: func() record.Person { return newPerson }}
	return in.Init(t.Context(), name)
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
// record's folders there, and its Claude Code setup.
func (r repo) setUp(t *testing.T) {
	t.Helper()
	r.recordSetUp(t)
	r.claudeSetUp(t)
}

// recordSetUp makes the repository one set up for Ledger, owned by Lee, its
// record's folders there, with none of its Claude Code setup, as where the
// record was copied across without running init.
func (r repo) recordSetUp(t *testing.T) {
	t.Helper()
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
	for _, dir := range []string{".ledger/sessions", ".ledger/research"} {
		if err := os.MkdirAll(filepath.Join(r.root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// claudeSetUp writes Ledger's Claude Code setup, as init does: its hooks
// in .claude/settings.json, and its section in CLAUDE.md.
func (r repo) claudeSetUp(t *testing.T) {
	t.Helper()
	settings, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	r.write(t, claudehooks.SettingsFile, string(settings))
	r.write(t, claudesetup.File, claudesetup.Section)
}

// claudeThere are the steps of init in a repository whose Claude Code
// setup is all there.
var claudeThere = []setup.Step{
	{Path: ".claude/settings.json", Action: setup.ActionSkipped, Detail: "Ledger's hooks are already there"},
	{Path: "CLAUDE.md", Action: setup.ActionSkipped, Detail: "its section on the design record is already there"},
}

// gitHook puts an executable hook of the name in .git/hooks.
func (r repo) gitHook(t *testing.T, name, script string) {
	t.Helper()
	r.write(t, ".git/hooks/"+name, script)
	if err := os.Chmod(filepath.Join(r.root, ".git", "hooks", name), 0o755); err != nil {
		t.Fatal(err)
	}
}

// setsNoConfig fails the test where init set anything in git's config.
func (r repo) setsNoConfig(t *testing.T) {
	t.Helper()
	for _, c := range r.ran() {
		if strings.HasPrefix(c, "config") && !strings.Contains(c, "--get") {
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

// readIfThere is the file at name, from the root, and whether it is there.
func (r repo) readIfThere(t *testing.T, name string) (string, bool) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(r.root, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(text), true
}

// ran are the git commands run, by their arguments.
func (r repo) ran() []string {
	var out []string
	for _, c := range r.git.Ran() {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

// snapshot is every file and folder under the root but those of .git
// outside .git/hooks, each with its mode and text.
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
		Person: record.Named[record.Person]{ID: newPerson, Name: "Lee"},
		Seated: true,
		Steps: append([]setup.Step{
			created(".ledger.toml"),
			created(".ledger/record.jsonl"),
			created(".ledger/people.toml"),
			created(".ledger/.gitattributes"),
			created(".ledger/sessions/"),
			created(".ledger/research/"),
			created(".ledger/product.md"),
			created(".ledger/now.md"),
			created(".ledger/glossary.md"),
			created(".claude/settings.json"),
			created("CLAUDE.md"),
		}, allWritten...),
	}
	if !reflect.DeepEqual(got, want) || !got.Hooks.On() {
		t.Errorf("Init() = %+v\nwant %+v, and the hooks on", got, want)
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
		{".ledger.toml", "format = 10\n"},
		{".ledger/record.jsonl", ""},
		{".ledger/people.toml", "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n\n]\n\ncontacts = [\n]\n\nservices = [\n]\n"},
		{".ledger/.gitattributes", "record.jsonl merge=union\nsessions/** merge=union\npeople.toml merge=union\n"},
		{".ledger/product.md", "# Product\n"},
		{".ledger/now.md", "# Now\n"},
		{".ledger/glossary.md", "# Glossary\n"},
		{"CLAUDE.md", "## The design record\n\nThe design record is kept with Ledger, in `.ledger/`.\n\n" +
			"- `ledger agent` prints how to keep it. The session-start hook prints where the record stands at each start and after each compaction, and sends Claude to `ledger agent` for the rest.\n" +
			"- Only `ledger add` writes the record. Never edit `.ledger/record.jsonl`.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			if got := r.read(t, tt.file); got != tt.want {
				t.Errorf("%s = %q, want %q", tt.file, got, tt.want)
			}
		})
	}
}

func TestInitWritesNowMdInPlaceOfPlanMd(t *testing.T) {
	r := newRepo(t)
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(r.root, ".ledger", "plan.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger/plan.md: %v; want no such file", err)
	}
}

func TestInitMakesTheRecordsFoldersEmpty(t *testing.T) {
	r := newRepo(t)
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, dir := range []string{"sessions", "research"} {
		if entries, err := os.ReadDir(filepath.Join(r.root, ".ledger", dir)); err != nil || len(entries) != 0 {
			t.Errorf(".ledger/%s = %v, %v; want an empty folder", dir, entries, err)
		}
	}
}

func TestInitWritesLedgersEntriesInTheRepositorysOwnGitConfig(t *testing.T) {
	r := newRepo(t)

	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if got, want := r.config(t), entries(r.binary, githooks.Names()...); !maps.Equal(got, want) {
		t.Errorf("git's config after init = %q\nwant %q", got, want)
	}
	var sets []string
	for _, c := range r.ran() {
		if strings.HasPrefix(c, "config --local") && !strings.Contains(c, "--get") {
			sets = append(sets, c)
		}
	}
	var want []string
	for _, hook := range githooks.Names() {
		want = append(want, setEntry(githooks.Entry(hook)+".command", githooks.Command(r.binary, hook)), setEntry(githooks.Entry(hook)+".event", hook))
	}
	if !slices.Equal(sets, want) {
		t.Errorf("Init() set %q\nwant %q, each in the repository's own config, each command before its event", sets, want)
	}
}

func TestInitLeavesHookFilesAndCoreHooksPathAlone(t *testing.T) {
	r := newRepo(t)
	r.gitHook(t, "pre-push", "#!/bin/sh\nmake lint\n")
	r.gitHook(t, "pre-commit.sample", "#!/bin/sh\n")
	before := r.snapshot(t)

	got, err := r.init(t, "")

	if err != nil || !got.Hooks.On() {
		t.Fatalf("Init() = %+v, %v; want the hooks on", got, err)
	}
	after := r.snapshot(t)
	for name := range after {
		if strings.HasPrefix(name, ".git") && after[name] != before[name] {
			t.Errorf("Init() changed %s, want every hook file left as it was", name)
		}
	}
	for _, c := range r.ran() {
		if strings.Contains(c, "hooksPath") || strings.Contains(c, "--git-path hooks") {
			t.Errorf("Init() ran %q, want git's hooks folder and core.hooksPath unasked", c)
		}
	}
}

// lockedConfig is what git says where it can't write its config.
var lockedConfig = git.Result{Stderr: []byte("error: could not lock config file .git/config: File exists\n")}

func TestInitWritesTheEntriesAfterTheFiles(t *testing.T) {
	r := newRepo(t)
	key := githooks.Entry(githooks.PreCommit) + ".command"
	r.git.Seed(setEntry(key, githooks.Command(r.binary, githooks.PreCommit)), lockedConfig, &gittest.ExitError{Code: 255})

	_, err := r.init(t, "")

	const start = "the record is set up, but Ledger's git hooks aren't: write git config hook.ledger-pre-commit.command: "
	if err == nil || !strings.HasPrefix(err.Error(), start) || fixOf(err) != "run ledger init again" {
		t.Errorf("Init() error = %v, fix %q; want it to start %q, fix %q", err, fixOf(err), start, "run ledger init again")
	}
	for _, name := range []string{".ledger.toml", ".ledger/record.jsonl", ".claude/settings.json", "CLAUDE.md"} {
		if _, there := r.readIfThere(t, name); !there {
			t.Errorf("Init() failed writing git's config, and %s isn't there; want every file written first", name)
		}
	}
}

// A write cut off between an entry's command and its event leaves the
// command alone, which git ignores: an event alone would stop every commit,
// and the next init with it.
func TestInitCutOffBetweenAnEntrysCommandAndItsEventLeavesOneTheNextInitWrites(t *testing.T) {
	r := newRepo(t)
	key := githooks.Entry(githooks.PreCommit)
	r.git.Seed(setEntry(key+".event", githooks.PreCommit), lockedConfig, &gittest.ExitError{Code: 255})
	if _, err := r.init(t, ""); err == nil {
		t.Fatal("Init() error = nil, want the failed write of hook.ledger-pre-commit.event")
	}
	held := r.config(t)
	if want := map[string]string{key + ".command": githooks.Command(r.binary, githooks.PreCommit)}; !maps.Equal(held, want) {
		t.Fatalf("git's config after the cut-off write = %q, want the command alone, %q", held, want)
	}
	r.git = gitFor(r.root).Local(held)

	got, err := r.init(t, "")

	want := append([]setup.Step{wrote(githooks.PreCommit), wrote(githooks.PreMergeCommit), wrote(githooks.PrePush)}, claudeThere...)
	if err != nil || !reflect.DeepEqual(got.Steps, want) || !got.Hooks.On() {
		t.Errorf("Init() again = %+v, %v; want %+v, and the hooks on", got.Steps, err, want)
	}
	if config := r.config(t); !maps.Equal(config, entries(r.binary, githooks.Names()...)) {
		t.Errorf("git's config after init again = %q, want Ledger's three entries", config)
	}
}

func TestInitRefusesOnAGitThatRunsNoConfigHooks(t *testing.T) {
	const (
		want    = "the git on the PATH runs no config hooks, so it wouldn't run Ledger's git hooks, and init wrote nothing"
		wantFix = "upgrade git, then run ledger init"
	)
	gits := []struct {
		name  string
		probe func(*gittest.Runner)
	}{
		{"a git without git hook", func(fake *gittest.Runner) { fake.Exit(githookstest.Probe, 1) }},
		{"a git whose hook takes no list", func(fake *gittest.Runner) { fake.Exit(githookstest.Probe, 129) }},
		{"a git listing no config hook", func(fake *gittest.Runner) { fake.Stdout(githookstest.Probe, "") }},
	}
	for _, g := range gits {
		for _, setUp := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, set up %v", g.name, setUp), func(t *testing.T) {
				r := newRepo(t)
				if setUp {
					r.recordSetUp(t)
				}
				g.probe(r.git)
				before := r.snapshot(t)

				_, err := r.init(t, "")

				if err == nil || err.Error() != want || fixOf(err) != wantFix {
					t.Errorf("Init() error = %v, fix %q; want %q, fix %q", err, fixOf(err), want, wantFix)
				}
				if after := r.snapshot(t); !maps.Equal(after, before) {
					t.Errorf("Init() refused, but wrote %v", after)
				}
				r.setsNoConfig(t)
			})
		}
	}
}

func TestInitWritesEachEntryThatIsntAsLedgerWritesItNow(t *testing.T) {
	other := "/usr/local/Cellar/ledger/0.1.0/bin/ledger"
	key := githooks.Entry(githooks.PreCommit)
	tests := []struct {
		name  string
		entry func(t *testing.T, r repo) map[string]string // Ledger's pre-commit entry before init
		want  setup.Step
	}{
		{"missing", func(*testing.T, repo) map[string]string { return nil }, wrote(githooks.PreCommit)},
		{"Ledger's, calling this ledger", func(_ *testing.T, r repo) map[string]string { return entries(r.binary, githooks.PreCommit) }, kept(githooks.PreCommit)},
		{"Ledger's, calling another ledger that is there", func(t *testing.T, r repo) map[string]string {
			t.Helper()
			return entries(fakeLedgerIn(t, r.root, "other"), githooks.PreCommit)
		}, wrote(githooks.PreCommit)},
		{"Ledger's, calling a ledger that's gone", func(*testing.T, repo) map[string]string { return entries(other, githooks.PreCommit) }, wrote(githooks.PreCommit)},
		{"another command under Ledger's name", func(*testing.T, repo) map[string]string {
			return map[string]string{key + ".event": "pre-commit", key + ".command": "make lint"}
		}, wrote(githooks.PreCommit)},
		{"Ledger's command on another event", func(_ *testing.T, r repo) map[string]string {
			return map[string]string{key + ".event": "pre-push", key + ".command": githooks.Command(r.binary, githooks.PreCommit)}
		}, wrote(githooks.PreCommit)},
		{"a command without an event", func(_ *testing.T, r repo) map[string]string {
			return map[string]string{key + ".command": githooks.Command(r.binary, githooks.PreCommit)}
		}, wrote(githooks.PreCommit)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.setUp(t)
			held := entries(r.binary, githooks.PreMergeCommit, githooks.PrePush)
			maps.Copy(held, tt.entry(t, r))
			r.git.Local(held)

			got, err := r.init(t, "")

			want := append([]setup.Step{tt.want, kept(githooks.PreMergeCommit), kept(githooks.PrePush)}, claudeThere...)
			if err != nil || !reflect.DeepEqual(got.Steps, want) || !got.Hooks.On() {
				t.Errorf("Init() = %+v, %v, hooks %q; want %+v, and the hooks on", got.Steps, err, got.Hooks.Reports(), want)
			}
			if config := r.config(t); !maps.Equal(config, entries(r.binary, githooks.Names()...)) {
				t.Errorf("git's config after init = %q, want Ledger's three entries, calling %s", config, r.binary)
			}
		})
	}
}

func TestInitLeavesADisabledEntryDisabledAndSaysSo(t *testing.T) {
	r := newRepo(t)
	r.setUp(t)
	held := entries(r.binary, githooks.Names()...)
	held[githooks.Entry(githooks.PreCommit)+".enabled"] = "false"
	r.git.Local(held)

	got, err := r.init(t, "")

	want := append([]setup.Step{kept(githooks.PreCommit), kept(githooks.PreMergeCommit), kept(githooks.PrePush)}, claudeThere...)
	if err != nil || !reflect.DeepEqual(got.Steps, want) {
		t.Errorf("Init() = %+v, %v; want %+v", got.Steps, err, want)
	}
	if config := r.config(t); !maps.Equal(config, held) {
		t.Errorf("git's config after init = %q, want it as it was, %q", config, held)
	}
	const report = "report: git hooks are off, so nothing checks the record before a commit: hook.ledger-pre-commit.enabled is false; " +
		"unset it with git config --unset hook.ledger-pre-commit.enabled"
	if lines := got.Hooks.InitLines(); !slices.Equal(lines, []string{report}) {
		t.Errorf("Init() says %q, want %q", lines, report)
	}
}

func TestInitWritesLedgersEntriesOnlyWhereTheLedgerOnThePathIsThisOne(t *testing.T) {
	const (
		none  = "ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing"
		noFix = "put ledger on the PATH, then ledger init"
		other = "the ledger first on the PATH is OTHER, not this one, SELF, so the git hooks init writes would run another, and it wrote nothing"
		oFix  = "run ledger init as the ledger on the PATH, or put this one first on it"
	)
	tests := []struct {
		name    string
		onPath  string // the ledger on the PATH: "" for none, "other" for another, "link" for a link to this one
		setUp   bool   // .ledger.toml there, with each of Ledger's entries
		lost    bool   // pre-commit's, of those, calling a ledger that's gone
		want    string
		wantFix string
	}{
		{name: "none on the PATH", want: none, wantFix: noFix},
		{name: "another first on the PATH", onPath: "other", want: other, wantFix: oFix},
		{name: "none on the PATH, and an entry of Ledger's calling one that's gone", setUp: true, lost: true, want: none, wantFix: noFix},
		{name: "a link on the PATH to this one", onPath: "link"},
		{name: "none on the PATH, and Ledger's entries there, calling one that is", setUp: true},
		{name: "another first on the PATH, and Ledger's entries there, calling this one", onPath: "other", setUp: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			if tt.setUp {
				r.setUp(t)
				held := entries(r.binary, githooks.Names()...)
				if tt.lost {
					maps.Copy(held, entries("/nowhere/ledger", githooks.PreCommit))
				}
				r.git.Local(held)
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
			r.setsNoConfig(t)
		})
	}
}

// fakeLedgerIn is a ledger, executable, in the folder name under root.
func fakeLedgerIn(t *testing.T, root, name string) string {
	t.Helper()
	at := filepath.Join(root, name, "ledger")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("#!/bin/sh\n"), 0o755); err != nil {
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

	for _, dir := range []string{".ledger", ".ledger/sessions", ".ledger/research", ".claude"} {
		if info, err := os.Stat(filepath.Join(r.root, dir)); err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("%s: %v, %v; want it 0755", dir, info, err)
		}
	}
}

func TestInitTakesTheNameGivenOverGits(t *testing.T) {
	r := newRepo(t)

	got, err := r.init(t, "Dalia")

	if err != nil || got.Person.Name != "Dalia" || !strings.Contains(r.read(t, ".ledger/people.toml"), `name = "Dalia"`) {
		t.Errorf("Init(Dalia) = %+v, %v, people %q; want Dalia the first person", got, err, r.read(t, ".ledger/people.toml"))
	}
	if slices.Contains(r.ran(), userName) {
		t.Errorf("Init(Dalia) ran %q, want user.name left unread", r.ran())
	}
}

func TestInitMakesTheMachinesPersonTheFirst(t *testing.T) {
	r := newRepo(t)
	r.git.Stdout(personRead, "global\tp7dxw2\n").Stdout(globalPersonRead, "p7dxw2\n")

	got, err := r.init(t, "")

	if err != nil || got.Person.ID != "p7dxw2" || got.Seated || !strings.Contains(r.read(t, ".ledger/people.toml"), `id = "p7dxw2"`) {
		t.Errorf("Init() = %+v, %v, people %q; want the machine's person, p7dxw2, first, and the global config left as it was", got.Person, err, r.read(t, ".ledger/people.toml"))
	}
	if slices.Contains(r.ran(), "config --global --replace-all ledger.person p7dxw2") {
		t.Errorf("Init() ran %q, want ledger.person never changed once set", r.ran())
	}
}

func TestInitSetsTheGlobalPersonWhereItIsNone(t *testing.T) {
	r := newRepo(t)

	got, err := r.init(t, "")

	if err != nil || !got.Seated || !slices.Contains(r.ran(), seat) {
		t.Errorf("Init() = seated %v, %v, ran %q; want %q", got.Seated, err, r.ran(), seat)
	}
}

func TestInitRefusesALedgerPersonThatIsntAnID(t *testing.T) {
	r := newRepo(t)
	r.git.Stdout(personRead, "global\tLee\n")

	_, err := r.init(t, "")

	want := "git's config holds ledger.person = Lee, which isn't a person's id, such as p4tq8n"
	fix := "take it out with git config --global --unset ledger.person, then run the command again"
	if err == nil || err.Error() != want || fixOf(err) != fix {
		t.Errorf("Init() error = %v, fix %q; want %q, fix %q", err, fixOf(err), want, fix)
	}
	r.setsNoConfig(t)
}

func TestInitRefusesANameShapedAsAnID(t *testing.T) {
	for _, name := range []string{"p4tq8n", "c7hw2d"} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)

			_, err := r.init(t, name)

			if want := name + " is shaped as "; err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("Init(%s) error = %v, want it refused, starting %q", name, err, want)
			}
			r.setsNoConfig(t)
		})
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
	if steps := got.Steps[9:11]; !reflect.DeepEqual(steps, want) {
		t.Errorf("Init() steps after the record's = %+v\nwant %+v", steps, want)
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

func TestInitAddsItsSectionToTheCLAUDEmdTheProjectKeeps(t *testing.T) {
	const section = "## The design record\n"
	tests := []struct {
		name    string
		there   map[string]string // files before init
		written string            // the file given Ledger's section
		action  setup.Action
		other   string // the other CLAUDE.md, left as it was, or never made
	}{
		{
			name:    "neither",
			written: "CLAUDE.md",
			action:  setup.ActionCreated,
			other:   ".claude/CLAUDE.md",
		},
		{
			name:    "only .claude/CLAUDE.md",
			there:   map[string]string{".claude/CLAUDE.md": "# Shop\n"},
			written: ".claude/CLAUDE.md",
			action:  setup.ActionAppended,
			other:   "CLAUDE.md",
		},
		{
			name:    "both",
			there:   map[string]string{"CLAUDE.md": "# Shop\n", ".claude/CLAUDE.md": "# Local\n"},
			written: "CLAUDE.md",
			action:  setup.ActionAppended,
			other:   ".claude/CLAUDE.md",
		},
		{
			name:    "both, the section in .claude/CLAUDE.md",
			there:   map[string]string{"CLAUDE.md": "# Shop\n", ".claude/CLAUDE.md": "# Local\n\n## The design record\n"},
			written: ".claude/CLAUDE.md",
			action:  setup.ActionSkipped,
			other:   "CLAUDE.md",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			for name, text := range tt.there {
				r.write(t, name, text)
			}

			got, err := r.init(t, "")

			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}
			if claude := got.Steps[10]; claude.Path != tt.written || claude.Action != tt.action {
				t.Errorf("Init() CLAUDE.md's step = %+v, want %s %v", claude, tt.written, tt.action)
			}
			if text := r.read(t, tt.written); !strings.HasPrefix(text, tt.there[tt.written]) || !strings.Contains(text, section) {
				t.Errorf("%s = %q, want Ledger's section after what was there", tt.written, text)
			}
			if text, there := r.readIfThere(t, tt.other); text != tt.there[tt.other] || there != (tt.there[tt.other] != "") {
				t.Errorf("%s = %q, there %v; want it as it was", tt.other, text, there)
			}
		})
	}
}

func TestInitAgainFindsItsSectionInDotClaudeCLAUDEmd(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".claude/CLAUDE.md", "# Shop\n")
	if _, err := r.init(t, ""); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if err := os.RemoveAll(filepath.Join(r.root, ".ledger")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(r.root, ".ledger.toml")); err != nil {
		t.Fatal(err)
	}
	claude := r.read(t, ".claude/CLAUDE.md")

	got, err := r.init(t, "")

	want := setup.Step{Path: ".claude/CLAUDE.md", Action: setup.ActionSkipped, Detail: "its section on the design record is already there"}
	if err != nil || !slices.Contains(got.Steps, want) {
		t.Errorf("Init() again = %+v, %v; want a step %+v", got.Steps, err, want)
	}
	if _, there := r.readIfThere(t, "CLAUDE.md"); there || r.read(t, ".claude/CLAUDE.md") != claude {
		t.Errorf("Init() again changed .claude/CLAUDE.md or made CLAUDE.md, want neither")
	}
}

func TestInitWritesNoSectionOrEntriesTwice(t *testing.T) {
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
	claude, settings, config := r.read(t, "CLAUDE.md"), r.read(t, ".claude/settings.json"), r.config(t)
	ran := len(r.ran())

	got, err := r.init(t, "")

	if err != nil || !got.Hooks.On() {
		t.Fatalf("Init() again = %+v, %v; want the hooks on", got, err)
	}
	want := []setup.Step{
		{Path: ".claude/settings.json", Action: setup.ActionSkipped, Detail: "Ledger's hooks are already there"},
		{Path: "CLAUDE.md", Action: setup.ActionSkipped, Detail: "its section on the design record is already there"},
		kept(githooks.PreCommit), kept(githooks.PreMergeCommit), kept(githooks.PrePush),
	}
	if !reflect.DeepEqual(got.Steps[9:], want) {
		t.Errorf("Init() again = %+v\nwant it to end %+v", got.Steps, want)
	}
	if r.read(t, "CLAUDE.md") != claude || r.read(t, ".claude/settings.json") != settings || !maps.Equal(r.config(t), config) {
		t.Errorf("Init() again changed CLAUDE.md, the settings or git's config, want each as it was")
	}
	for _, c := range r.ran()[ran:] {
		if strings.HasPrefix(c, "config --local --replace-all") {
			t.Errorf("Init() again ran %q, want git's config left alone", c)
		}
	}
}

func TestInitInAFreshCloneWritesLedgersEntriesAndTheFoldersGitDroppedAndNothingElse(t *testing.T) {
	r := newRepo(t)
	r.write(t, ".ledger.toml", "format = 1\nowner = \"Lee\"\n")
	r.write(t, ".ledger/record.jsonl", "")
	r.write(t, ".ledger/sessions/2026-12-01.md", "# 1 Dec 2026\n")
	r.claudeSetUp(t)
	r.git.Local(entries(r.binary, githooks.PreCommit))
	before := r.snapshot(t)

	got, err := r.init(t, "")

	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	want := setup.Report{
		AlreadySetUp: true,
		Steps: append([]setup.Step{
			{Path: ".ledger/research/", Action: setup.ActionCreated},
			kept(githooks.PreCommit),
			wrote(githooks.PreMergeCommit),
			wrote(githooks.PrePush),
		}, claudeThere...),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Init() = %+v\nwant %+v", got, want)
	}
	after := r.snapshot(t)
	delete(after, filepath.FromSlash(".ledger/research"))
	if !maps.Equal(after, before) {
		t.Errorf("Init() wrote %v, want only the research folder, empty", after)
	}
	if entries, err := os.ReadDir(filepath.Join(r.root, ".ledger", "research")); err != nil || len(entries) != 0 {
		t.Errorf(".ledger/research holds %v, %v; want it made, and empty", entries, err)
	}
	if config := r.config(t); !maps.Equal(config, entries(r.binary, githooks.Names()...)) {
		t.Errorf("git's config after init = %q, want Ledger's three entries", config)
	}
}

func TestInitInARepositoryAlreadySetUpWritesTheEntriesBeforeTheClaudeCodeFiles(t *testing.T) {
	r := newRepo(t)
	r.recordSetUp(t)
	key := githooks.Entry(githooks.PrePush) + ".command"
	r.git.Seed(setEntry(key, githooks.Command(r.binary, githooks.PrePush)), lockedConfig, &gittest.ExitError{Code: 255})

	_, err := r.init(t, "")

	if err == nil || !strings.HasPrefix(err.Error(), "write git config "+key+": ") {
		t.Errorf("Init() error = %v, want the failed write to git's config", err)
	}
	for _, name := range []string{".claude/settings.json", "CLAUDE.md"} {
		if _, there := r.readIfThere(t, name); there {
			t.Errorf("Init() failed writing git's config, but wrote %s; want the Claude Code files left for the next init", name)
		}
	}
}

func TestInitInARepositoryAlreadySetUpAddsWhatIsMissingOfItsClaudeCodeSetup(t *testing.T) {
	hooks, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	const otherHook = `{"type": "command", "command": "gofmt -w"}`
	settingsBeside := `{"model": "opus", "hooks": {"PostToolUse": [{"matcher": "Write", "hooks": [` + otherHook + `]}]}}`
	tests := []struct {
		name  string
		files map[string]string // the Claude Code setup before init
		want  setup.Step        // what init did with the file it names
		holds []string          // what that file holds once init is done
	}{
		{
			name:  "no settings",
			files: map[string]string{"CLAUDE.md": claudesetup.Section},
			want:  setup.Step{Path: ".claude/settings.json", Action: setup.ActionCreated},
			holds: []string{string(hooks)},
		},
		{
			name:  "settings without Ledger's hooks",
			files: map[string]string{".claude/settings.json": settingsBeside, "CLAUDE.md": claudesetup.Section},
			want:  setup.Step{Path: ".claude/settings.json", Action: setup.ActionMerged, Detail: "added Ledger's SessionStart and PreToolUse hooks"},
			holds: []string{`"model": "opus"`, `"command": "gofmt -w"`, `"command": "ledger hook session-start"`, `"command": "ledger hook guard"`},
		},
		{
			name:  "settings holding Ledger's hooks",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": claudesetup.Section},
			want:  setup.Step{Path: ".claude/settings.json", Action: setup.ActionSkipped, Detail: "Ledger's hooks are already there"},
			holds: []string{string(hooks)},
		},
		{
			name:  "settings that won't parse",
			files: map[string]string{".claude/settings.json": `{"model": "opus"`, "CLAUDE.md": claudesetup.Section},
			want: setup.Step{Path: ".claude/settings.json", Action: setup.ActionSkipped, Detail: "Ledger's hooks can't be added: " +
				".claude/settings.json: not JSON: it ends before the object does; mend .claude/settings.json, then ledger init"},
			holds: []string{`{"model": "opus"`},
		},
		{
			name:  "no CLAUDE.md",
			files: map[string]string{".claude/settings.json": string(hooks)},
			want:  setup.Step{Path: "CLAUDE.md", Action: setup.ActionCreated},
			holds: []string{claudesetup.Section},
		},
		{
			name:  "a CLAUDE.md without the section",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": "# Shop\n"},
			want:  setup.Step{Path: "CLAUDE.md", Action: setup.ActionAppended, Detail: "Ledger's section on the design record"},
			holds: []string{"# Shop\n\n" + claudesetup.Section},
		},
		{
			name:  "only .claude/CLAUDE.md, without the section",
			files: map[string]string{".claude/settings.json": string(hooks), ".claude/CLAUDE.md": "# Shop\n"},
			want:  setup.Step{Path: ".claude/CLAUDE.md", Action: setup.ActionAppended, Detail: "Ledger's section on the design record"},
			holds: []string{"# Shop\n\n" + claudesetup.Section},
		},
		{
			name:  "the section in .claude/CLAUDE.md only",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": "# Shop\n", ".claude/CLAUDE.md": claudesetup.Section},
			want:  setup.Step{Path: ".claude/CLAUDE.md", Action: setup.ActionSkipped, Detail: "its section on the design record is already there"},
			holds: []string{claudesetup.Section},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.recordSetUp(t)
			for name, text := range tt.files {
				r.write(t, name, text)
			}

			got, err := r.init(t, "")

			if err != nil || !slices.Contains(got.Steps, tt.want) {
				t.Errorf("Init() = %+v, %v; want a step %+v", got.Steps, err, tt.want)
			}
			for _, part := range tt.holds {
				if text := r.read(t, tt.want.Path); !strings.Contains(text, part) {
					t.Errorf("%s = %q, want it to hold %q", tt.want.Path, text, part)
				}
			}
			if !got.Hooks.On() {
				t.Errorf("Init() hooks = %q, want Ledger's git hooks written and on", strings.Join(got.Hooks.Reports(), "\n"))
			}
		})
	}
}

func TestInitInARepositoryAlreadySetUpLeavesWhatIsntAFileAndWritesTheRest(t *testing.T) {
	tests := []struct {
		name string
		dir  string // the path that is a folder, not a file
		want setup.Step
	}{
		{
			name: "settings",
			dir:  ".claude/settings.json",
			want: setup.Step{Path: ".claude/settings.json", Action: setup.ActionSkipped,
				Detail: "it isn't a file, so Ledger's part can't be added to it; move .claude/settings.json aside, then ledger init"},
		},
		{
			name: "CLAUDE.md",
			dir:  "CLAUDE.md",
			want: setup.Step{Path: "CLAUDE.md", Action: setup.ActionSkipped,
				Detail: "it isn't a file, so Ledger's part can't be added to it; move CLAUDE.md aside, then ledger init"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.recordSetUp(t)
			if err := os.MkdirAll(filepath.Join(r.root, tt.dir), 0o755); err != nil {
				t.Fatal(err)
			}

			got, err := r.init(t, "")

			if err != nil || !slices.Contains(got.Steps, tt.want) || !got.Hooks.On() {
				t.Errorf("Init() = %+v, %v, hooks on %v; want a step %+v, and git's hooks written", got.Steps, err, got.Hooks.On(), tt.want)
			}
			if entries, err := os.ReadDir(filepath.Join(r.root, tt.dir)); err != nil || len(entries) != 0 {
				t.Errorf("%s holds %v, %v; want the folder left as it was", tt.dir, entries, err)
			}
		})
	}
}

func TestInitInARepositoryAlreadySetUpLeavesWhatItCantReadAndWritesTheRest(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // files before init
		links map[string]string // links before init, each to a target that isn't there
		path  string            // the Claude Code file init can't read, from the root
		left  string            // what init must leave as it was, from the root
		cause string            // the end of why it can't be read
	}{
		{
			name:  "CLAUDE.md as a link that leads nowhere",
			files: map[string]string{".claude/settings.json": "{}"},
			links: map[string]string{"CLAUDE.md": "AGENTS.md"},
			path:  "CLAUDE.md",
			left:  "CLAUDE.md",
			cause: "AGENTS.md: no such file or directory",
		},
		{
			name:  "settings as a link that leads nowhere",
			files: map[string]string{"CLAUDE.md": "# Shop\n"},
			links: map[string]string{".claude/settings.json": "gone.json"},
			path:  ".claude/settings.json",
			left:  ".claude/settings.json",
			cause: "gone.json: no such file or directory",
		},
		{
			name:  ".claude a file",
			files: map[string]string{".claude": ""},
			path:  ".claude/settings.json",
			left:  ".claude",
			cause: ".claude/settings.json: not a directory",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t)
			r.recordSetUp(t)
			for name, text := range tt.files {
				r.write(t, name, text)
			}
			for name, target := range tt.links {
				linkTo(t, target, filepath.Join(r.root, filepath.FromSlash(name)))
			}
			before := lstatOf(t, filepath.Join(r.root, tt.left))

			got, err := r.init(t, "")

			wantLeft(t, got, err, tt.path, tt.cause)
			if after := lstatOf(t, filepath.Join(r.root, tt.left)); after != before {
				t.Errorf("%s = %s, want it left as it was, %s", tt.left, after, before)
			}
		})
	}
}

func TestInitInARepositoryAlreadySetUpLeavesSettingsWithoutReadPermissionAndWritesTheRest(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a file whatever its permissions")
	}
	r := newRepo(t)
	r.recordSetUp(t)
	r.write(t, ".claude/settings.json", "{}")
	at := filepath.Join(r.root, ".claude", "settings.json")
	if err := os.Chmod(at, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(at, 0o644) }) // so TempDir can remove it
	before := lstatOf(t, at)

	got, err := r.init(t, "")

	wantLeft(t, got, err, ".claude/settings.json", ".claude/settings.json: permission denied")
	if after := lstatOf(t, at); after != before {
		t.Errorf(".claude/settings.json = %s, want it left as it was, %s", after, before)
	}
}

// wantLeft fails the test unless init, which gave got and err, wrote git's
// hooks and skipped the file at path, from the root, as one it can't read
// for a reason ending cause, saying to mend it.
func wantLeft(t *testing.T, got setup.Report, err error, path, cause string) {
	t.Helper()
	if err != nil || !got.Hooks.On() {
		t.Fatalf("Init() = %+v, %v, hooks on %v; want git's hooks written", got.Steps, err, got.Hooks.On())
	}
	i := slices.IndexFunc(got.Steps, func(s setup.Step) bool { return s.Path == path })
	if i < 0 {
		t.Fatalf("Init() steps = %+v, want one for %s", got.Steps, path)
	}
	const prefix = "it can't be read, so Ledger's part can't be added to it: "
	end := cause + "; mend " + path + ", then ledger init"
	if s := got.Steps[i]; s.Action != setup.ActionSkipped || !strings.HasPrefix(s.Detail, prefix) || !strings.HasSuffix(s.Detail, end) {
		t.Errorf("Init() step = %+v, want it skipped, %q ... %q", s, prefix, end)
	}
}

func TestInitInARepositoryAlreadySetUpWritesGitsHooksAndCLAUDEmdWhereDotClaudeLeadsNowhere(t *testing.T) {
	r := newRepo(t)
	r.recordSetUp(t)
	r.write(t, "CLAUDE.md", "# Shop\n")
	linkTo(t, "gone", filepath.Join(r.root, ".claude"))

	got, err := r.init(t, "")

	wantUnwritten(t, got, err, "no such file or directory; nothing was changed")
	appended := setup.Step{Path: "CLAUDE.md", Action: setup.ActionAppended, Detail: "Ledger's section on the design record"}
	if !slices.Contains(got.Steps, appended) {
		t.Errorf("Init() steps = %+v, want %+v", got.Steps, appended)
	}
	if text := r.read(t, "CLAUDE.md"); text != "# Shop\n\n"+claudesetup.Section {
		t.Errorf("CLAUDE.md = %q, want Ledger's section after what was there", text)
	}
}

func TestInitInARepositoryAlreadySetUpWritesGitsHooksWhereDotClaudeCantBeWrittenIn(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in a folder whatever its permissions")
	}
	r := newRepo(t)
	r.recordSetUp(t)
	r.write(t, "CLAUDE.md", claudesetup.Section)
	dir := filepath.Join(r.root, ".claude")
	if err := os.Mkdir(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) // so TempDir can remove it

	got, err := r.init(t, "")

	wantUnwritten(t, got, err, "permission denied; nothing was changed")
}

// wantUnwritten fails the test unless init, which gave got and err, wrote
// git's hooks and skipped .claude/settings.json as a file it failed to
// write, for a reason ending cause, saying to mend it.
func wantUnwritten(t *testing.T, got setup.Report, err error, cause string) {
	t.Helper()
	if err != nil || !got.Hooks.On() {
		t.Fatalf("Init() = %+v, %v, hooks on %v; want git's hooks written", got.Steps, err, got.Hooks.On())
	}
	i := slices.IndexFunc(got.Steps, func(s setup.Step) bool { return s.Path == ".claude/settings.json" })
	end := cause + "; mend .claude/settings.json, then ledger init"
	if i < 0 || got.Steps[i].Action != setup.ActionSkipped || !strings.HasSuffix(got.Steps[i].Detail, end) {
		t.Errorf("Init() steps = %+v, want .claude/settings.json skipped, ending %q", got.Steps, end)
	}
}

func TestInitFindsItsSectionBesideACLAUDEmdItCantRead(t *testing.T) {
	r := newRepo(t)
	r.setUp(t)
	linkTo(t, "../AGENTS.md", filepath.Join(r.root, ".claude", "CLAUDE.md"))

	got, err := r.init(t, "")

	if err != nil || !reflect.DeepEqual(got.Steps[len(got.Steps)-2:], claudeThere) {
		t.Errorf("Init() = %+v, %v; want it to end %+v", got.Steps, err, claudeThere)
	}
}

func TestInitRefusesACLAUDEmdItCantReadWithAFix(t *testing.T) {
	r := newRepo(t)
	linkTo(t, "AGENTS.md", filepath.Join(r.root, "CLAUDE.md"))

	_, err := r.init(t, "")

	const start = "can't read CLAUDE.md, so init can't add Ledger's part to it, and wrote nothing: "
	if err == nil || !strings.HasPrefix(err.Error(), start) || fixOf(err) != "mend CLAUDE.md, then ledger init" {
		t.Errorf("Init() error = %v, fix %q; want it to start %q, fix %q", err, fixOf(err), start, "mend CLAUDE.md, then ledger init")
	}
	if _, there := r.readIfThere(t, ".ledger.toml"); there {
		t.Errorf("Init() refused, but wrote .ledger.toml")
	}
}

// lstatOf words what is at path, without following a link: its mode, its
// size, and where a link leads.
func lstatOf(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	target, _ := os.Readlink(path) // "" for anything but a link
	return fmt.Sprintf("%v %d %q", info.Mode(), info.Size(), target)
}

func TestInitRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string // written before init runs
		dirs    []string          // folders made before init runs, empty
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
			git:     func(fake *gittest.Runner) { fake.Stdout(gitDirs, "/work/shop/.git/worktrees/wt\n/work/shop/.git\n") },
			want:    "this is a linked worktree, and ledger init sets up the repository from its main checkout",
			wantFix: "run ledger init in the repository's main checkout",
		},
		{
			name:    "no name given, and no user.name",
			git:     func(fake *gittest.Runner) { fake.Exit(userName, 1) },
			want:    "no name: --name isn't given, and git's user.name is unset",
			wantFix: "ledger init --name NAME, NAME being the name of whoever is setting the project up",
		},
		{
			name:    "Claude's name",
			git:     func(fake *gittest.Runner) { fake.Stdout(userName, "Claude Code\n") },
			want:    "no one but Claude goes by the name Claude",
			wantFix: "ledger init --name NAME, NAME being the name of whoever is setting the project up",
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
			for _, dir := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(r.root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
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
			r.setsNoConfig(t)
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
	r.setsNoConfig(t)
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

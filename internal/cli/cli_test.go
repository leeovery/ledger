package cli_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/cli"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/guidance"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/record/recordtest"
	"github.com/leeovery/ledger/internal/setup"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// said is where the tests' entries were said, as Claude gives it to ledger
// add: a heading of Lee's session file of 1 Dec, Lee at the keyboard.
const said = `{"day":"2026-12-01","heading":"the-ipad-key"}`

// saidLine is said as the log holds it, add having named its person.
const saidLine = `{"day":"2026-12-01","person":"` + lee + `","heading":"the-ipad-key"}`

// ledger is a project set up for Ledger in a folder of its own, its people
// Lee, at the keyboard, and Dalia, its contact counsel, with a session file
// and research report R6. Its git has no commit
// yet, no conflict and no rebase under way, and Ledger's hooks turned on,
// calling the ledger at binary, the one on the PATH, and its Claude Code
// hooks and section of CLAUDE.md there. Its Ledger writes the
// format this one does, with the migrations it ships, unless a test sets
// its own. Where held is set, the branch of that name holds settings, and
// where inHEAD is, HEAD does.
type ledger struct {
	t        *testing.T
	root     string
	git      *gittest.Runner
	binary   string
	held     string
	inHEAD   bool
	writes   int
	migrator migrate.Migrator
	keys     keys.Folder // the keys folder: one of the test's own
	given    keys.Given  // the key LEDGER_KEY gives
	// ids is the source of new ids, where a test fixes them; otherwise each
	// is the number after the highest of its kind.
	ids func(record.Prefix) record.ID
	// newPerson, newContact and newService draw the ids of new people,
	// contacts and services, in order, so a test can name them.
	newPerson  func() record.Person
	newContact func() record.Contact
	newService func() record.Service
	// github is gh, faked: signed in and keeping secrets, unless a test
	// sets otherwise; version is the Ledger's, a release's unless a test
	// sets another.
	github  *fakeGitHub
	version string
	// conversation is the Claude Code conversation it runs in: none, unless
	// a test sets one.
	conversation guidance.Conversation
}

// drawn is a source of ids of the prefix, in order: the prefix, then 2, 3
// and up, then "newz", so the first person drawn is p2newz.
func drawn[T ~string](prefix string) func() T {
	n := 1
	return func() T {
		n++
		return T(fmt.Sprintf("%s%dnewz", prefix, n))
	}
}

// The ids drawn first for a new person, a new contact and a new service.
const (
	firstPerson  = "p2newz"
	firstContact = "c2newz"
	firstService = "s2newz"
)

func newLedger(t *testing.T) *ledger {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), settingsWith(""))
	write(t, filepath.Join(root, filepath.FromSlash(peopleFile)), thePeople)
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, filepath.FromSlash(sessionPath)), session)
	write(t, filepath.Join(root, ".ledger", "research", "06-willow.md"), "report\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	binary := fakeLedger(t)
	writeClaudeSetup(t, root)
	fake := gittest.New().
		Stdout(unmerged, "").
		Exit("rev-parse --verify --quiet --end-of-options HEAD^{commit}", 1).
		Stdout("rev-parse --path-format=absolute --git-path MERGE_HEAD", filepath.Join(root, ".git", "MERGE_HEAD")+"\n").
		Exit(folderIgnored, 1).
		Exit(filesIgnored, 1).
		Stdout(ignoredUnder, "").
		Stdout("remote", "").
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/master^{commit}", 1).
		Stdout("rev-parse --git-path rebase-merge --git-path rebase-apply", ".git/rebase-merge\n.git/rebase-apply\n").
		Stdout(personRead, "global\t"+lee+"\n")
	githookstest.On(fake, binary)
	return &ledger{
		t: t, root: root, git: fake, binary: binary, writes: record.Format,
		migrator:  migrate.Migrator{Git: fake, Migrations: migrate.Migrations()},
		keys:      keys.Folder(filepath.Join(t.TempDir(), "keys")),
		newPerson: drawn[record.Person]("p"), newContact: drawn[record.Contact]("c"), newService: drawn[record.Service]("s"),
		github: &fakeGitHub{}, version: "1.4.1",
	}
}

// The people and the contact of the project newLedger makes, by id.
const (
	lee     = "p4tq8n"
	dalia   = "p7dxw2"
	counsel = "c7hw2d"
)

// personRead is how git is asked for the machine's person, in git's order.
const personRead = "config --show-scope --get ledger.person"

// settingsWith are the settings newLedger writes, with these settings beside
// the format.
func settingsWith(settings string) string {
	return fmt.Sprintf("format = %d\n%s", record.Format, settings)
}

// peopleFile is where newLedger lists its people and contact.
const peopleFile = ".ledger/people.toml"

// thePeople are the people and the contact newLedger lists: Lee and Dalia,
// and counsel.
const thePeople = "people = [\n" +
	"  { id = \"" + lee + "\", name = \"Lee\" },\n" +
	"  { id = \"" + dalia + "\", name = \"Dalia\" },\n" +
	"]\n\ncontacts = [\n" +
	"  { id = \"" + counsel + "\", name = \"counsel\" },\n" +
	"]\n"

// globalRead is how git is asked for the filter's settings in the global
// git config.
const globalRead = `config --global --null --get-regexp ^(filter\.ledger\.process|filter\.ledger\.required|diff\.ledger\.textconv)$`

const (
	unmerged = "ls-files --unmerged --full-name -z -- :/"
	// folderIgnored, filesIgnored and ignoredUnder are how git is asked
	// what of the record it ignores: the folder, the files named, and the
	// files under the folder it doesn't track.
	folderIgnored = "check-ignore --verbose --stdin -z --no-index"
	filesIgnored  = "check-ignore --verbose --stdin -z"
	ignoredUnder  = "ls-files --others --ignored --exclude-standard --full-name -z -- :(top,literal).ledger"
)

// now is the time each test's ledger runs at.
func now() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

// run runs ledger with args and stdin in the project, as run does once its
// setup is done.
func (l *ledger) run(ctx context.Context, stdin string, args ...string) (code int, stdout, stderr string) {
	l.t.Helper()
	var out, errOut bytes.Buffer
	repo := fakeRepo{checkout: git.Checkout{TopLevel: l.root, CommonDir: filepath.Join(l.root, ".git")}, held: l.held, inHEAD: l.inHEAD}
	newID := l.ids
	if newID == nil {
		newID = recordtest.Numbered(l.t, filepath.Join(l.root, ".ledger", record.LogFile))
	}
	access := encryption.Access{Git: l.git, Now: now}
	services := people.ServiceAdder{Git: l.git, NewService: l.newService, Access: access}
	removes := people.ServiceRemover{Git: l.git, Now: now, Access: access}
	deps := cli.Deps{
		Version:        l.version,
		Open:           func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, l.writes) },
		Locate:         func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, l.writes) },
		Now:            now,
		NewID:          newID,
		Out:            &out,
		Err:            &errOut,
		LastErr:        &errOut,
		ReadFile:       func(name string) ([]byte, error) { return fs.ReadFile(os.DirFS(l.root), name) },
		Checker:        check.Checker{Git: l.git, Migrations: l.migrator.Migrations},
		Initialiser:    setup.Initialiser{Git: l.git, Format: l.writes, Binary: l.binary, Self: l.binary, NewPerson: l.newPerson},
		Guard:          claudehooks.Guard{Git: l.git, Format: l.writes},
		Conversation:   l.conversation,
		Git:            l.git,
		Migrator:       l.migrator,
		Keys:           l.keys,
		LedgerKey:      l.given,
		Machine:        setup.Machine{Git: l.git, Binary: l.binary, Self: l.binary},
		Disabler:       encryption.Disabler{Git: l.git, Reopener: encryption.Reopener{Git: l.git}},
		Reopener:       encryption.Reopener{Git: l.git},
		Access:         access,
		Joiner:         people.Joiner{Git: l.git, NewPerson: l.newPerson, Keys: l.keys, Access: access},
		Leaver:         people.Leaver{Git: l.git, Now: now, Access: access},
		NewContact:     l.newContact,
		ServiceAdder:   services,
		ServiceRemover: removes,
		GitHubOn:       github.Enabler{Git: l.git, GitHub: l.github, Service: services, Version: l.version},
		GitHubOff:      github.Disabler{Git: l.git, GitHub: l.github, Service: removes},
		Repinner:       github.Repinner{Git: l.git, Version: l.version},
	}
	root := cli.NewRootCommand(deps) //nolint:contextcheck // NewRootCommand takes no context; the command gets ctx from ExecuteContext
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	code = cli.Execute(ctx, root, args, deps)
	return code, out.String(), errOut.String()
}

// add adds each entry, failing the test if any is refused.
func (l *ledger) add(entries ...string) {
	l.t.Helper()
	for _, e := range entries {
		if code, _, stderr := l.run(l.t.Context(), e, "add"); code != 0 {
			l.t.Fatalf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

// entry is add's input: a JSON object of these fields, each a name, then its
// value written as JSON. A name given again takes the later value, in the
// earlier place.
func entry(kind string, fields ...string) string {
	names := []string{"type"}
	values := map[string]string{"type": q(kind)}
	for i := 0; i+1 < len(fields); i += 2 {
		if _, ok := values[fields[i]]; !ok {
			names = append(names, fields[i])
		}
		values[fields[i]] = fields[i+1]
	}
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%q:%s", name, values[name])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func q(s string) string { return fmt.Sprintf("%q", s) }

func dec(fields ...string) string {
	return entry("decision", append([]string{"by", q("Lee"), "said", said, "area", q("ipad"), "title", q("t"), "text", q("x")}, fields...)...)
}

// fakeRepo is git finding the checkout, or failing to; and HEAD holding
// settings where inHEAD is set, and the branch held, where set.
type fakeRepo struct {
	checkout git.Checkout
	err      error
	held     string
	inHEAD   bool
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

func (f fakeRepo) Holds(context.Context, string, string) (bool, error) { return f.inHEAD, nil }

func (f fakeRepo) BranchHolding(context.Context, string) (string, bool, error) {
	return f.held, f.held != "", nil
}

// fakeLedger is a ledger, executable, in a folder of its own.
func fakeLedger(t *testing.T) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "ledger")
	write(t, at, "#!/bin/sh\n")
	if err := os.Chmod(at, 0o755); err != nil {
		t.Fatal(err)
	}
	return at
}

// removeHooks takes Ledger's git hooks away, as in a fresh clone: its
// entries in git's config.
func (l *ledger) removeHooks() {
	l.t.Helper()
	l.git.Exit(githookstest.Entries, 1)
}

// writeClaudeSetup writes Ledger's Claude Code setup at root, as init
// does: its hooks in .claude/settings.json, and its section in CLAUDE.md.
func writeClaudeSetup(t *testing.T, root string) {
	t.Helper()
	settings, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, filepath.FromSlash(claudehooks.SettingsFile)), string(settings))
	write(t, filepath.Join(root, claudesetup.File), claudesetup.Section)
}

// removeClaudeSetup takes Ledger's Claude Code setup away, as in a
// repository seeded by copying its record across.
func (l *ledger) removeClaudeSetup() {
	l.t.Helper()
	for _, name := range []string{claudehooks.SettingsFile, claudesetup.File} {
		if err := os.Remove(filepath.Join(l.root, filepath.FromSlash(name))); err != nil {
			l.t.Fatal(err)
		}
	}
}

// write puts text in the file at path, making its folders.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// snapshot is every file under root but git's, by its path, with its text.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		data, err := os.ReadFile(p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// decodeJSON reads stdout as the one JSON document of type T, refusing a
// member T doesn't name, so a test pins every member a command prints.
func decodeJSON[T any](t *testing.T, stdout string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(stdout), &v, json.RejectUnknownMembers(true)); err != nil {
		t.Fatalf("decode %q: %v", stdout, err)
	}
	return v
}

// checkGolden compares got with testdata/name.golden, rewriting the file
// first when -update is set.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("update %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (go test -update writes it)", path, err)
	}
	if got != string(want) {
		t.Errorf("%s differs (-want +got):\n%s", path, diffLines(string(want), got))
	}
}

// diffLines lists the lines that differ, position by position.
func diffLines(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := range max(len(w), len(g)) {
		switch {
		case i >= len(w):
			fmt.Fprintf(&b, "+%d: %q\n", i+1, g[i])
		case i >= len(g):
			fmt.Fprintf(&b, "-%d: %q\n", i+1, w[i])
		case w[i] != g[i]:
			fmt.Fprintf(&b, "-%d: %q\n+%d: %q\n", i+1, w[i], i+1, g[i])
		}
	}
	return b.String()
}

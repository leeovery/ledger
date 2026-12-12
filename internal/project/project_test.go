package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

const said = "sessions/2026-12-01.md#the-ipad-key"

func TestOpenReadsTheProjectAtTheCheckoutsRoot(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Dalia\"\npeople = [\"Lee\"]\n")

	p, err := Open(t.Context(), repoAt(root), record.Format)

	if err != nil || p.Root != root || p.Rules().Owner != "Dalia" || !slices.Equal(p.Rules().People, []record.Person{"Lee"}) {
		t.Errorf("Open() = %+v, %v; want the project at %s, owned by Dalia", p, err, root)
	}
}

func TestOpenSaysWhenTheProjectIsNotSetUp(t *testing.T) {
	bare := t.TempDir()
	tests := []struct {
		name    string
		repo    fakeRepo
		want    string
		wantFix string
	}{
		{
			name:    "outside any git repository",
			repo:    fakeRepo{err: fmt.Errorf("git rev-parse: %w", git.ErrNoCheckout)},
			want:    "this project isn't set up for Ledger: the folder is in no git repository",
			wantFix: "git init, then ledger init",
		},
		{
			name:    "in a repository with no .ledger.toml",
			repo:    repoAt(bare),
			want:    "this project isn't set up for Ledger: there's no .ledger.toml at " + bare,
			wantFix: "ledger init",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Open(t.Context(), tt.repo, record.Format)

			if !errors.Is(err, ErrNotSetUp) || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Open() error = %v, want ErrNotSetUp saying %q, fixed by %q", err, tt.want, tt.wantFix)
			}
		})
	}
}

func TestOpenRefusesSettingsItCannotUse(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		want     string
	}{
		{"settings missing the owner", "format = 1\n", ".ledger.toml: owner is missing: whose agreement Claude's calls wait on"},
		{"Claude as the owner", "format = 1\nowner = \"Claude\"\n", ".ledger.toml: the owner can't be Claude: Claude's calls wait on the owner's agreement"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Open(t.Context(), repoAt(newProject(t, tt.settings)), record.Format)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Open() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestAsReadsTheSettingsTheTreeHolds(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newProject(t, "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{settings.File: {Data: []byte("format = 1\nowner = \"Lee\"\npages = [\"docs/a.md\"]\n")}}

	got, ok, err := p.As(tree, "the index")

	if err != nil || !ok || len(got.Rules().People) != 0 || !slices.Contains(got.Pages(), "docs/a.md") || got.Root != p.Root {
		t.Errorf("As() = %+v, %v, %v; want the project at %s, by the tree's settings: no people, and docs/a.md a page", got, ok, err, p.Root)
	}
}

func TestAsSaysWhereTheTreeHoldsNoSettings(t *testing.T) {
	_, ok, err := Project{}.As(fstest.MapFS{}, "commit v1")

	if ok || err != nil {
		t.Errorf("As() of a tree with no settings = %v, %v; want none, and no error", ok, err)
	}
}

func TestAsRefusesSettingsItCannotUse(t *testing.T) {
	_, ok, err := Project{writes: record.Format}.As(fstest.MapFS{settings.File: {Data: []byte("format = 1\n")}}, "commit v1")

	want := "commit v1: .ledger.toml: owner is missing: whose agreement Claude's calls wait on"
	if ok || err == nil || err.Error() != want {
		t.Errorf("As() of settings missing the owner = %v, %v; want %q", ok, err, want)
	}
}

func TestLocateReadsNoSettings(t *testing.T) {
	root := newProject(t, "not = [toml\n")

	p, err := Locate(t.Context(), repoAt(root), record.Format)

	if err != nil || p.Root != root {
		t.Errorf("Locate() with settings that don't parse = %+v, %v; want the checkout at %s", p, err, root)
	}
	if _, err := Locate(t.Context(), fakeRepo{err: git.ErrNoCheckout}, record.Format); !errors.Is(err, ErrNotSetUp) {
		t.Errorf("Locate() outside a repository error = %v, want ErrNotSetUp", err)
	}
}

func TestSessionFilesAreTheMarkdownFilesInSessions(t *testing.T) {
	tree := fstest.MapFS{
		SessionsDir + "/2026-12-02.md":  {},
		SessionsDir + "/2026-12-01.md":  {},
		SessionsDir + "/notes.txt":      {},
		SessionsDir + "/old/2026-11.md": {},
		Dir + "/product.md":             {},
	}

	got, err := SessionFiles(tree)

	want := []string{SessionsDir + "/2026-12-01.md", SessionsDir + "/2026-12-02.md"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("SessionFiles() = %q, %v; want %q", got, err, want)
	}
	if got, err := SessionFiles(fstest.MapFS{}); err != nil || len(got) != 0 {
		t.Errorf("SessionFiles() of a tree with no sessions folder = %q, %v; want none", got, err)
	}
}

func TestOutsideDirIsEachPathBeyondLedgerOnce(t *testing.T) {
	got := OutsideDir([]string{"docs/a.md", ".ledger/product.md", "./docs/a.md", ".ledger", "docs//b.md", ".ledgers/c.md"})

	if want := []string{"docs/a.md", "docs/b.md", ".ledgers/c.md"}; !slices.Equal(got, want) {
		t.Errorf("OutsideDir() = %q, want %q", got, want)
	}
}

func TestOpenPassesOnWhatGitSaid(t *testing.T) {
	failed := errors.New("git rev-parse: fatal: bad object")

	_, err := Open(t.Context(), fakeRepo{err: failed}, record.Format)

	if !errors.Is(err, failed) || errors.Is(err, ErrNotSetUp) {
		t.Errorf("Open() error = %v, want %v, not ErrNotSetUp", err, failed)
	}
}

func TestTheLockIsInTheGitCommonDirectory(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	shared := t.TempDir()

	p, err := Open(t.Context(), fakeRepo{checkout: git.Checkout{TopLevel: root, CommonDir: shared}}, record.Format)

	if err != nil || p.Log().Lock != filepath.Join(shared, "ledger.lock") || p.Log().Path != filepath.Join(root, ".ledger", "record.jsonl") {
		t.Errorf("Open().Log() = %+v, %v; want the log in %s/.ledger, its lock in %s", p.Log(), err, root, shared)
	}
}

func TestAddersInOneCheckoutNeverTakeTheSameID(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Open(t.Context(), repoAt(root), record.Format) // a second session in the checkout
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, adder := range []record.Adder{p.Adder(fixedNow), other.Adder(fixedNow), p.Adder(fixedNow), other.Adder(fixedNow)} {
		wg.Go(func() {
			if _, err := adder.Add(t.Context(), []byte(decision)); err != nil {
				t.Errorf("Add() error = %v", err)
			}
		})
	}
	wg.Wait()

	s, err := p.Loader().Load(t.Context())
	var got []record.ID
	for _, l := range s.Lines() {
		got = append(got, l.Entry.ID)
	}
	if want := []record.ID{"D1", "D2", "D3", "D4"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("after four adds at once, the record holds %v, %v; want %v", got, err, want)
	}
}

func TestAddChecksSaidAndSourcesAgainstTheFilesInLedger(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\nfrozen = [\".ledger/history/\"]\n")
	write(t, filepath.Join(root, ".ledger", "history", "old.md"), "# Old\n\n## Decision\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	input := `{"type":"decision","by":"Lee","said":"history/old.md#old/decision","area":"a","title":"t","text":"x",` +
		`"sources":["R6","R7"],"cites":["sessions/2026-12-01.md#nowhere"]}`

	_, err = p.Adder(fixedNow).Add(t.Context(), []byte(input))

	want := "new entry: sources R7, which has no report in research/\n" +
		`new entry: cites sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)`
	if err == nil || err.Error() != want {
		t.Errorf("Add() error = %v,\nwant %s", err, want)
	}
}

func TestARecordOfAnotherFormatIsReadButNotWritten(t *testing.T) {
	root := newProject(t, "format = 2\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"),
		`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x"}`+"\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.Adder(fixedNow).Add(t.Context(), []byte(decision))

	want := ".ledger.toml: the record is format 2, newer than this Ledger, which writes format 1, so it can be read but not written"
	if fix := fixOf(err); err == nil || err.Error() != want || fix != "upgrade Ledger" {
		t.Errorf("Add() error = %v, fix %q; want %q, fix %q", err, fix, want, "upgrade Ledger")
	}
	if s, err := p.Loader().Load(t.Context()); err != nil || len(s.Lines()) != 1 {
		t.Errorf("Load() = %v; want the record read", err)
	}
}

func TestFormatWritableRefusesAFormatOtherThanLedgersOwn(t *testing.T) {
	tests := []struct {
		name    string
		format  int
		writes  int
		want    string
		wantFix string
	}{
		{
			name: "a newer record", format: 3, writes: 2,
			want:    ".ledger.toml: the record is format 3, newer than this Ledger, which writes format 2, so it can be read but not written",
			wantFix: "upgrade Ledger",
		},
		{
			name: "an older record", format: 1, writes: 2,
			want:    ".ledger.toml: the record is format 1, older than this Ledger, which writes format 2, so it can be read but not written",
			wantFix: "ledger migrate",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := FormatWritable(tt.format, tt.writes)

			if fix := fixOf(err); err == nil || err.Error() != tt.want || fix != tt.wantFix {
				t.Errorf("FormatWritable(%d, %d) = %v, fix %q; want %q, fix %q", tt.format, tt.writes, err, fix, tt.want, tt.wantFix)
			}
		})
	}
	if err := FormatWritable(2, 2); err != nil {
		t.Errorf("FormatWritable(2, 2) = %v, want nil", err)
	}
}

func TestWriterReadsTheFormatAgainUnderTheLock(t *testing.T) {
	tests := []struct {
		name    string
		format  string
		wantFix string
	}{
		{"moved on by a newer Ledger since the project was opened", "format = 3", "upgrade Ledger"},
		{"put back to an older format since the project was opened", "format = 1", "ledger migrate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newProject(t, "format = 2\nowner = \"Lee\"\n")
			p, err := Open(t.Context(), repoAt(root), 2)
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, ".ledger.toml"), tt.format+"\nowner = \"Lee\"\n")

			err = p.Writer().Append(t.Context(), func([]byte) ([]byte, error) { return []byte("written\n"), nil })

			if fix := fixOf(err); err == nil || fix != tt.wantFix {
				t.Errorf("Writer().Append() after %s = %v, fix %q; want refused, fix %q", tt.format, err, fix, tt.wantFix)
			}
			if got, err := os.ReadFile(filepath.Join(root, ".ledger", "record.jsonl")); err != nil || len(got) != 0 {
				t.Errorf("the log reads %q after a refused write, want it empty", got)
			}
		})
	}
}

func TestOpenNamesANewerFormatBeforeASettingItDoesNotKnow(t *testing.T) {
	root := newProject(t, "format = 2\nowner = \"Lee\"\nlenses = [\"a setting only format 2 knows\"]\n")

	_, err := Open(t.Context(), repoAt(root), 1)

	want := ".ledger.toml: the record is format 2, newer than this Ledger, which writes format 1, so it can be read but not written"
	if fix := fixOf(err); err == nil || err.Error() != want || fix != "upgrade Ledger" {
		t.Errorf("Open() error = %v, fix %q; want %q, fix %q", err, fix, want, "upgrade Ledger")
	}
}

func TestAsNamesANewerFormatBeforeASettingItDoesNotKnow(t *testing.T) {
	p, err := Locate(t.Context(), repoAt(t.TempDir()), 1)
	if err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{settings.File: {Data: []byte("format = 2\nowner = \"Lee\"\nlenses = [\"x\"]\n")}}

	_, _, err = p.As(tree, "the index")

	if fixOf(err) != "upgrade Ledger" {
		t.Errorf("As() of newer settings with a setting this Ledger doesn't know = %v, want the fix to upgrade Ledger", err)
	}
}

func TestOpenRefusesAPageInTheRecordsFolderOrTheSettings(t *testing.T) {
	for _, page := range []string{".ledger/plan.md", "./.ledger/record.jsonl", ".ledger", ".ledger.toml"} {
		t.Run(page, func(t *testing.T) {
			root := newProject(t, fmt.Sprintf("format = 1\nowner = \"Lee\"\npages = [%q]\n", page))

			_, err := Open(t.Context(), repoAt(root), record.Format)

			if err == nil {
				t.Errorf("Open() with pages = [%q] = nil, want refused", page)
			}
		})
	}
}

func TestPagesAreTheThreeThenTheSettingsPagesEachOnce(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\npages = [\"CLAUDE.md\", \"./docs/flow.md\", \"docs/flow.md\"]\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}

	got := p.Pages()

	want := []string{".ledger/product.md", ".ledger/plan.md", ".ledger/glossary.md", "CLAUDE.md", "docs/flow.md"}
	if !slices.Equal(got, want) {
		t.Errorf("Pages() = %q, want %q", got, want)
	}
}

func TestFilesFrozen(t *testing.T) {
	f := NewFiles(os.DirFS(t.TempDir()), settings.Settings{Frozen: []string{".ledger/history/", ".ledger/old.md", "docs"}})
	tests := []struct {
		path string
		want bool
	}{
		{"history/a/log.md", true},
		{"old.md", true},
		{"history.md", false},
		{"older.md", false},
		{"sessions/2026-12-01.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := f.Frozen(tt.path); got != tt.want {
				t.Errorf("Frozen(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestFilesReportsAreNumberedByTheirNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"06-willow.md", "123-later.md", "7-one-digit.md", "notes.md", "08x-no-dash.md"} {
		write(t, filepath.Join(root, "research", name), "report\n")
	}
	if err := os.Mkdir(filepath.Join(root, "research", "09-a-folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	reports, err := NewFiles(folder(root), settings.Settings{}).Reports()

	var got []int
	for n := range 200 {
		if reports.Has(n) {
			got = append(got, n)
		}
	}
	if want := []int{6, 123}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Reports() = %v, %v; want %v", got, err, want)
	}
}

func TestFilesHeadingsStayInsideLedger(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	write(t, outside, "# Secret\n")
	if err := os.Symlink(outside, filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}

	_, err := NewFiles(folder(root), settings.Settings{}).Headings("link.md")

	if err == nil {
		t.Errorf("Headings(a link out of .ledger) succeeded, want it refused")
	}
}

// decision is add's input for a decision said in the fixture's session.
const decision = `{"type":"decision","by":"Lee","said":"` + said + `","area":"a","title":"t","text":"x"}`

func fixedNow() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

// newProject is a repository set up for Ledger with these settings: an
// empty record, a session file and research report R6.
func newProject(t *testing.T, settings string) string {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), settings)
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	write(t, filepath.Join(root, ".ledger", "research", "06-willow.md"), "report\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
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

// fixOf is what err says to do about it.
func fixOf(err error) string {
	if f, ok := errors.AsType[interface {
		error
		Fix() string
	}](err); ok {
		return f.Fix()
	}
	return ""
}

// fakeRepo is git finding the checkout, or failing to.
type fakeRepo struct {
	checkout git.Checkout
	err      error
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

func repoAt(root string) fakeRepo {
	return fakeRepo{checkout: git.Checkout{TopLevel: root, CommonDir: filepath.Join(root, ".git")}}
}

func TestSessionDaysAreTheDaysWithASessionFileOldestFirst(t *testing.T) {
	tree := fstest.MapFS{
		".ledger/sessions/2026-12-11.md":   {Data: []byte("# A day\n")},
		".ledger/sessions/2026-12-02.md":   {Data: []byte("# A day\n")},
		".ledger/sessions/notes.md":        {Data: []byte("# Notes\n")},
		".ledger/sessions/2026-13-01.md":   {Data: []byte("# No day\n")},
		".ledger/sessions/2026-12-05.txt":  {Data: []byte("text\n")},
		".ledger/sessions/2026-12-07.md/x": {Data: []byte("a folder\n")},
	}

	got, err := SessionDays(tree)

	if want := []record.Date{"2026-12-02", "2026-12-11"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("SessionDays() = %v, %v; want %v", got, err, want)
	}
	if got, err := SessionDays(fstest.MapFS{}); err != nil || len(got) != 0 {
		t.Errorf("SessionDays() with no sessions folder = %v, %v; want none", got, err)
	}
}

func TestSessionFileIsTheDaysFileInSessions(t *testing.T) {
	if got, want := SessionFile("2026-12-11"), ".ledger/sessions/2026-12-11.md"; got != want {
		t.Errorf("SessionFile(2026-12-11) = %q, want %q", got, want)
	}
}

func TestSetUp(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(root string) error
		want    bool
		wantErr bool
	}{
		{"with no settings", func(string) error { return nil }, false, false},
		{"with settings", func(root string) error { return os.WriteFile(filepath.Join(root, ".ledger.toml"), nil, 0o644) }, true, false},
		{"with a link to settings", func(root string) error {
			if err := os.WriteFile(filepath.Join(root, "settings.toml"), nil, 0o644); err != nil {
				return err
			}
			return os.Symlink("settings.toml", filepath.Join(root, ".ledger.toml"))
		}, true, false},
		{"with a link that leads nowhere", func(root string) error { return os.Symlink("gone.toml", filepath.Join(root, ".ledger.toml")) }, false, false},
		{"with a folder named for the settings", func(root string) error { return os.Mkdir(filepath.Join(root, ".ledger.toml"), 0o755) }, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := tt.arrange(root); err != nil {
				t.Fatal(err)
			}

			got, err := Project{Root: root}.SetUp()

			if got != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("SetUp() = %v, %v; want %v, an error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

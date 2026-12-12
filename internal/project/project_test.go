package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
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
			wantFix: "git init, then ledger setup",
		},
		{
			name:    "inside a git folder or a bare repository",
			repo:    fakeRepo{err: fmt.Errorf("git rev-parse: %w", git.ErrNoWorkTree)},
			want:    "the folder is inside a git folder or a bare repository, which has no working tree for Ledger to work in",
			wantFix: "run it from the repository's working tree",
		},
		{
			name:    "in a repository with no .ledger.toml",
			repo:    repoAt(bare),
			want:    "this project isn't set up for Ledger: there's no .ledger.toml at " + bare,
			wantFix: "ledger setup",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Open(t.Context(), tt.repo, record.Format)

			if !errors.Is(err, ErrNotSetUp) || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Open() error = %v, want ErrNotSetUp saying %q, fixed by %q", err, tt.want, tt.wantFix)
			}
			if inGitFolder := errors.Is(err, git.ErrNoWorkTree); inGitFolder != errors.Is(tt.repo.err, git.ErrNoWorkTree) {
				t.Errorf("Open() error = %v, matching git.ErrNoWorkTree %v; want it to keep git's", err, inGitFolder)
			}
		})
	}
}

func TestOpenSaysWhereGitHoldsSettingsTheWorkingTreeDoesnt(t *testing.T) {
	tests := []struct {
		name    string
		inHEAD  bool
		held    string
		toMerge bool
		want    string
		wantFix string
	}{
		{
			name: "HEAD holds them", inHEAD: true, held: "origin/main",
			want:    ".ledger.toml is gone from the working tree, though HEAD holds it",
			wantFix: "restore it with git restore .ledger.toml",
		},
		{
			name: "a branch holds them", held: "origin/develop",
			want:    "this branch is from before Ledger was set up: origin/develop holds .ledger.toml, and this checkout doesn't",
			wantFix: "rebase onto origin/develop, or merge it, rather than start a second record",
		},
		{
			name: "on the default branch, a branch still to merge holds them", held: "design", toMerge: true,
			want:    "this branch is from before Ledger was set up: design holds .ledger.toml, and this checkout doesn't",
			wantFix: "merge design once it's ready, rather than start a second record",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repoAt(t.TempDir())
			repo.inHEAD, repo.held, repo.toMerge = tt.inHEAD, tt.held, tt.toMerge

			_, err := Open(t.Context(), repo, record.Format)

			if !errors.Is(err, ErrSettingsElsewhere) || errors.Is(err, ErrNotSetUp) || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Open() error = %v, fixed by %q; want %q, fixed by %q, matching ErrSettingsElsewhere alone", err, fixOf(err), tt.want, tt.wantFix)
			}
		})
	}
}

func TestOpenFailsWhereGitCantSayWhatHoldsTheSettings(t *testing.T) {
	failed := errors.New("git broke")
	repo := repoAt(t.TempDir())
	repo.heldErr = failed

	if _, err := Open(t.Context(), repo, record.Format); !errors.Is(err, failed) {
		t.Errorf("Open() error = %v, want %v", err, failed)
	}
}

func TestOpenRefusesSettingsThatArentAFileSayingWhatToDo(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, settings.File), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Open(t.Context(), repoAt(root), record.Format)

	want := ".ledger.toml at " + root + " isn't a file, so Ledger can't read its settings"
	if err == nil || err.Error() != want || fixOf(err) != "mend or move .ledger.toml, then ledger setup again" {
		t.Errorf("Open() error = %v, fix %q; want %q, fixed by moving it aside", err, fixOf(err), want)
	}
}

func TestSetUpOnNamesTheBranchHoldingTheSettings(t *testing.T) {
	repo := repoAt(t.TempDir())
	repo.held = "origin/main"
	_, before := Open(t.Context(), repo, record.Format)
	repo.inHEAD = true
	_, gone := Open(t.Context(), repo, record.Format)

	if branch, ok := SetUpOn(before); !ok || branch != "origin/main" {
		t.Errorf("SetUpOn(%v) = %q, %v; want origin/main", before, branch, ok)
	}
	if branch, ok := SetUpOn(gone); ok {
		t.Errorf("SetUpOn(%v) = %q, want none, as HEAD holds the settings", gone, branch)
	}
}

func TestEnsureSettingsHerePassesWhereGitHoldsNone(t *testing.T) {
	if err := EnsureSettingsHere(t.Context(), fakeRepo{}); err != nil {
		t.Errorf("EnsureSettingsHere() = %v, want nil", err)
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

	if err != nil || !ok || len(got.Rules().People) != 0 || !got.Pages().Holds("docs/a.md") || got.Root != p.Root {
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
	for _, adder := range []record.Adder{p.Adder(gittest.New(), fixedNow), other.Adder(gittest.New(), fixedNow), p.Adder(gittest.New(), fixedNow), other.Adder(gittest.New(), fixedNow)} {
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

func TestAddChecksSaidSourcesAndEvidenceAgainstTheFiles(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\nfrozen = [\".ledger/history/\"]\n")
	write(t, filepath.Join(root, ".ledger", "history", "old.md"), "# Old\n\n## Decision\n")
	write(t, filepath.Join(root, "src", "main.go"), "package main\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	input := `{"type":"decision","by":"Lee","said":"history/old.md#old/decision","area":"a","title":"t","text":"x",` +
		`"sources":["R6","R7"],"evidence":["../src/main.go","src/main.go"],"cites":["sessions/2026-12-01.md#nowhere"]}`

	_, err = p.Adder(gittest.New(), fixedNow).Add(t.Context(), []byte(input))

	want := `new entry: cites sessions/2026-12-01.md#nowhere, but sessions/2026-12-01.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)` + "\n" +
		"new entry: evidence src/main.go is not in the working tree: a path in the record is read from .ledger/, so this names .ledger/src/main.go; " +
		"the repository's src/main.go is ../src/main.go from there\n" +
		"new entry: sources R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md"
	if err == nil || err.Error() != want {
		t.Errorf("Add() error = %v,\nwant %s", err, want)
	}
}

func TestARecordOfAnOlderFormatIsReadButNotWritten(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"),
		`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x"}`+"\n")
	p, err := Open(t.Context(), repoAt(root), 2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.Adder(gittest.New(), fixedNow).Add(t.Context(), []byte(decision))

	want := ".ledger.toml: the record is format 1, older than this Ledger, which writes format 2, so it can be read but not written until it's migrated"
	if fix := fixOf(err); err == nil || err.Error() != want || fix != "ledger migrate" {
		t.Errorf("Add() error = %v, fix %q; want %q, fix %q", err, fix, want, "ledger migrate")
	}
	if s, err := p.Loader().Load(t.Context()); err != nil || len(s.Lines()) != 1 {
		t.Errorf("Load() = %v; want the record read", err)
	}
}

const newerFormat = ".ledger.toml: the record is format 2, newer than this Ledger, which knows format 1 at most and can't tell whether it reads a newer record right, so it neither reads nor writes it"

func TestOpenRefusesARecordOfANewerFormat(t *testing.T) {
	tests := []struct {
		name     string
		settings string
	}{
		{"every setting one this Ledger knows", "format = 2\nowner = \"Sam\"\n"},
		{"a setting only a newer Ledger knows", "format = 2\nowner = \"Sam\"\nlenses = [\"x\"]\n"},
		{"a setting this Ledger would refuse", "format = 2\nowner = \"Sam\"\npage_limit = 0\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newProject(t, tt.settings)

			_, err := Open(t.Context(), repoAt(root), 1)

			newer, ok := errors.AsType[*NewerFormatError](err)
			if !ok || err.Error() != newerFormat || fixOf(err) != "upgrade Ledger" || newer.Owner != "Sam" {
				t.Errorf("Open() error = %v; want %q, fix upgrade Ledger, owner Sam", err, newerFormat)
			}
		})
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
			name: "a newer record", format: 2, writes: 1,
			want:    newerFormat,
			wantFix: "upgrade Ledger",
		},
		{
			name: "an older record", format: 1, writes: 2,
			want:    ".ledger.toml: the record is format 1, older than this Ledger, which writes format 2, so it can be read but not written until it's migrated",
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

func TestFilesFrozen(t *testing.T) {
	f := NewFiles(os.DirFS(t.TempDir()), settings.Settings{Frozen: []string{".ledger/history/", ".ledger/old.md", "docs"}}, Holdings{})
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
		write(t, filepath.Join(root, ".ledger", "research", name), "report\n")
	}
	if err := os.Mkdir(filepath.Join(root, ".ledger", "research", "09-a-folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	reports, err := NewFiles(folder(root), settings.Settings{}, Holdings{}).Reports()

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

func TestFilesStayInsideTheCheckout(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.md")
	write(t, outside, "# Secret\n")
	if err := os.MkdirAll(filepath.Join(root, ".ledger"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".ledger", "link.md")); err != nil {
		t.Fatal(err)
	}

	_, err := NewFiles(folder(root), settings.Settings{}, Holdings{}).Headings("link.md")

	if err == nil {
		t.Errorf("Headings(a link out of the checkout) = nil error, want it refused")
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

// fakeRepo is git finding the checkout, or failing to; and HEAD holding
// settings where inHEAD is set, and the branch held, where set, holding
// them, still to merge into the default branch, checked out, where toMerge
// is set.
type fakeRepo struct {
	checkout git.Checkout
	err      error
	inHEAD   bool
	held     string
	toMerge  bool
	heldErr  error
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

func (f fakeRepo) Holds(_ context.Context, rev, path string) (bool, error) {
	if rev != "HEAD" || path != settings.File {
		return false, fmt.Errorf("asked whether %s holds %s", rev, path)
	}
	return f.inHEAD, f.heldErr
}

func (f fakeRepo) BranchHolding(_ context.Context, path string) (git.Holder, bool, error) {
	if path != settings.File {
		return git.Holder{}, false, fmt.Errorf("asked which branch holds %s", path)
	}
	return git.Holder{Branch: f.held, ToMerge: f.toMerge}, f.held != "", f.heldErr
}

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
		refused bool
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
		{"with a link round to itself", func(root string) error { return os.Symlink(".ledger.toml", filepath.Join(root, ".ledger.toml")) }, false, true},
		{"with a link through a file", func(root string) error {
			if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), nil, 0o644); err != nil {
				return err
			}
			return os.Symlink("CLAUDE.md/x", filepath.Join(root, ".ledger.toml"))
		}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := tt.arrange(root); err != nil {
				t.Fatal(err)
			}

			got, err := Project{Root: root}.SetUp()

			if got != tt.want || (err != nil) != tt.refused || (err != nil && fixOf(err) != "mend or move .ledger.toml, then ledger setup again") {
				t.Errorf("SetUp() = %v, %v, fixed by %q; want %v, refused %v", got, err, fixOf(err), tt.want, tt.refused)
			}
		})
	}
}

func TestSetUpRefusesSettingsLedgerMayNotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, which reads whatever the permissions say")
	}
	tests := []struct {
		name   string
		locked string // the path made unreadable, from the root
		links  string // where .ledger.toml links to; "" for a file of its own
	}{
		{name: "a file it may not read", locked: ".ledger.toml"},
		{name: "a link into a folder it can't search", locked: "locked", links: "locked/settings.toml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			settings := filepath.Join(root, ".ledger.toml")
			if tt.links != "" {
				settings = filepath.Join(root, tt.links)
				if err := os.Symlink(tt.links, filepath.Join(root, ".ledger.toml")); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settings, []byte("format = 1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			locked := filepath.Join(root, tt.locked)
			if err := os.Chmod(locked, 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(locked, 0o755) }) // so TempDir can remove it

			got, err := Project{Root: root}.SetUp()

			want := ".ledger.toml at " + root + " can't be read: permission denied, so Ledger can't read its settings"
			if got || err == nil || err.Error() != want || !errors.Is(err, fs.ErrPermission) || fixOf(err) != "mend or move .ledger.toml, then ledger setup again" {
				t.Errorf("SetUp() = %v, %v, fixed by %q; want refused, %q, fixed by mending it", got, err, fixOf(err), want)
			}
		})
	}
}

func TestCurrentSettingsRefusesSettingsLedgerMayNotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, which reads whatever the permissions say")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".ledger.toml"), []byte("format = 1\nowner = \"Lee\"\n"), 0o000); err != nil {
		t.Fatal(err)
	}

	_, _, err := Project{Root: root}.CurrentSettings()

	want := ".ledger.toml at " + root + " can't be read: permission denied, so Ledger can't read its settings"
	if err == nil || err.Error() != want || fixOf(err) != "mend or move .ledger.toml, then ledger setup again" {
		t.Errorf("CurrentSettings() error = %v, fixed by %q; want %q, fixed by mending it", err, fixOf(err), want)
	}
}

func TestSetUpReturnsAFaultItCantNameAsItIs(t *testing.T) {
	_, err := Project{Root: "no\x00root"}.SetUp()

	if !errors.Is(err, syscall.EINVAL) || fixOf(err) != "" {
		t.Errorf("SetUp() at a path the system refuses = %v, fixed by %q; want EINVAL as it is, with no fix", err, fixOf(err))
	}
}

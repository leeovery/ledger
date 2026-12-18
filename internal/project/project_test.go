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

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/record/recordtest"
	"github.com/leeovery/ledger/internal/settings"
)

// said is where the tests' entries were said: a heading of Lee's session
// file of 1 Dec, which newProject writes.
const said = `{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`

// lee is the one person of the projects these tests add to, at the keyboard.
const lee record.Person = "p4tq8n"

// leeAlone lists lee as the one person, as the people file does from
// format 7.
const leeAlone = "people = [\n  { id = \"p4tq8n\", name = \"Lee\" },\n]\n"

func TestOpenReadsTheProjectAtTheCheckoutsRoot(t *testing.T) {
	root := newPeopleProject(t, "format = 7\n", "people = [\n  { id = \"p4tq8n\", name = \"Dalia\" },\n]\ncontacts = [\n  { id = \"c7hw2d\", name = \"counsel\" },\n]\n")

	p, err := Open(t.Context(), repoAt(root), record.Format)

	people := p.Rules().People
	if err != nil || p.Root != root || !people.Has("p4tq8n") || people.Name("p4tq8n") != "Dalia" || people.Name("c7hw2d") != "counsel" {
		t.Errorf("Open() = %+v, %v; want the project at %s, Dalia among its people and counsel its contacts", p, err, root)
	}
}

func TestKeyboardIsTheMachinesPersonAsGitReadsIt(t *testing.T) {
	tests := []struct {
		name      string
		set       string // ledger.person as git reads it; "" for unset
		wantKnown bool
	}{
		{"one of the people", "p4tq8n", true},
		{"someone the project doesn't know", "p5zzzz", false},
		{"none set", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Open(t.Context(), repoAt(newPeopleProject(t, "format = 7\n", leeAlone)), record.Format)
			if err != nil {
				t.Fatal(err)
			}
			fake := gittest.New()
			if tt.set == "" {
				fake.Exit("config --show-scope --get ledger.person", 1)
			} else {
				fake.Stdout("config --show-scope --get ledger.person", "global\t"+tt.set+"\n")
			}

			got, known, err := p.Keyboard(t.Context(), fake)

			if err != nil || string(got) != tt.set || known != tt.wantKnown {
				t.Errorf("Keyboard() = %q, %v, %v; want %q, known %v", got, known, err, tt.set, tt.wantKnown)
			}
		})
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
		})
	}
}

func TestOpenSaysWhereGitHoldsSettingsTheWorkingTreeDoesnt(t *testing.T) {
	tests := []struct {
		name    string
		inHEAD  bool
		held    string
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repoAt(t.TempDir())
			repo.inHEAD, repo.held = tt.inHEAD, tt.held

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
		{"people in the settings", "format = 7\n[[people]]\nid = \"p4tq8n\"\nname = \"Lee\"\n", ".ledger.toml: people and contacts are listed in .ledger/people.toml from format 7, never here"},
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

	if err != nil || !ok || got.Rules().People.Has("Dalia") || !got.Pages().Holds("docs/a.md") || got.Root != p.Root {
		t.Errorf("As() = %+v, %v, %v; want the project at %s, by the tree's settings: no Dalia, and docs/a.md a page", got, ok, err, p.Root)
	}
}

func TestARecordBeforeFormat7HasNoPeopleUntilMigrated(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newProject(t, "format = 6\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")), record.Format)
	if err != nil {
		t.Fatal(err)
	}

	people := p.Rules().People

	if len(people.Persons()) != 0 || len(people.Contacts()) != 0 {
		t.Errorf("the people of a format 6 record = %v, contacts %v; want none: only the migration reads a record's people by name", people.Persons(), people.Contacts())
	}
}

func TestAsReadsThePeopleTheTreeHolds(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newPeopleProject(t, "format = 7\n", leeAlone)), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{
		settings.File:       {Data: []byte("format = 7\n")},
		settings.PeopleFile: {Data: []byte("people = [\n  { id = \"p7dxw2\", name = \"Dalia\" },\n]\n")},
	}

	got, ok, err := p.As(tree, "the index")

	if people := got.Rules().People; err != nil || !ok || people.Has(lee) || people.Name("p7dxw2") != "Dalia" || !got.Rules().WithRequired {
		t.Errorf("As() = %+v, %v, %v; want the tree's people, Dalia alone, and with required", got, ok, err)
	}
}

func TestAProjectWithNoPeopleFileListsNoOne(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newProject(t, "format = 7\n")), record.Format)

	if err != nil || len(p.Rules().People.Persons()) != 0 {
		t.Errorf("Open() with no people file = %v, people %v; want it open, with no one", err, p.Rules().People.Persons())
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

func TestSessionFilesAreThoseInTheLayoutByDayThenPersonAndTheRestApart(t *testing.T) {
	files := []string{
		Dir + "/product.md",
		SessionsDir + "/.DS_Store",
		SessionsDir + "/2026-12-01.md",
		SessionsDir + "/2026/.cache/01-p4tq8n.md",
		SessionsDir + "/2026/11/30-p4tq8n.md",
		SessionsDir + "/2026/12/.02-p4tq8n.md.swp",
		SessionsDir + "/2026/12/01-p4tq8n.md",
		SessionsDir + "/2026/12/01-p7dxw2.md",
		SessionsDir + "/2026/12/02-p4tq8n.md",
		SessionsDir + "/2026/12/notes.txt",
		SessionsDir + "/2026/13/01-p4tq8n.md",
	}

	got := SessionFiles(files)

	wantSessions := record.Sessions{
		{Day: "2026-11-30", Person: lee}, {Day: "2026-12-01", Person: lee}, {Day: "2026-12-01", Person: "p7dxw2"}, {Day: "2026-12-02", Person: lee},
	}
	wantOutside := []string{SessionsDir + "/2026-12-01.md", SessionsDir + "/2026/12/notes.txt", SessionsDir + "/2026/13/01-p4tq8n.md"}
	if !slices.Equal(got.Sessions, wantSessions) || !slices.Equal(got.Outside, wantOutside) {
		t.Errorf("SessionFiles() = %+v;\nwant sessions %+v, and outside %q, each dotfile passed over", got, wantSessions, wantOutside)
	}
}

func TestSessionFilesOfNoneAreNone(t *testing.T) {
	if got := SessionFiles(nil); len(got.Sessions)+len(got.Outside) != 0 {
		t.Errorf("SessionFiles() of no files = %+v; want none", got)
	}
}

func TestIsSessionIsAPathInTheLayout(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/sessions/2026/12/16-p4tq8n.md", true},
		{".ledger/sessions/2026-12-16.md", false},
		{"sessions/2026/12/16-p4tq8n.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := IsSession(tt.path); got != tt.want {
				t.Errorf("IsSession(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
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
	root := newPeopleProject(t, fmt.Sprintf("format = %d\n", record.Format), leeAlone)
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Open(t.Context(), repoAt(root), record.Format) // a second session in the checkout
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, session := range []Project{p, other, p, other} {
		adder := session.Adder(gittest.New(), fixedNow, recordtest.Numbered(t, filepath.Join(root, Dir, record.LogFile)), lee)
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
	root := newPeopleProject(t, fmt.Sprintf("format = %d\nfrozen = [\".ledger/history/\"]\n", record.Format), leeAlone)
	write(t, filepath.Join(root, ".ledger", "history", "old.md"), "# Old\n\n## Decision\n")
	write(t, filepath.Join(root, "src", "main.go"), "package main\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	input := `{"type":"decision","by":"Lee","said":"history/old.md#old/decision","area":"a","title":"t","text":"x",` +
		`"sources":["R6","R7"],"evidence":["../src/main.go","src/main.go"],"cites":[{"day":"2026-12-01","heading":"nowhere"}]}`

	_, err = p.Adder(gittest.New(), fixedNow, recordtest.Numbered(t, filepath.Join(root, Dir, record.LogFile)), lee).Add(t.Context(), []byte(input))

	want := `new entry: cites .ledger/sessions/2026/12/01-p4tq8n.md#nowhere, but .ledger/sessions/2026/12/01-p4tq8n.md has no heading "nowhere"; its headings are "1 Dec 2026" (1-dec-2026), "The iPad key" (the-ipad-key)` + "\n" +
		"new entry: evidence src/main.go is not in the working tree: a path in the record is read from .ledger/, so this names .ledger/src/main.go; " +
		"the repository's src/main.go is ../src/main.go from there\n" +
		"new entry: sources R7, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as 07-survey.md"
	if err == nil || err.Error() != want {
		t.Errorf("Add() error = %v,\nwant %s", err, want)
	}
}

// olderFormat is how Ledger refuses a record at format 1, to read it or
// write it, where it writes format 2.
const olderFormat = ".ledger.toml: the record is format 1, older than this Ledger, which writes format 2, so it neither reads nor writes it until it's migrated"

func TestARecordOfAnOlderFormatIsNeitherWrittenNorRead(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	p, err := Open(t.Context(), repoAt(root), 2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.Adder(gittest.New(), fixedNow, recordtest.Numbered(t, filepath.Join(root, Dir, record.LogFile)), lee).Add(t.Context(), []byte(decision))

	if fix := fixOf(err); err == nil || err.Error() != olderFormat || fix != migrateFix {
		t.Errorf("Add() error = %v, fix %q; want %q, fix %q", err, fix, olderFormat, migrateFix)
	}
	if err := p.Readable(Lock{}); err == nil || err.Error() != olderFormat || fixOf(err) != migrateFix {
		t.Errorf("Readable() = %v; want %q, fix %q", err, olderFormat, migrateFix)
	}
}

func TestARecordOfAnOlderFormatLockedHereIsReadAsFarAsItOpens(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newProject(t, "format = 1\nowner = \"Lee\"\n")), 2)
	if err != nil {
		t.Fatal(err)
	}

	err = p.Readable(Lock{File: LogPath, Line: 1, Key: "k7x2"})

	if err != nil {
		t.Errorf("Readable() of an older record locked here = %v, want nil: a machine that can't open it can't migrate it", err)
	}
}

func TestARecordAtTheFormatThisLedgerWritesIsReadable(t *testing.T) {
	p, err := Open(t.Context(), repoAt(newProject(t, "format = 2\nowner = \"Lee\"\n")), 2)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.Readable(Lock{}); err != nil {
		t.Errorf("Readable() = %v, want nil", err)
	}
}

// migrateFix is the fix a writer gives for a record at an older format.
const migrateFix = "run ledger migrate now, do the steps it prints, and commit, then run this command again"

// migrationWaitsText is how a machine on which an older record is locked
// gets access, as AccessFix words it.
const migrationWaitsText = "its migration waits on someone with access: once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access"

func TestOlderIsAFormatReadBelowTheOneWrittenAndSetsHowALockedMachineGetsAccess(t *testing.T) {
	tests := []struct {
		name   string
		format int
		older  bool
		fix    string
	}{
		{"an older record", 1, true, migrationWaitsText},
		{"a record at this Ledger's format", 2, false, access.GetAccess},
		{"a newer record", 3, false, access.GetAccess},
		{"a format not read", 0, false, access.GetAccess},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, fix := Older(tt.format, 2), (AccessFix{Older: Older(tt.format, 2)}).Fix(); got != tt.older || fix != tt.fix {
				t.Errorf("Older(%d, 2) = %t, its AccessFix %q; want %t, %q", tt.format, got, fix, tt.older, tt.fix)
			}
		})
	}
}

func TestARecordMigratesHereOnlyWhereItIsOlderAndOpenOnThisMachine(t *testing.T) {
	locked := Lock{File: LogPath, Line: 1, Key: "k7x2"}
	tests := []struct {
		name   string
		format int
		lock   Lock
		want   bool
	}{
		{"older, open here", 1, Lock{}, true},
		{"older, locked here", 1, locked, false},
		{"at this Ledger's format", 2, Lock{}, false},
		{"a format not read", 0, Lock{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MigratesHere(tt.format, 2, tt.lock); got != tt.want {
				t.Errorf("MigratesHere(%d, 2, %+v) = %t, want %t", tt.format, tt.lock, got, tt.want)
			}
		})
	}
}

func TestOlderHookNoticeSaysToMigrateWithNothingToRunAgain(t *testing.T) {
	tests := []struct {
		name   string
		format int
		want   string
	}{
		{"an older record", 1, "the record is format 1, older than this Ledger, which writes format 2: run ledger migrate now, do the steps it prints, and commit"},
		{"a record at this Ledger's format", 2, ""},
		{"a format not read", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OlderHookNotice(tt.format, 2); got != tt.want {
				t.Errorf("OlderHookNotice(%d, 2) = %q, want %q", tt.format, got, tt.want)
			}
		})
	}
}

func TestOlderCommitNoticeSaysTheCommitIsRefused(t *testing.T) {
	tests := []struct {
		name   string
		format int
		want   string
	}{
		{"an older record", 1, "the record is format 1, older than this Ledger, which writes format 2, so the commit is refused: run ledger migrate now, do the steps it prints, and commit"},
		{"a record at this Ledger's format", 2, ""},
		{"a format not read", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OlderCommitNotice(tt.format, 2); got != tt.want {
				t.Errorf("OlderCommitNotice(%d, 2) = %q, want %q", tt.format, got, tt.want)
			}
		})
	}
}

func TestOlderLockedNoticeSaysTheMigrationWaitsOnSomeoneWithAccess(t *testing.T) {
	tests := []struct {
		name   string
		format int
		want   string
	}{
		{"an older record", 1, "the record is format 1, older than this Ledger, which writes format 2, and locked on this machine, so " + migrationWaitsText},
		{"a record at this Ledger's format", 2, ""},
		{"a format not read", 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := OlderLockedNotice(tt.format, 2); got != tt.want {
				t.Errorf("OlderLockedNotice(%d, 2) = %q, want %q", tt.format, got, tt.want)
			}
		})
	}
}

func TestAnOlderRecordLockedHereIsWritableOnlyOnceSomeoneWithAccessMigratesIt(t *testing.T) {
	locked := Lock{File: LogPath, Line: 1, Key: "k7x2"}
	tests := []struct {
		name    string
		format  int
		lock    Lock
		want    string
		wantFix string
	}{
		{"older, locked here", 1, locked, ".ledger.toml: the record is format 1, older than this Ledger, which writes format 2, and locked on this machine, which can't migrate it", migrationWaitsText},
		{"older, open here", 1, Lock{}, olderFormat, migrateFix},
		{"at this Ledger's format, locked here", 2, locked, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Open(t.Context(), repoAt(newProject(t, fmt.Sprintf("format = %d\nowner = \"Lee\"\n", tt.format))), 2)
			if err != nil {
				t.Fatal(err)
			}

			err = p.WritableHere(tt.lock)

			var got string
			if err != nil {
				got = err.Error()
			}
			if got != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("WritableHere() = %v, fix %q; want %q, fix %q", err, fixOf(err), tt.want, tt.wantFix)
			}
		})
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
			if !ok || err.Error() != newerFormat || fixOf(err) != "upgrade Ledger" || newer.Format != 2 {
				t.Errorf("Open() error = %v; want %q, fix upgrade Ledger", err, newerFormat)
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
			want:    olderFormat,
			wantFix: migrateFix,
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
		{"put back to an older format since the project was opened", "format = 1", migrateFix},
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
		{"specs/built/first.md", true},
		{"specs/first.md", false},
		{"history.md", false},
		{"older.md", false},
		{"sessions/2026/12/01-p4tq8n.md", false},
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

func TestSharedReportsAreTheNumbersTwoOrMoreReportFilesHave(t *testing.T) {
	files := []string{
		".ledger/research/07-survey.md",
		".ledger/research/06-willow.md",
		".ledger/research/12-b.md",
		".ledger/research/006-alder.md",
		".ledger/research/12-a.md",
		".ledger/research/notes.md",
		".ledger/research/09-folder/09-inside.md",
		".ledger/research/09-other.md",
		"docs/07-survey.md",
	}

	got := SharedReports(files)

	want := []SharedReport{
		{ID: "R6", Files: []string{".ledger/research/006-alder.md", ".ledger/research/06-willow.md"}},
		{ID: "R12", Files: []string{".ledger/research/12-a.md", ".ledger/research/12-b.md"}},
	}
	if !slices.EqualFunc(got, want, func(a, b SharedReport) bool { return a.ID == b.ID && slices.Equal(a.Files, b.Files) }) {
		t.Errorf("SharedReports() = %+v, want %+v", got, want)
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
const decision = `{"type":"decision","by":"Lee","said":` + said + `,"area":"a","title":"t","text":"x"}`

func fixedNow() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) }

// newProject is a repository set up for Ledger with these settings: an
// empty record, a session file and research report R6.
func newProject(t *testing.T, settings string) string {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), settings)
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026", "12", "01-p4tq8n.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	write(t, filepath.Join(root, ".ledger", "research", "06-willow.md"), "report\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// newPeopleProject is a project as newProject makes it, whose people file
// lists people.
func newPeopleProject(t *testing.T, settings, people string) string {
	t.Helper()
	root := newProject(t, settings)
	write(t, filepath.Join(root, ".ledger", "people.toml"), people)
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
// them.
type fakeRepo struct {
	checkout git.Checkout
	err      error
	inHEAD   bool
	held     string
	heldErr  error
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

func (f fakeRepo) Holds(_ context.Context, rev, path string) (bool, error) {
	if rev != "HEAD" || path != settings.File {
		return false, fmt.Errorf("asked whether %s holds %s", rev, path)
	}
	return f.inHEAD, f.heldErr
}

func (f fakeRepo) BranchHolding(_ context.Context, path string) (string, bool, error) {
	if path != settings.File {
		return "", false, fmt.Errorf("asked which branch holds %s", path)
	}
	return f.held, f.held != "", f.heldErr
}

func repoAt(root string) fakeRepo {
	return fakeRepo{checkout: git.Checkout{TopLevel: root, CommonDir: filepath.Join(root, ".git")}}
}

func TestSessionFileIsItsPathFromTheRoot(t *testing.T) {
	if got, want := SessionFile(record.Session{Day: "2026-12-11", Person: lee}), ".ledger/sessions/2026/12/11-p4tq8n.md"; got != want {
		t.Errorf("SessionFile(Lee's of 11 Dec) = %q, want %q", got, want)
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

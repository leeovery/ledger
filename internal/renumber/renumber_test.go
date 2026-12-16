package renumber_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
)

// checkout is git finding the checkout at root, holding settings nowhere
// else.
type checkout struct{ root string }

func (c checkout) Locate(context.Context) (git.Checkout, error) {
	return git.Checkout{TopLevel: c.root, CommonDir: filepath.Join(c.root, ".git")}, nil
}

func (checkout) Holds(context.Context, string, string) (bool, error) { return false, nil }

func (checkout) BranchHolding(context.Context, string) (string, bool, error) { return "", false, nil }

// projectOf is the project whose settings are toml, in a folder of its own.
func projectOf(t *testing.T, toml string) project.Project {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".ledger.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), checkout{root: root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const commit = "1111111111111111111111111111111111111111"

func TestTextAtReadsOnlyTheSettingsTheLogTheSessionFilesAndThePages(t *testing.T) {
	p := projectOf(t, "format = 1\nowner = \"Lee\"\npages = [\"*.md\"]\n")
	root := p.Root
	fake := gittest.New().Tree(commit, map[string]string{
		".ledger.toml":                   "format = 1\n",
		project.LogPath:                  "log\n",
		".ledger/sessions/2026-12-01.md": "# 1 Dec\n",
		"README.md":                      "readme\n",
		"src/main.go":                    "package main\n",
		"docs/notes.md":                  "notes\n",
	})

	tree, err := renumber.TextAt(t.Context(), git.Repo{Runner: fake, Dir: root}, nil, p, commit)
	if err != nil {
		t.Fatal(err)
	}

	var read []string
	for _, f := range tree.Files() {
		if _, err := tree.ReadFile(f); err == nil {
			read = append(read, f)
		}
	}
	if want := []string{".ledger.toml", project.LogPath, ".ledger/sessions/2026-12-01.md", "README.md"}; !slices.Equal(slices.Sorted(slices.Values(read)), slices.Sorted(slices.Values(want))) {
		t.Errorf("TextAt() read %q, want the settings, the log, the session file and the page alone, %q", read, want)
	}
}

// fakeKeys opens a tree by upper-casing each file it read, noting the
// commit it was read at, and says a line stayed sealed at locked. It reads
// no file on disk.
type fakeKeys struct {
	asked  []string
	locked project.Lock
}

func (k *fakeKeys) OpenTree(_ context.Context, commit string, t git.Tree) (git.Tree, project.Lock, error) {
	k.asked = append(k.asked, commit)
	opened, err := t.Map(func(_ string, data []byte) ([]byte, error) { return bytes.ToUpper(data), nil })
	return opened, k.locked, err
}

func (*fakeKeys) OpenFile(context.Context, string, []byte) ([]byte, project.Lock, error) {
	return nil, project.Lock{}, errors.New("a file on disk was opened")
}

const encrypted = "format = 5\nowner = \"Lee\"\nencrypt = true\n"

func TestTextAtOpensAnEncryptedRecordWithTheKeysOfItsCommit(t *testing.T) {
	p := projectOf(t, encrypted)
	fake := gittest.New().Tree(commit, map[string]string{project.LogPath: "log\n"})
	keys := &fakeKeys{}

	tree, err := renumber.TextAt(t.Context(), git.Repo{Runner: fake, Dir: p.Root}, keys, p, commit)

	if got, readErr := tree.ReadFile(project.LogPath); err != nil || readErr != nil || string(got) != "LOG\n" || !slices.Equal(keys.asked, []string{commit}) {
		t.Errorf("TextAt() = log %q, %v, %v, asking the keys of %q; want it opened with %s's keys", got, err, readErr, keys.asked, commit)
	}
}

func TestTextAtRefusesARecordLockedOnThisMachine(t *testing.T) {
	p := projectOf(t, encrypted)
	fake := gittest.New().Tree(commit, map[string]string{project.LogPath: "log\n"})

	lock := project.Lock{File: project.LogPath, Line: 3, Key: "0badc0de"}

	_, err := renumber.TextAt(t.Context(), git.Repo{Runner: fake, Dir: p.Root}, &fakeKeys{locked: lock}, p, commit)

	want := "the record is locked on this machine, so renumber can't read what git holds of it: .ledger/record.jsonl:3 is sealed with key 0badc0de, which no key here opens"
	if locked, ok := errors.AsType[*renumber.LockedError](err); !ok || locked.Lock != lock || err.Error() != want {
		t.Errorf("TextAt() of a record locked here error = %v; want a *LockedError, %q", err, want)
	}
}

func TestTextAtOpensACommitWhoseOwnSettingsEncryptThoughTheProjectNoLongerDoes(t *testing.T) {
	p := projectOf(t, "format = 5\nowner = \"Lee\"\n")
	fake := gittest.New().Tree(commit, map[string]string{".ledger.toml": encrypted, project.LogPath: "log\n"})
	keys := &fakeKeys{}

	tree, err := renumber.TextAt(t.Context(), git.Repo{Runner: fake, Dir: p.Root}, keys, p, commit)

	if got, readErr := tree.ReadFile(project.LogPath); err != nil || readErr != nil || string(got) != "LOG\n" || !slices.Equal(keys.asked, []string{commit}) {
		t.Errorf("TextAt() = log %q, %v, %v, asking the keys of %q; want it opened with %s's keys", got, err, readErr, keys.asked, commit)
	}
}

package project

import (
	"context"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/settings"
)

// fakeOpener notes each commit it was asked to open a tree of, and says a
// line stayed sealed where locked is set.
type fakeOpener struct {
	asked  []string
	locked bool
}

func (f *fakeOpener) OpenTree(_ context.Context, commit string, t git.Tree) (git.Tree, bool, error) {
	f.asked = append(f.asked, commit)
	return t, f.locked, nil
}

func TestOpenedAsksTheKeysOfAProjectThatKeepsItsRecordEncrypted(t *testing.T) {
	keys := &fakeOpener{locked: true}
	p := Project{Settings: settings.Settings{Encrypt: true}}

	_, locked, err := p.Opened(t.Context(), keys, "c0ffee", git.Tree{})

	if err != nil || !locked || !slices.Equal(keys.asked, []string{"c0ffee"}) {
		t.Errorf("Opened() of an encrypted record = locked %v, %v, asking the keys of %q; want what the keys say of c0ffee", locked, err, keys.asked)
	}
}

func TestOpenedNeverAsksTheKeysOfAProjectThatDoesntEncrypt(t *testing.T) {
	keys := &fakeOpener{locked: true}
	p := Project{Settings: settings.Settings{}}

	_, locked, err := p.Opened(t.Context(), keys, "c0ffee", git.Tree{})

	if err != nil || locked || len(keys.asked) != 0 {
		t.Errorf("Opened() of a plain record = locked %v, %v, asking the keys of %q; want it as git holds it, never locked, the keys never asked", locked, err, keys.asked)
	}
}

// treeHolding is a commit's tree holding files, read whole.
func treeHolding(t *testing.T, files map[string]string) git.Tree {
	t.Helper()
	const commit = "c0ffee"
	tree, err := git.Repo{Runner: gittest.New().Tree(commit, files)}.CommitTree(t.Context(), commit, []string{"."}, func(string) bool { return true })
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}
	return tree
}

func TestOpenedAsksTheKeysOfATreeWhoseOwnSettingsEncryptAndSaysWhereItStaysLocked(t *testing.T) {
	keys := &fakeOpener{locked: true}
	turnedOff := Project{Settings: settings.Settings{}}
	tree := treeHolding(t, map[string]string{settings.File: "format = 4\nowner = \"Lee\"\nencrypt = true\n"})

	_, locked, err := turnedOff.Opened(t.Context(), keys, "c0ffee", tree)

	if err != nil || !locked || !slices.Equal(keys.asked, []string{"c0ffee"}) {
		t.Errorf("Opened() of a commit encrypted, by a project that no longer is = locked %v, %v, asking the keys of %q; "+
			"want it opened with c0ffee's keys, and locked where the keys leave a line sealed", locked, err, keys.asked)
	}
}

func TestOpenedNeverAsksTheKeysOfATreeWhoseOwnSettingsDontEncrypt(t *testing.T) {
	keys := &fakeOpener{}
	tree := treeHolding(t, map[string]string{settings.File: "format = 4\nowner = \"Lee\"\nencrypt = false\n"})

	_, _, err := Project{}.Opened(t.Context(), keys, "c0ffee", tree)

	if err != nil || len(keys.asked) != 0 {
		t.Errorf("Opened() of a plain commit = %v, asking the keys of %q; want them never asked", err, keys.asked)
	}
}

package project

import (
	"context"
	"io/fs"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/settings"
)

// Opener opens what a machine's keys open of the record in a tree read out
// of git.
type Opener interface {
	// OpenTree is t, read out of git at commit, "" for the index, with each
	// line of the record a key on the machine opens, opened; and whether a
	// line of it stayed sealed, as none of them opens it.
	OpenTree(ctx context.Context, commit string, t git.Tree) (git.Tree, bool, error)
}

// Opened is t, read out of git at commit, "" for the index, as p reads it.
// Where p keeps its record encrypted, or the settings t holds say the record
// was kept encrypted at commit, as before encryption was turned off, each
// line of the record keys opens is opened. Where p keeps its record
// encrypted, it reports whether a line of it stayed sealed: the record is
// locked on this machine. Elsewhere it is t as git holds it, never locked,
// and keys are never asked.
func (p Project) Opened(ctx context.Context, keys Opener, commit string, t git.Tree) (git.Tree, bool, error) {
	if !p.Settings.Encrypt && !encryptedIn(t) {
		return t, false, nil
	}
	opened, sealed, err := keys.OpenTree(ctx, commit, t)
	return opened, sealed && p.Settings.Encrypt, err
}

// encryptedIn reports whether the settings tree holds, where it holds and
// read them, keep the record encrypted.
func encryptedIn(tree fs.FS) bool {
	text, err := fs.ReadFile(tree, settings.File)
	if err != nil {
		return false
	}
	on, _ := settings.EncryptOf(text)
	return on
}

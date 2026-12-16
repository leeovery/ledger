package unlock

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// OpenTree is t, read out of git at commit, "" for the index, with each line
// of its files under .ledger/ that a key on the machine opens, opened, the
// keys found as Opening finds them for each file; and where a line of one
// stayed sealed, as no key on the machine opens it, the first such, of the
// files in order. A file holding no sealed line is left as it is, so a tree
// of plain files reads no keys and asks git nothing.
func (k *Keyring) OpenTree(ctx context.Context, commit string, t git.Tree) (git.Tree, project.Lock, error) {
	var first project.Lock
	opened, err := t.Map(func(p string, data []byte) ([]byte, error) {
		if !strings.HasPrefix(p, record.Dir+"/") {
			return data, nil
		}
		plain, lock, err := k.open(ctx, commit, p, data)
		if !first.Locked() {
			first = lock
		}
		return plain, err
	})
	return opened, first, err
}

// OpenFile is stored, the text of the record's file at path as it is on
// disk, with each line a key on the machine opens, opened, the keys found as
// Opening finds them for the index; and where a line stayed sealed, the
// first such. A file holding no sealed line is left as it is, reading no
// keys.
func (k *Keyring) OpenFile(ctx context.Context, path string, stored []byte) ([]byte, project.Lock, error) {
	return k.open(ctx, "", path, stored)
}

// open is OpenFile, the keys found for commit.
func (k *Keyring) open(ctx context.Context, commit, path string, stored []byte) ([]byte, project.Lock, error) {
	if !crypt.Sealed(stored) {
		return stored, project.Lock{}, nil
	}
	ring, err := k.Opening(ctx, commit, stored)
	if err != nil {
		return nil, project.Lock{}, fmt.Errorf("open %s: %w", path, err)
	}
	plain, left, _ := ring.Opened(stored)
	return plain, project.Lock{File: path, Left: left}, nil
}

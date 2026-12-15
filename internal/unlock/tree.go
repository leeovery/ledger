package unlock

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/record"
)

// OpenTree is t, read out of git at commit, "" for the index, with each line
// of its files under .ledger/ that a key on the machine opens, opened, the
// keys found as Opening finds them for each file; and whether a line of one
// stayed sealed, as no key on the machine opens it. A file holding no sealed
// line is left as it is, so a tree of plain files reads no keys and asks git
// nothing.
func (k *Keyring) OpenTree(ctx context.Context, commit string, t git.Tree) (git.Tree, bool, error) {
	sealed := false
	opened, err := t.Map(func(p string, data []byte) ([]byte, error) {
		if !strings.HasPrefix(p, record.Dir+"/") || !crypt.Sealed(data) {
			return data, nil
		}
		ring, err := k.Opening(ctx, commit, data)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", p, err)
		}
		plain := ring.Open(data)
		sealed = sealed || crypt.Sealed(plain)
		return plain, nil
	})
	return opened, sealed, err
}

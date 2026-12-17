package github

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/leeovery/ledger/internal/project"
)

// Keyless reports whether p holds a workflow Ledger wrote, and lists no
// service GitHub checks that isn't removed: a check set up while the record
// was plain, which reads no entries once it is encrypted, until ledger
// github on gives it a key.
func Keyless(p project.Project) (bool, error) {
	text, err := os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(WorkflowPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !bytes.HasPrefix(text, []byte(marker)) {
		return false, err
	}
	s, listed := p.Rules().People.ServiceOf(ServiceName)
	return !listed || s.HasLeft(), nil
}

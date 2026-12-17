package github

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
)

// Repinner keeps the workflow installing this Ledger, so the check on
// GitHub reads the format the record is at.
type Repinner struct {
	Git git.Runner
	// Version is this Ledger's.
	Version string
}

// Repin rewrites the version of Ledger the workflow in p installs to this
// Ledger's, and stages it, reporting whether it did: not where p has no
// workflow Ledger wrote, or one installing this Ledger already. It refuses,
// writing nothing, where this Ledger is a development build, which no
// workflow can install.
func (r Repinner) Repin(ctx context.Context, p project.Project) (bool, error) {
	at := filepath.Join(p.Root, filepath.FromSlash(WorkflowPath))
	text, err := os.ReadFile(at)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	pinned, changed := Repin(text, r.Version)
	switch {
	case !changed:
		return false, nil
	case !Released(r.Version):
		return false, fmt.Errorf("this Ledger is a development build, version %s, which the check on GitHub can't install, so %s is left as it is", r.Version, WorkflowPath)
	}
	if err := atomicfile.Write(at, pinned, atomicfile.PermOf(at)); err != nil {
		return false, err
	}
	if err := p.Git(r.Git).Stage(ctx, []string{WorkflowPath}); err != nil {
		return true, fmt.Errorf("stage %s: %w", WorkflowPath, err)
	}
	return true, nil
}

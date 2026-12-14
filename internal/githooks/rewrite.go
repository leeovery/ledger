package githooks

import (
	"context"
	"os"
	"path/filepath"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
)

// RewriteOlder rewrites Ledger's hooks an older Ledger wrote in git's own
// hooks folder of the repository whose checkout's root is repo.Dir, as
// Place.rewriteOlder says, and gives each it rewrote, as shown.
func RewriteOlder(ctx context.Context, repo git.Repo) ([]string, error) {
	p, err := locateDir(ctx, repo)
	if err != nil {
		return nil, err
	}
	return p.rewriteOlder()
}

// rewriteOlder rewrites each of Ledger's hooks here, as an older Ledger
// wrote it and git can run it, in the current form, which passes with a
// warning where its ledger is gone: calling the same ledger, and running
// Git LFS's where it did. It rewrites them together, or, failing before any
// is in place, none; and none where the hooks are the project's own, in a
// folder core.hooksPath names. A hook running as it is replaced is safe:
// the older form hands git's call to ledger on its second line, and the
// rename makes a new file.
func (p Place) rewriteOlder() ([]string, error) {
	if !p.Ledgers() || p.Dir == "" {
		return nil, nil
	}
	var files []atomicfile.File
	var shown []string
	for _, name := range Names() {
		path := filepath.Join(p.Dir, name)
		call, ok := olderAt(name, path)
		if !ok {
			continue
		}
		current := Call{Binary: call.Binary, LFS: call.LFS}
		files = append(files, atomicfile.File{Path: path, Data: []byte(current.Script(name)), Perm: Perm})
		shown = append(shown, p.Shown(path))
	}
	if err := atomicfile.WriteAll(files); err != nil {
		return nil, err
	}
	return shown, nil
}

// olderAt is the call the hook of the name at path makes, where it is
// Ledger's as an older Ledger wrote it, and git can run it. One git can't
// run is left for init, which the report of it names.
func olderAt(name, path string) (Call, bool) {
	script, err := os.ReadFile(path)
	if err != nil {
		return Call{}, false
	}
	call, ok := ParseHook(name, script)
	return call, ok && call.Older && Runnable(path)
}

// RewroteNotice is what ledger hook says of Ledger's hooks it rewrote, as
// shown: "" where it rewrote none.
func RewroteNotice(shown []string) string {
	if len(shown) == 0 {
		return ""
	}
	return "rewrote " + andList(shown) + " in the current form, which passes with a warning once ledger is uninstalled"
}

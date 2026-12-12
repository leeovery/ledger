package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// A repository holding .ledger.toml is set up, so an init that fails while
// putting files in place, before it, leaves one init can run on again.
func TestPlanPutsTheSettingsInPlaceLast(t *testing.T) {
	root := t.TempDir()
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Exit("config --get core.hooksPath", 1).
		Stdout("rev-parse --path-format=absolute --git-path hooks", filepath.Join(root, ".git", "hooks")+"\n")
	proj, err := project.Locate(t.Context(), git.Repo{Runner: fake}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	p, err := planFor(t.Context(), proj.Git(fake), proj, "Lee", binary{path: "/opt/homebrew/bin/ledger"})
	if err != nil {
		t.Fatalf("planFor() error = %v", err)
	}

	writes := p.writes()
	if last := writes[len(writes)-1].Path; last != filepath.Join(root, ".ledger.toml") {
		t.Errorf("planFor() puts %s in place last, want .ledger.toml", last)
	}
	if _, err := os.Stat(filepath.Join(root, ".ledger.toml")); err == nil {
		t.Errorf("planFor() wrote .ledger.toml, want nothing written while planning")
	}
}

// A fault no plan can foresee, such as a folder's permissions changed
// between planning and writing, leaves nothing written.
func TestPlanThatFailsWhileWritingLeavesNothingWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, which writes whatever the permissions say")
	}
	root := t.TempDir()
	claude := filepath.Join(root, ".claude")
	for _, dir := range []string{claude, filepath.Join(root, ".git")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(claude, "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Exit("config --get core.hooksPath", 1).
		Stdout("rev-parse --path-format=absolute --git-path hooks", filepath.Join(root, ".git", "hooks")+"\n")
	proj, err := project.Locate(t.Context(), git.Repo{Runner: fake}, record.Format)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planFor(t.Context(), proj.Git(fake), proj, "Lee", binary{path: "/opt/homebrew/bin/ledger"})
	if err != nil {
		t.Fatalf("planFor() error = %v", err)
	}
	if err := os.Chmod(claude, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(claude, 0o755) })

	err = p.write()

	if err == nil || !strings.HasSuffix(err.Error(), "nothing was changed") {
		t.Errorf("write() error = %v, want a failure that changed nothing", err)
	}
	for _, name := range []string{".ledger", ".ledger.toml", ".git/hooks", "CLAUDE.md"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("write() failed, but %s is there: %v", name, err)
		}
	}
}

func TestUnwritableGivesAReadOnlyVolumeItsOwnWords(t *testing.T) {
	err := unwritable(".git/hooks", &fs.PathError{Op: "access", Path: "/x/.git/hooks", Err: syscall.EROFS})

	want := ".git/hooks is on a volume mounted read-only, so init can't write in it, and wrote nothing"
	const fix = "mount the volume .git/hooks is on so it can be written, then ledger setup again"
	refused, ok := errors.AsType[*refusedError](err)
	if !ok || refused.Error() != want || refused.Fix() != fix {
		t.Errorf("unwritable(EROFS) = %#v; want %q, fix %q", err, want, fix)
	}
}

//go:build integration

package git_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/git"
)

// lsStage is what the index holds under paths in repo, as git ls-files
// --stage lists it.
func lsStage(t *testing.T, repo string, paths ...string) string {
	t.Helper()
	res, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: append([]string{"ls-files", "--stage", "--"}, paths...)})
	if err != nil {
		t.Fatalf("git ls-files --stage in %s: %v", repo, err)
	}
	return string(res.Stdout)
}

func TestRestoreIndexPutsBackWhatTheIndexHeldUnderItsPathsAlone(t *testing.T) {
	repo := realRepo(t)
	writeFile(t, filepath.Join(repo, "notes", "changed.txt"), "before\n")
	writeFile(t, filepath.Join(repo, "notes", "deleted.txt"), "kept\n")
	writeFile(t, filepath.Join(repo, "notes", "staged.txt"), "staged, not committed\n")
	writeFile(t, filepath.Join(repo, "other.txt"), "other\n")
	runGit(t, repo, "add", "notes/changed.txt", "notes/deleted.txt", "other.txt")
	runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
	runGit(t, repo, "add", "notes/staged.txt")
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	before := lsStage(t, repo, "notes")
	saved, err := r.SaveIndex(t.Context(), []string{"notes"})
	if err != nil {
		t.Fatalf("SaveIndex(notes) error = %v", err)
	}
	writeFile(t, filepath.Join(repo, "notes", "changed.txt"), "after\n")
	writeFile(t, filepath.Join(repo, "notes", "new.txt"), "new\n")
	if err := os.Remove(filepath.Join(repo, "notes", "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "other.txt"), "other, changed\n")
	runGit(t, repo, "add", "-A")
	otherStaged := lsStage(t, repo, "other.txt")

	if err := r.RestoreIndex(t.Context(), saved); err != nil {
		t.Fatalf("RestoreIndex() error = %v", err)
	}

	if got := lsStage(t, repo, "notes"); got != before {
		t.Errorf("the index after RestoreIndex() lists notes as\n%s\nwant it as before\n%s", got, before)
	}
	if got := lsStage(t, repo, "other.txt"); got != otherStaged {
		t.Errorf("the index after RestoreIndex() lists other.txt as %q, want it left as staged after, %q", got, otherStaged)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "notes", "changed.txt")); err != nil || string(data) != "after\n" {
		t.Errorf("notes/changed.txt after RestoreIndex() reads %q, %v; want it left as on disk", data, err)
	}
}

func TestRestoreIndexPutsBackAConflictsStages(t *testing.T) {
	repo := realRepo(t)
	commit := func(text string) {
		writeFile(t, filepath.Join(repo, "notes", "a.txt"), text)
		runGit(t, repo, "add", "notes")
		runGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", text)
	}
	commit("base\n")
	runGit(t, repo, "checkout", "-q", "-b", "side")
	commit("side\n")
	runGit(t, repo, "checkout", "-q", "main")
	commit("main\n")
	if _, err := (git.Exec{}).Run(t.Context(), git.Command{Dir: repo, Args: []string{"-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "side"}}); err == nil {
		t.Fatal("git merge side succeeded, want a conflict")
	}
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	before := lsStage(t, repo)
	saved, err := r.SaveIndex(t.Context(), []string{"notes"})
	if err != nil {
		t.Fatalf("SaveIndex(notes) error = %v", err)
	}
	runGit(t, repo, "add", "notes")

	if err := r.RestoreIndex(t.Context(), saved); err != nil {
		t.Fatalf("RestoreIndex() error = %v", err)
	}

	if got := lsStage(t, repo); got != before {
		t.Errorf("the index after RestoreIndex() lists\n%s\nwant the conflict's stages again\n%s", got, before)
	}
}

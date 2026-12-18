//go:build integration

package git_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
)

// A migration that rewrites every line of a file, and adds one, is blamed
// past: each line it rewrote goes back to the commit that first held it,
// and the line it added, like none before it, stays its own.
func TestLineCommitsBlamePastACommitThatRewroteEachLine(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	log := filepath.Join(repo, "log")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 6\n")
	writeFile(t, log, "Sarah Collins chose the key\nJames Carter read the key\n")
	commitAll(t, repo, "one")
	one := commitOf(t, r, "HEAD")
	writeFile(t, log, "Sarah Collins chose the key\nJames Carter read the key\nMargaret Ellis kept the key\n")
	commitAll(t, repo, "two")
	two := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 7\n")
	writeFile(t, log, "p1 chose the key\np2 read the key\np3 kept the key\n0 1 2 3\n")
	commitAll(t, repo, "migrate")
	migrated := commitOf(t, r, "HEAD")
	writeFile(t, filepath.Join(repo, ".ledger.toml"), "format = 7\nencrypt = true\n")
	commitAll(t, repo, "encrypt")
	encrypted := commitOf(t, r, "HEAD")

	edits, err := r.Edits(t.Context(), []string{"HEAD"}, ".ledger.toml")

	wantEdits := []git.Edit{
		{Commit: encrypted, Parents: []string{migrated}, Added: []string{"encrypt = true"}},
		{Commit: migrated, Parents: []string{two}, Removed: []string{"format = 6"}, Added: []string{"format = 7"}},
		{Commit: one, Parents: []string{}, Added: []string{"format = 6"}},
	}
	if err != nil || !reflect.DeepEqual(edits, wantEdits) {
		t.Errorf("Edits(HEAD, .ledger.toml) = %+v, %v; want %+v", edits, err, wantEdits)
	}
	if got, err := r.LineCommits(t.Context(), "HEAD", "log", nil); err != nil || !slices.Equal(got, slices.Repeat([]string{migrated}, 4)) {
		t.Errorf("LineCommits(HEAD, log) = %q, %v; want each line the migration's, %s", got, err, migrated)
	}
	got, err := r.LineCommits(t.Context(), "HEAD", "log", []string{migrated})
	if want := []string{one, one, two, migrated}; err != nil || !slices.Equal(got, want) {
		t.Errorf("LineCommits(HEAD, log, past the migration) = %q, %v; want %q", got, err, want)
	}
}

// A file excluded is one git add -A passes over, by a rule nothing commits,
// written once however often it is asked.
func TestExcludeKeepsAFileOutOfWhatGitAdds(t *testing.T) {
	repo := realRepo(t)
	r := git.Repo{Runner: git.Exec{}, Dir: repo}
	writeFile(t, filepath.Join(repo, ".ledger/migrate-9.toml"), "# a worksheet\n")
	writeFile(t, filepath.Join(repo, ".ledger/record.jsonl"), "{}\n")

	for range 2 {
		if err := r.Exclude(t.Context(), ".ledger/migrate-9.toml"); err != nil {
			t.Fatalf("Exclude(.ledger/migrate-9.toml) error = %v", err)
		}
	}
	runGit(t, repo, "add", "-A")

	if got, err := r.Staged(t.Context(), []string{".ledger"}); err != nil || !slices.Equal(got, []string{".ledger/record.jsonl"}) {
		t.Errorf("git add -A staged %q, %v; want the log alone", got, err)
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil || strings.Count(string(exclude), "/.ledger/migrate-9.toml\n") != 1 {
		t.Errorf("info/exclude reads %q, %v; want the rule once", exclude, err)
	}
	if err := r.Unexclude(t.Context(), ".ledger/migrate-9.toml"); err != nil {
		t.Fatalf("Unexclude(.ledger/migrate-9.toml) error = %v", err)
	}
	if now, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude")); err != nil || string(now) != strings.Replace(string(exclude), "/.ledger/migrate-9.toml\n", "", 1) {
		t.Errorf("info/exclude once the rule is taken out reads %q, %v; want the file as git wrote it", now, err)
	}
}

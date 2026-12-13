package migrate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/settings"
)

// WriteAll puts files in place in order, so the settings, last, change only
// once every other file has, and a file moved is at its new path before its
// old one goes.
func TestChangedWritesTheFilesThatDifferThenRemovesThoseGoneThenTheSettingsLast(t *testing.T) {
	root := t.TempDir()
	before := Texts{
		".ledger/record.jsonl": []byte("a\n"), ".ledger/product.md": []byte("# P\n"), "CLAUDE.md": []byte("same\n"),
		".ledger/plan.md": []byte("# Plan\n"), settings.File: []byte("format = 1\nowner = \"Lee\"\n"),
	}
	after := Texts{
		".ledger/record.jsonl": []byte("b\n"), ".ledger/product.md": []byte("# Q\n"), "CLAUDE.md": []byte("same\n"),
		".ledger/now.md": []byte("# Plan\n"), settings.File: []byte("format = 2\nowner = \"Lee\"\n"),
	}

	files := changed(root, before, migrated{texts: after, movedFrom: map[string]string{".ledger/now.md": ".ledger/plan.md"}})

	type step struct {
		path   string
		remove bool
	}
	var got []step
	for _, f := range files {
		got = append(got, step{f.Path, f.Remove})
	}
	want := []step{
		{filepath.Join(root, ".ledger", "now.md"), false},
		{filepath.Join(root, ".ledger", "product.md"), false},
		{filepath.Join(root, ".ledger", "record.jsonl"), false},
		{filepath.Join(root, ".ledger", "plan.md"), true},
		{filepath.Join(root, settings.File), false},
	}
	if !slices.Equal(got, want) {
		t.Errorf("changed() = %+v, want %+v", got, want)
	}
	if got := string(files[len(files)-1].Data); got != "format = 2\nowner = \"Lee\"\n" {
		t.Errorf("changed() writes the settings as %q, want the text after", got)
	}
}

func TestChangedGivesAMovedFileTheModeOfTheFileItWasMovedFrom(t *testing.T) {
	root := t.TempDir()
	plan := filepath.Join(root, ".ledger", "plan.md")
	if err := os.MkdirAll(filepath.Dir(plan), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan, []byte("# Plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(plan, 0o600); err != nil {
		t.Fatal(err)
	}
	before := Texts{".ledger/plan.md": []byte("# Plan\n"), settings.File: []byte("format = 1\n")}
	after := migrated{
		texts:     Texts{".ledger/now.md": []byte("# Plan\n"), ".ledger/new.md": []byte("# New\n"), settings.File: []byte("format = 2\n")},
		movedFrom: map[string]string{".ledger/now.md": ".ledger/plan.md"},
	}

	files := changed(root, before, after)

	perms := make(map[string]os.FileMode)
	for _, f := range files {
		perms[f.Path] = f.Perm
	}
	if got := perms[filepath.Join(root, ".ledger", "now.md")]; got != 0o600 {
		t.Errorf("changed() writes now.md, moved from plan.md at 0600, at %v, want 0600", got)
	}
	if got := perms[filepath.Join(root, ".ledger", "new.md")]; got != 0o644 {
		t.Errorf("changed() writes new.md, a new file, at %v, want 0644", got)
	}
}

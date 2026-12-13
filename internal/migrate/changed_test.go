package migrate

import (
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

	files := changed(root, before, after)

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

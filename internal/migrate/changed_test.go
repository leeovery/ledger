package migrate

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/settings"
)

// WriteAll puts files in place in order, so the settings, last, change only
// once every other file has.
func TestChangedWritesTheFilesThatDifferThenTheSettingsLast(t *testing.T) {
	root := t.TempDir()
	before := Texts{".ledger/record.jsonl": []byte("a\n"), ".ledger/product.md": []byte("# P\n"), "CLAUDE.md": []byte("same\n")}
	after := Texts{".ledger/record.jsonl": []byte("b\n"), ".ledger/product.md": []byte("# Q\n"), "CLAUDE.md": []byte("same\n")}

	files := changed(root, before, after, []byte("format = 2\nowner = \"Lee\"\n"))

	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	want := []string{
		filepath.Join(root, ".ledger", "product.md"),
		filepath.Join(root, ".ledger", "record.jsonl"),
		filepath.Join(root, settings.File),
	}
	if !slices.Equal(paths, want) {
		t.Errorf("changed() writes %q, want %q", paths, want)
	}
	if got := string(files[len(files)-1].Data); got != "format = 2\nowner = \"Lee\"\n" {
		t.Errorf("changed() writes the settings as %q, want the text given", got)
	}
}

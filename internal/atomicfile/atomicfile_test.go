package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReplacesTheFileWholeWithItsMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Write(path, []byte("old\nnew\n"), 0o644); err != nil {
		t.Fatalf("Write(%s) error = %v", path, err)
	}

	got, err := os.ReadFile(path)
	if err != nil || string(got) != "old\nnew\n" {
		t.Errorf("after Write, %s holds %q, %v; want %q", path, got, err, "old\nnew\n")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("after Write, %s has mode %v, %v; want 0644", path, info.Mode().Perm(), err)
	}
}

func TestWriteLeavesNoTemporaryFileWhenItFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "a-folder")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Write(target, []byte("x"), 0o644)

	if err == nil {
		t.Fatalf("Write(%s) over a folder succeeded, want an error", target)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("after a failed Write, %s holds %d entries, want only the folder", dir, len(entries))
	}
}

func TestWriteSaysWhenTheFolderIsMissing(t *testing.T) {
	err := Write(filepath.Join(t.TempDir(), "missing", "f"), []byte("x"), 0o644)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Write(into a missing folder) error = %v, want fs.ErrNotExist", err)
	}
}

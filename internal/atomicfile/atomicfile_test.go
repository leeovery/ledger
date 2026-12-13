package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestWriteAllReplacesEachFile(t *testing.T) {
	dir := t.TempDir()
	files := []File{
		{Path: filepath.Join(dir, "a"), Data: []byte("new a\n"), Perm: 0o644},
		{Path: filepath.Join(dir, "b"), Data: []byte("new b\n"), Perm: 0o600},
	}
	for _, f := range files {
		if err := os.WriteFile(f.Path, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := WriteAll(files); err != nil {
		t.Fatalf("WriteAll() error = %v", err)
	}

	for _, f := range files {
		got, err := os.ReadFile(f.Path)
		if err != nil || string(got) != string(f.Data) {
			t.Errorf("after WriteAll, %s holds %q, %v; want %q", f.Path, got, err, f.Data)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("after WriteAll, %s holds %d entries, want the two files", dir, len(entries))
	}
}

func TestWriteAllChangesNothingWhenOneCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	dir := t.TempDir()
	shut := filepath.Join(dir, "shut")
	for _, p := range []string{filepath.Join(dir, "a"), filepath.Join(shut, "b")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(shut, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o755) })

	err := WriteAll([]File{
		{Path: filepath.Join(dir, "a"), Data: []byte("new\n"), Perm: 0o644},
		{Path: filepath.Join(shut, "b"), Data: []byte("new\n"), Perm: 0o644},
	})

	if err == nil || !strings.HasSuffix(err.Error(), "; nothing was changed") {
		t.Errorf("WriteAll() into a folder that can't be written error = %v, want it to say nothing was changed", err)
	}
	for _, p := range []string{filepath.Join(dir, "a"), filepath.Join(shut, "b")} {
		if got, _ := os.ReadFile(p); string(got) != "old\n" {
			t.Errorf("after a failed WriteAll, %s holds %q, want %q", p, got, "old\n")
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("after a failed WriteAll, %s holds %d entries, want a and shut alone", dir, len(entries))
	}
}

func TestWriteAllNamesWhatItReplacedBeforeARenameFailed(t *testing.T) {
	dir := t.TempDir()
	a, folder, c := filepath.Join(dir, "a"), filepath.Join(dir, "folder"), filepath.Join(dir, "c")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "inside"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	err := WriteAll([]File{{Path: a, Data: []byte("a\n"), Perm: 0o644}, {Path: folder, Data: []byte("x"), Perm: 0o644}, {Path: c, Data: []byte("c\n"), Perm: 0o644}})

	if want := "; changed before it, and nothing after: " + a; err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("WriteAll() over a folder error = %v, want it to end %q", err, want)
	}
	if got, _ := os.ReadFile(a); string(got) != "a\n" {
		t.Errorf("after WriteAll, %s holds %q, want it replaced", a, got)
	}
	if _, err := os.Stat(c); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after WriteAll failed before it, %s was written: %v", c, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("after a failed WriteAll, %s holds %d entries, want a and the folder", dir, len(entries))
	}
}

func TestWriteAllRemovesEachFileToRemove(t *testing.T) {
	dir := t.TempDir()
	plan, now := filepath.Join(dir, "plan.md"), filepath.Join(dir, "now.md")
	if err := os.WriteFile(plan, []byte("# Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := WriteAll([]File{{Path: now, Data: []byte("# Plan\n"), Perm: 0o644}, {Path: plan, Remove: true}})

	if err != nil {
		t.Fatalf("WriteAll() error = %v", err)
	}
	if got, err := os.ReadFile(now); err != nil || string(got) != "# Plan\n" {
		t.Errorf("after WriteAll, %s holds %q, %v; want the text written", now, got, err)
	}
	if _, err := os.Stat(plan); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after WriteAll, %s is still there: %v", plan, err)
	}
}

func TestWriteAllRemovesNothingWhenOneCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	dir := t.TempDir()
	shut, gone := filepath.Join(dir, "shut"), filepath.Join(dir, "gone.md")
	if err := os.Mkdir(shut, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o755) })
	if err := os.WriteFile(gone, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := WriteAll([]File{{Path: gone, Remove: true}, {Path: filepath.Join(shut, "b"), Data: []byte("new\n"), Perm: 0o644}})

	if err == nil || !strings.HasSuffix(err.Error(), "; nothing was changed") {
		t.Errorf("WriteAll() into a folder that can't be written error = %v, want it to say nothing was changed", err)
	}
	if got, err := os.ReadFile(gone); err != nil || string(got) != "old\n" {
		t.Errorf("after a failed WriteAll, %s holds %q, %v; want it left as it was", gone, got, err)
	}
}

func TestWriteAllNamesWhatItChangedBeforeARemovalFailed(t *testing.T) {
	dir := t.TempDir()
	a, missing, c := filepath.Join(dir, "a"), filepath.Join(dir, "missing"), filepath.Join(dir, "c")

	err := WriteAll([]File{{Path: a, Data: []byte("a\n"), Perm: 0o644}, {Path: missing, Remove: true}, {Path: c, Data: []byte("c\n"), Perm: 0o644}})

	if want := "; changed before it, and nothing after: " + a; !errors.Is(err, fs.ErrNotExist) || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("WriteAll() removing a file that isn't there error = %v, want fs.ErrNotExist, ending %q", err, want)
	}
	if _, err := os.Stat(c); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after WriteAll failed before it, %s was written: %v", c, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("after a failed WriteAll, %s holds %d entries, want a alone, and no text left staged", dir, len(entries))
	}
}

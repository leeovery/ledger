package encryption

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

func TestUndoTakesAwayTheFoldersAWriteMadeBeforeItFailed(t *testing.T) {
	root := t.TempDir()
	w, err := begin(t.Context(), root, git.Repo{Runner: gittest.New().Index(map[string]string{}), Dir: root}, []string{"made"})
	if err != nil {
		t.Fatal(err)
	}
	// The second folder's name is too long to make, once the first is made.
	path := "made/" + strings.Repeat("x", 300) + "/file"

	if err := w.write(file{path, []byte("text\n")}); err == nil {
		t.Fatalf("write(%s) succeeded, want it to fail making the second folder", path)
	}
	if err := w.undo(t.Context()); err != nil {
		t.Fatalf("undo() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "made")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("made/ after undo(): %v; want it gone, as the failed write made it", err)
	}
}

func TestRemoveLeavesAFileGoneAlreadyToWhoeverRemovedIt(t *testing.T) {
	root := t.TempDir()
	w, err := begin(t.Context(), root, git.Repo{Runner: gittest.New().Index(map[string]string{}), Dir: root}, []string{"notes"})
	if err != nil {
		t.Fatal(err)
	}

	if err := w.remove("notes/gone.md"); err != nil {
		t.Fatalf("remove(notes/gone.md), not there = %v, want it done", err)
	}
	// Written by another once the run found it gone: not the run's to undo.
	at := filepath.Join(root, "notes", "gone.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("another's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.undo(t.Context()); err != nil {
		t.Fatalf("undo() error = %v", err)
	}

	if data, err := os.ReadFile(at); err != nil || string(data) != "another's\n" {
		t.Errorf("notes/gone.md after undo() reads %q, %v; want another's file left alone", data, err)
	}
}

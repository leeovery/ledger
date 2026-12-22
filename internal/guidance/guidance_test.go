package guidance_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/guidance"
)

const id = "0b7e1c52-6f0d-4c1e-9a53-2f7d8e4b6a10"

// newConversation is a conversation whose folder of markers isn't made yet.
func newConversation(t *testing.T) guidance.Conversation {
	t.Helper()
	return guidance.Conversation{ID: id, Folder: filepath.Join(t.TempDir(), "ledger", "conversations"), Now: time.Now}
}

func markRead(t *testing.T, c guidance.Conversation, text string) {
	t.Helper()
	if err := c.MarkRead(text); err != nil {
		t.Fatalf("MarkRead(%q) error = %v", text, err)
	}
}

func filesIn(t *testing.T, folder string) []string {
	t.Helper()
	files, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

func TestAConversationIsBehindUntilItReadsTheTextAsItNowStands(t *testing.T) {
	c := newConversation(t)

	if !c.Behind("new") {
		t.Error("Behind(new) with no marker = false, want true")
	}
	markRead(t, c, "old")
	if !c.Behind("new") {
		t.Error("Behind(new) once old was read = false, want true")
	}
	markRead(t, c, "new")
	if c.Behind("new") {
		t.Error("Behind(new) once new was read = true, want false")
	}
}

func TestEachConversationHasAMarkerOfItsOwnNamedByItsID(t *testing.T) {
	c := newConversation(t)
	other := c
	other.ID = "another"

	markRead(t, c, "text")

	if !other.Behind("text") {
		t.Error("Behind(text) of a conversation that read nothing = false, want true")
	}
	if got := filesIn(t, c.Folder); !slices.Equal(got, []string{id}) {
		t.Errorf("the folder holds %q, want the marker %q alone", got, id)
	}
}

func TestAConversationThatCanHaveNoMarkerIsNeverBehind(t *testing.T) {
	folder := t.TempDir()
	tests := []struct {
		name string
		c    guidance.Conversation
	}{
		{"outside Claude Code", guidance.Conversation{Folder: folder}},
		{"with no folder", guidance.Conversation{ID: id}},
		{"its id a path", guidance.Conversation{ID: "../escaped", Folder: folder}},
		{"its id the parent folder", guidance.Conversation{ID: "..", Folder: folder}},
		{"its id a hidden file", guidance.Conversation{ID: ".hidden", Folder: folder}},
		{"its id two lines", guidance.Conversation{ID: "a\nb", Folder: folder}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.c.Behind("text") {
				t.Errorf("Behind() of %q in %q = true, want false", tt.c.ID, tt.c.Folder)
			}
			if err := tt.c.MarkRead("text"); err == nil {
				t.Errorf("MarkRead() of %q in %q = nil, want it refused", tt.c.ID, tt.c.Folder)
			}
			if got := filesIn(t, folder); len(got) > 0 {
				t.Errorf("the folder holds %q, want nothing", got)
			}
		})
	}
}

func TestAConversationIsNeverBehindWhereReadingCouldNotSaySo(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(c guidance.Conversation) error
	}{
		{"the marker can't be read", func(c guidance.Conversation) error {
			return os.MkdirAll(filepath.Join(c.Folder, c.ID), 0o700)
		}},
		{"the folder can't be made", func(c guidance.Conversation) error {
			return os.WriteFile(filepath.Dir(c.Folder), nil, 0o600)
		}},
		{"the folder can't be written, and the marker is out of date", func(c guidance.Conversation) error {
			return errors.Join(c.MarkRead("old"), os.Chmod(c.Folder, 0o500))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newConversation(t)
			t.Cleanup(func() { _ = os.Chmod(c.Folder, 0o700) }) // so the test's folder can be removed
			if err := tt.spoil(c); err != nil {
				t.Fatal(err)
			}

			if c.Behind("new") {
				t.Error("Behind(new) = true, want false")
			}
			if err := c.MarkRead("new"); err == nil {
				t.Error("MarkRead(new) = nil, want its failure")
			}
		})
	}
}

func TestMarkReadClearsMarkersOlderThan30Days(t *testing.T) {
	c := newConversation(t)
	now := time.Now()
	c.Now = func() time.Time { return now }
	for name, age := range map[string]time.Duration{"old": 30*24*time.Hour + time.Minute, "recent": 30*24*time.Hour - time.Minute} {
		other := c
		other.ID = name
		markRead(t, other, "text")
		written := now.Add(-age)
		if err := os.Chtimes(filepath.Join(c.Folder, name), written, written); err != nil {
			t.Fatal(err)
		}
	}

	markRead(t, c, "text")

	if got, want := filesIn(t, c.Folder), []string{id, "recent"}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
}

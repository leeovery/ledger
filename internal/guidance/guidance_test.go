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

func TestAConversationIsDueTheTextUntilItReadsTheTextAsItNowStands(t *testing.T) {
	c := newConversation(t)

	if !c.Due("new") {
		t.Error("Due(new) with no marker = false, want true")
	}
	markRead(t, c, "old")
	if !c.Due("new") {
		t.Error("Due(new) once old was read = false, want true")
	}
	markRead(t, c, "new")
	if c.Due("new") {
		t.Error("Due(new) once new was read = true, want false")
	}
}

func TestEachConversationHasAMarkerOfItsOwnNamedByItsID(t *testing.T) {
	c := newConversation(t)
	other := c
	other.ID = "another"

	markRead(t, c, "text")

	if !other.Due("text") {
		t.Error("Due(text) of a conversation that read nothing = false, want true")
	}
	if got := filesIn(t, c.Folder); !slices.Equal(got, []string{id}) {
		t.Errorf("the folder holds %q, want the marker %q alone", got, id)
	}
}

func TestAConversationThatCanHaveNoMarkerIsNeverDue(t *testing.T) {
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
			if tt.c.Due("text") {
				t.Errorf("Due() of %q in %q = true, want false", tt.c.ID, tt.c.Folder)
			}
			if err := tt.c.MarkRead("text"); err == nil {
				t.Errorf("MarkRead() of %q in %q = nil, want it refused", tt.c.ID, tt.c.Folder)
			}
			if err := tt.c.MarkTold("text"); err == nil {
				t.Errorf("MarkTold() of %q in %q = nil, want it refused", tt.c.ID, tt.c.Folder)
			}
			if got := filesIn(t, folder); len(got) > 0 {
				t.Errorf("the folder holds %q, want nothing", got)
			}
		})
	}
}

func TestAConversationWhoseMarkerCannotBeReadIsNeverDue(t *testing.T) {
	c := newConversation(t)
	if err := os.MkdirAll(filepath.Join(c.Folder, c.ID), 0o700); err != nil {
		t.Fatal(err)
	}

	if c.Due("text") {
		t.Error("Due(text) with a folder for a marker = true, want false")
	}
}

func TestMarkToldFailsWhereTheFolderCannotBeMade(t *testing.T) {
	c := newConversation(t)
	if err := os.WriteFile(filepath.Dir(c.Folder), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := c.MarkTold("text"); err == nil {
		t.Error("MarkTold(text) with a file for the folder's parent = nil, want its failure")
	}
}

func TestMarkToldFailsWhereTheFolderCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	c := newConversation(t)
	markRead(t, c, "old")
	if err := os.Chmod(c.Folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(c.Folder, 0o700) }) // so the test's folder can be removed

	if err := c.MarkTold("new"); err == nil {
		t.Error("MarkTold(new) in a folder of mode 0500 = nil, want its failure")
	}
}

func TestAConversationToldIsDueTheSameTextAgainOnlyAfter10Minutes(t *testing.T) {
	c := newConversation(t)
	told := time.Now()
	c.Now = func() time.Time { return told }
	for _, text := range []string{"ours", "the hooks'"} { // two ledgers, each telling of its own
		if err := c.MarkTold(text); err != nil {
			t.Fatalf("MarkTold(%q) error = %v", text, err)
		}
	}
	tests := []struct {
		name  string
		text  string
		after time.Duration
		want  bool
	}{
		{"at once", "ours", 0, false},
		{"at once, of the other told", "the hooks'", 0, false},
		{"just short of 10 minutes", "ours", 10*time.Minute - time.Second, false},
		{"at 10 minutes", "ours", 10 * time.Minute, true},
		{"at once, the text changed again", "newer", 0, true},
		{"the clock put back since", "ours", -time.Hour, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			later := c
			later.Now = func() time.Time { return told.Add(tt.after) }

			if got := later.Due(tt.text); got != tt.want {
				t.Errorf("Due(%q) %v after it was told = %v, want %v", tt.text, tt.after, got, tt.want)
			}
		})
	}
}

func TestMarkReadClearsFilesOlderThan30Days(t *testing.T) {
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

	long := c
	long.ID, long.Now = "told", func() time.Time { return now.Add(-31 * 24 * time.Hour) }
	if err := long.MarkTold("text"); err != nil {
		t.Fatal(err)
	}

	markRead(t, c, "text")

	if got, want := filesIn(t, c.Folder), []string{id, "recent"}; !slices.Equal(got, want) {
		t.Errorf("the folder holds %q, want %q", got, want)
	}
}

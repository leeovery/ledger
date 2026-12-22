// Package guidance keeps, for each Claude Code conversation, a marker of
// the guidance it has read, so a conversation left open while Ledger is
// upgraded can be told that what it read is out of date (D78nfn).
package guidance

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/leeovery/ledger/internal/atomicfile"
)

// keptFor is how long a marker is kept after it is written. A conversation
// still open past it is told to read the guidance once more.
const keptFor = 30 * 24 * time.Hour

// safeID is an id that names a file in the folder of markers and nothing
// else: no separator, and no dot, so never a parent folder.
var safeID = regexp.MustCompile(`^[0-9A-Za-z_-]{1,128}$`)

// Conversation is one Claude Code conversation and where its marker is. The
// zero Conversation is a run outside Claude Code, which has none.
type Conversation struct {
	ID     string // Claude Code's id for it, which its subagents share; "" outside Claude Code
	Folder string // the folder of markers, a file each, named by id; "" where there is none
	Now    func() time.Time
}

// MarkRead marks the conversation as having read text, and clears markers
// older than keptFor.
func (c Conversation) MarkRead(text string) error {
	if !c.markable() {
		return fmt.Errorf("conversation %q can have no marker in folder %q", c.ID, c.Folder)
	}
	if err := os.MkdirAll(c.Folder, 0o700); err != nil {
		return err
	}
	if err := atomicfile.Write(c.marker(), []byte(fingerprint(text)), 0o600); err != nil {
		return err
	}
	return c.clearOld()
}

// Behind reports whether the conversation has yet to read text: its marker
// is missing, or of another text. Where the marker can't be read, or
// MarkRead couldn't write one, it reports false, as reading the text would
// never change the answer.
func (c Conversation) Behind(text string) bool {
	if !c.markable() {
		return false
	}
	read, err := os.ReadFile(c.marker())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return string(read) != fingerprint(text) && c.writable()
}

func (c Conversation) markable() bool { return c.Folder != "" && safeID.MatchString(c.ID) }

func (c Conversation) marker() string { return filepath.Join(c.Folder, c.ID) }

// writable reports whether a file can be made in the folder. It makes one
// to see, as permissions alone don't tell what a sandbox refuses.
func (c Conversation) writable() bool {
	if err := os.MkdirAll(c.Folder, 0o700); err != nil {
		return false
	}
	probe, err := os.CreateTemp(c.Folder, ".probe.*")
	if err != nil {
		return false
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name())) == nil
}

// clearOld removes each file in the folder last written over keptFor ago.
func (c Conversation) clearOld() error {
	files, err := os.ReadDir(c.Folder)
	if err != nil {
		return err
	}
	oldest := c.Now().Add(-keptFor)
	var errs []error
	for _, f := range files {
		info, err := f.Info()
		if err != nil || !info.Mode().IsRegular() || !info.ModTime().Before(oldest) {
			continue // a file gone since the listing was cleared by another conversation
		}
		if err := os.Remove(filepath.Join(c.Folder, f.Name())); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func fingerprint(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

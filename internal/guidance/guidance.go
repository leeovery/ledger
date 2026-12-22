// Package guidance keeps, for each Claude Code conversation, a marker of
// the guidance it has read, and of when it was last told to read it, so a
// conversation left open while Ledger is upgraded can be told that what it
// read is out of date (D78nfn).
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

// toldFor is how long a conversation told to read a text isn't told of it
// again. It bounds what no command can see: ledger agent run where it can't
// write a marker, or git's hooks calling a ledger of other guidance. It is
// short, as a subagent, having the conversation's id, may be the one told.
const toldFor = 2 * time.Minute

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

// MarkRead marks the conversation as having read text, and clears files
// older than keptFor.
func (c Conversation) MarkRead(text string) error {
	if err := c.write(c.marker(), fingerprint(text)); err != nil {
		return err
	}
	return c.clearOld()
}

// Due reports whether the conversation is to be told to read text: its
// marker is missing, or of another text, and it hasn't been told of this
// one within toldFor. Where the marker can't be read, it reports false, as
// reading the text might never change the answer.
func (c Conversation) Due(text string) bool {
	if !c.markable() {
		return false
	}
	read, err := os.ReadFile(c.marker())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	return string(read) != fingerprint(text) && !c.toldLately(text)
}

// MarkTold marks the conversation as told, now, to read text. Where it
// fails, MarkRead would too, so the conversation is best told nothing.
func (c Conversation) MarkTold(text string) error {
	told := c.told(text)
	if err := c.write(told, ""); err != nil {
		return err
	}
	now := c.Now()
	return os.Chtimes(told, now, now)
}

func (c Conversation) toldLately(text string) bool {
	info, err := os.Stat(c.told(text))
	if err != nil {
		return false
	}
	since := c.Now().Sub(info.ModTime())
	return since >= 0 && since < toldFor
}

func (c Conversation) write(path, text string) error {
	if !c.markable() {
		return fmt.Errorf("conversation %q can have no marker in folder %q", c.ID, c.Folder)
	}
	if err := os.MkdirAll(c.Folder, 0o700); err != nil {
		return err
	}
	return atomicfile.Write(path, []byte(text), 0o600)
}

func (c Conversation) markable() bool { return c.Folder != "" && safeID.MatchString(c.ID) }

func (c Conversation) marker() string { return filepath.Join(c.Folder, c.ID) }

// told is the file whose time is when the conversation was last told to
// read text: one for each text, so two ledgers of different guidance, each
// telling of its own, don't undo each other's.
func (c Conversation) told(text string) string { return c.marker() + ".told." + fingerprint(text) }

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

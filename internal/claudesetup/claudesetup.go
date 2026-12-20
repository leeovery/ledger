// Package claudesetup says whether Ledger's Claude Code setup is in a
// project, its hooks in Claude Code's settings and its section in CLAUDE.md,
// and words what is missing, the same for init, check and the summary.
package claudesetup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/project"
)

// File is the project's instructions for Claude, from the repository's
// root.
const File = "CLAUDE.md"

// DirFile is where Claude Code also reads the project's instructions from,
// and where some projects keep their only copy.
const DirFile = ".claude/" + File

// Heading opens Ledger's section of CLAUDE.md, and says it is there.
const Heading = "## The design record"

// Section is Ledger's section of CLAUDE.md: a pointer to the practice,
// which ledger agent prints from the binary, so an upgrade reaches every
// project.
const Section = Heading + `

The design record is kept with Ledger, in ` + "`" + project.Dir + "/`" + `.

- ` + "`ledger agent`" + ` prints how to keep it. The session-start hook prints where the record stands at each start and after each compaction, and sends Claude to ` + "`ledger agent`" + ` for the rest.
- Only ` + "`ledger add`" + ` writes the record. Never edit ` + "`" + project.LogPath + "`" + `.
`

// HasSection reports whether text holds Ledger's section's heading on a
// line of its own.
func HasSection(text []byte) bool {
	return slices.Contains(strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n"), Heading)
}

// Status is what is missing of Ledger's Claude Code setup in a working
// tree. Its zero value is a setup that is all there.
type Status struct {
	unreadable error              // the settings, which can't be read or won't parse, so their hooks can't be told
	noSettings bool               // no settings file at all
	missing    []claudehooks.Hook // Ledger's hooks the settings lack
	noSection  bool               // neither CLAUDE.md holds Ledger's section, and both can be read
	// unreadableMD is why the CLAUDE.md mdName names, there but unreadable,
	// can't be told to hold the section, where the other doesn't hold it.
	unreadableMD error
	mdName       string
}

// Read is the status of Ledger's Claude Code setup in the working tree at
// root: the settings lacking any of Ledger's hooks, as claudehooks.Merge
// judges them, and neither CLAUDE.md nor .claude/CLAUDE.md holding Ledger's
// section. Hooks kept anywhere but the project's settings count as missing.
// A file that is there, even as a link that leads nowhere, but can't be
// read can't be told to hold Ledger's part, as ledger init can't add it.
// Read never fails, so no check stops on it.
func Read(root string) Status {
	var s Status
	settings, there, err := readFile(root, claudehooks.SettingsFile)
	s.noSettings = !there
	s.unreadable = err
	if err == nil {
		_, s.missing, s.unreadable = claudehooks.Merge(settings)
	}
	s.noSection, s.mdName, s.unreadableMD = section(root)
	return s
}

// section reports whether neither CLAUDE.md holds Ledger's section, where
// one does or both can be read; else the first that can't be, and why.
func section(root string) (missing bool, unreadable string, err error) {
	for _, name := range []string{File, DirFile} {
		text, _, readErr := readFile(root, name)
		if readErr == nil && HasSection(text) {
			return false, "", nil
		}
		if readErr != nil && err == nil {
			unreadable, err = name, readErr
		}
	}
	return err == nil, unreadable, err
}

// readFile is the file at name, from root, and whether anything is there;
// nil, and no error, where nothing is. Its error is a file there that
// can't be read.
func readFile(root, name string) ([]byte, bool, error) {
	at := filepath.Join(root, filepath.FromSlash(name))
	if _, err := os.Lstat(at); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	text, err := os.ReadFile(at)
	return text, true, err
}

// Reports word what is missing of Ledger's Claude Code setup, a line each,
// what it costs and that ledger init adds it. There are none where it is all
// there.
func (s Status) Reports() []string {
	return slices.DeleteFunc([]string{s.hooksLine(), s.sectionLine()}, func(line string) bool { return line == "" })
}

// hooksLine says the settings lack Ledger's hooks, or can't be read to
// tell, where either holds.
func (s Status) hooksLine() string {
	if s.unreadable != nil {
		return "Ledger can't tell whether Claude Code's settings hold its hooks: " + s.unreadable.Error() +
			"; mend " + claudehooks.SettingsFile + ", then run ledger init"
	}
	if len(s.missing) == 0 {
		return ""
	}
	why := claudehooks.SettingsFile + " lacks Ledger's " + claudehooks.Events(s.missing) + " hooks"
	if s.noSettings {
		why = claudehooks.SettingsFile + " isn't there"
	}
	return "Ledger's Claude Code hooks are missing, so " + strings.Join(costs(s.missing), ", and ") + ": " + why + "; run ledger init"
}

// costs say what going without the hooks missing costs: the summary and
// the practice, when each missing session-start hook would print them, and
// the guard on the log.
func costs(missing []claudehooks.Hook) []string {
	var when []string
	guard := false
	for _, h := range missing {
		switch h.Event {
		case claudehooks.SessionStart:
			when = append(when, sessionStart(h.Matcher))
		case claudehooks.PreToolUse:
			guard = true
		}
	}
	var out []string
	if len(when) > 0 {
		out = append(out, "no summary or practice prints "+orList(when))
	}
	if guard {
		out = append(out, "nothing stops an edit of the log")
	}
	return out
}

// sessionStart words when a session-start hook of the matcher runs.
func sessionStart(matcher string) string {
	switch matcher {
	case "startup":
		return "at a session's start"
	case "clear":
		return "after /clear"
	case "compact":
		return "after a compaction"
	}
	return "on " + matcher
}

// orList words items as alternatives: "a", "a or b", "a, b or c".
func orList(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

// sectionLine says no CLAUDE.md holds Ledger's section, or that one which
// can't be read leaves it untold, where either holds.
func (s Status) sectionLine() string {
	if s.unreadableMD != nil {
		return "Ledger can't tell whether " + s.mdName + " holds its section: " + s.unreadableMD.Error() +
			"; mend " + s.mdName + ", then run ledger init"
	}
	if !s.noSection {
		return ""
	}
	return "Ledger's section of CLAUDE.md is missing, so nothing there points Claude to ledger agent or says only ledger add writes the record: " +
		"neither " + File + " nor " + DirFile + " holds " + Heading + "; run ledger init"
}

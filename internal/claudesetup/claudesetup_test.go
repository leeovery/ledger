package claudesetup_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
)

const (
	noHooks = "Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction, " +
		"and nothing stops an edit of the log: .claude/settings.json isn't there; run ledger init"
	noSection = "Ledger's section of CLAUDE.md is missing, so nothing there points Claude to ledger agent or says only ledger add writes the record: " +
		"neither CLAUDE.md nor .claude/CLAUDE.md holds ## The design record; run ledger init"
)

func TestReportsSayWhatIsMissingOfLedgersClaudeCodeSetup(t *testing.T) {
	hooks, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		files map[string]string // the working tree, from its root
		want  []string
	}{
		{
			name:  "all there",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": claudesetup.Section},
		},
		{
			name:  "the section in .claude/CLAUDE.md",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": "# Shop\n", ".claude/CLAUDE.md": "# Shop\r\n\r\n## The design record\r\n"},
		},
		{
			name: "nothing there",
			want: []string{noHooks, noSection},
		},
		{
			name:  "no settings",
			files: map[string]string{"CLAUDE.md": claudesetup.Section},
			want:  []string{noHooks},
		},
		{
			name:  "settings without Ledger's hooks",
			files: map[string]string{".claude/settings.json": `{"model": "opus"}`, "CLAUDE.md": claudesetup.Section},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction, " +
				"and nothing stops an edit of the log: .claude/settings.json lacks Ledger's SessionStart and PreToolUse hooks; run ledger init"},
		},
		{
			name: "settings with the session-start hooks alone",
			files: map[string]string{
				".claude/settings.json": `{"hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "ledger hook session-start"}]}]}}`,
				"CLAUDE.md":             claudesetup.Section,
			},
			want: []string{"Ledger's Claude Code hooks are missing, so nothing stops an edit of the log: " +
				".claude/settings.json lacks Ledger's PreToolUse hooks; run ledger init"},
		},
		{
			name:  "settings without the session-start hook on a compaction",
			files: map[string]string{".claude/settings.json": `{"hooks": {"SessionStart": [{"matcher": "startup|clear", "hooks": [{"type": "command", "command": "ledger hook session-start"}]}], "PreToolUse": [{"hooks": [{"type": "command", "command": "ledger hook guard"}]}]}}`, "CLAUDE.md": claudesetup.Section},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints after a compaction: " +
				".claude/settings.json lacks Ledger's SessionStart hooks; run ledger init"},
		},
		{
			name: "settings with the guard alone",
			files: map[string]string{
				".claude/settings.json": `{"hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "ledger hook guard"}]}]}}`,
				"CLAUDE.md":             claudesetup.Section,
			},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction: " +
				".claude/settings.json lacks Ledger's SessionStart hooks; run ledger init"},
		},
		{
			name: "settings with the session-start hook on a compaction and the guard",
			files: map[string]string{
				".claude/settings.json": `{"hooks": {"SessionStart": [{"matcher": "compact", "hooks": [{"type": "command", "command": "ledger hook session-start"}]}], "PreToolUse": [{"hooks": [{"type": "command", "command": "ledger hook guard"}]}]}}`,
				"CLAUDE.md":             claudesetup.Section,
			},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start or after /clear: " +
				".claude/settings.json lacks Ledger's SessionStart hooks; run ledger init"},
		},
		{
			name: "settings with the session-start hooks on a start and on /clear",
			files: map[string]string{
				".claude/settings.json": `{"hooks": {"SessionStart": [{"matcher": "startup|clear", "hooks": [{"type": "command", "command": "ledger hook session-start"}]}]}}`,
				"CLAUDE.md":             claudesetup.Section,
			},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints after a compaction, and nothing stops an edit of the log: " +
				".claude/settings.json lacks Ledger's SessionStart and PreToolUse hooks; run ledger init"},
		},
		{
			name:  "settings that won't parse",
			files: map[string]string{".claude/settings.json": `{"model": "opus"`, "CLAUDE.md": claudesetup.Section},
			want: []string{"Ledger can't tell whether Claude Code's settings hold its hooks: .claude/settings.json: not JSON: it ends before the object does; " +
				"mend .claude/settings.json, then run ledger init"},
		},
		{
			name:  "no section",
			files: map[string]string{".claude/settings.json": string(hooks), "CLAUDE.md": "# Shop\n\nThe design record is kept elsewhere.\n"},
			want:  []string{noSection},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range tt.files {
				write(t, filepath.Join(root, filepath.FromSlash(name)), text)
			}

			got := claudesetup.Read(root).Reports()

			if !slices.Equal(got, tt.want) {
				t.Errorf("Read(%v).Reports() = %q, want %q", tt.files, got, tt.want)
			}
		})
	}
}

func TestSettingsThatArentAFileCantBeToldToHoldTheHooks(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".claude", "settings.json", "x"), "")
	write(t, filepath.Join(root, "CLAUDE.md"), claudesetup.Section)

	got := claudesetup.Read(root).Reports()

	want := "Ledger can't tell whether Claude Code's settings hold its hooks: read " + filepath.Join(root, ".claude", "settings.json") +
		": is a directory; mend .claude/settings.json, then run ledger init"
	if len(got) != 1 || got[0] != want {
		t.Errorf("Read(settings a folder).Reports() = %q, want [%q]", got, want)
	}
}

func TestAFileThatIsThereButCantBeReadLeavesWhatItHoldsUntold(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // the working tree's files, from its root
		links map[string]string // links there, each to a target that isn't there
		want  []string          // the reports, ROOT for the root
	}{
		{
			name:  "settings as a link that leads nowhere",
			files: map[string]string{"CLAUDE.md": claudesetup.Section},
			links: map[string]string{".claude/settings.json": "gone.json"},
			want: []string{"Ledger can't tell whether Claude Code's settings hold its hooks: open ROOT/.claude/settings.json: no such file or directory; " +
				"mend .claude/settings.json, then run ledger init"},
		},
		{
			name:  ".claude a file",
			files: map[string]string{".claude": "", "CLAUDE.md": claudesetup.Section},
			want: []string{"Ledger can't tell whether Claude Code's settings hold its hooks: open ROOT/.claude/settings.json: not a directory; " +
				"mend .claude/settings.json, then run ledger init"},
		},
		{
			name:  "CLAUDE.md as a link that leads nowhere",
			files: map[string]string{".claude/settings.json": "{}", ".claude/CLAUDE.md": "# Shop\n"},
			links: map[string]string{"CLAUDE.md": "AGENTS.md"},
			want: []string{
				"Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction, " +
					"and nothing stops an edit of the log: .claude/settings.json lacks Ledger's SessionStart and PreToolUse hooks; run ledger init",
				"Ledger can't tell whether CLAUDE.md holds its section: open ROOT/CLAUDE.md: no such file or directory; mend CLAUDE.md, then run ledger init",
			},
		},
		{
			name:  ".claude/CLAUDE.md as a link that leads nowhere, the root's holding the section",
			files: map[string]string{".claude/settings.json": `{"model": "opus"}`, "CLAUDE.md": claudesetup.Section},
			links: map[string]string{".claude/CLAUDE.md": "../AGENTS.md"},
			want: []string{"Ledger's Claude Code hooks are missing, so no summary or practice prints at a session's start, after /clear or after a compaction, " +
				"and nothing stops an edit of the log: .claude/settings.json lacks Ledger's SessionStart and PreToolUse hooks; run ledger init"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range tt.files {
				write(t, filepath.Join(root, filepath.FromSlash(name)), text)
			}
			for name, target := range tt.links {
				link(t, filepath.Join(root, filepath.FromSlash(name)), target)
			}

			got := claudesetup.Read(root).Reports()

			want := make([]string, len(tt.want))
			for i, w := range tt.want {
				want[i] = strings.ReplaceAll(w, "ROOT", root)
			}
			if !slices.Equal(got, want) {
				t.Errorf("Read(%v, links %v).Reports() = %q, want %q", tt.files, tt.links, got, want)
			}
		})
	}
}

func TestHasSectionFindsTheHeadingOnALineOfItsOwn(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"the section alone", claudesetup.Section, true},
		{"after other sections", "# Shop\n\n## Build\n\n## The design record\n", true},
		{"with CRLF line ends", "# Shop\r\n## The design record\r\n", true},
		{"in a sentence", "See ## The design record below.\n", false},
		{"a longer heading", "## The design records\n", false},
		{"nothing", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := claudesetup.HasSection([]byte(tt.text)); got != tt.want {
				t.Errorf("HasSection(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

// link makes a link at path to target, making its folders.
func link(t *testing.T, path, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

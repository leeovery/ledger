package githooks

import (
	"path/filepath"
	"strings"
)

// EntryPattern matches the keys of Ledger's entries in git's config, as git
// config --get-regexp takes it.
const EntryPattern = `^hook\.ledger-`

// commandStart is how the command of each of Ledger's entries starts,
// before the quoted path to the ledger it calls.
const commandStart = "ledger_hook() { if [ -x "

// Entry is the name of Ledger's entry in git's config for the hook of the
// name, such as hook.ledger-pre-commit: its event, command and enabled
// are keys under it.
func Entry(hook string) string {
	return "hook.ledger-" + hook
}

// Command is the command of Ledger's entry for the hook of the name,
// handing git's call to the ledger at binary, a whole path. Git appends its
// arguments to a config hook's command, so the command is a shell function
// called last, taking them as its own. Where the ledger is gone, as after
// it is uninstalled, the hook warns and passes. The warning names the
// ledger quoted between its double-quoted halves, so no path is read as
// shell.
func Command(binary, hook string) string {
	ledger := Quote(binary)
	return commandStart + ledger + ` ]; then exec ` + ledger + ` hook ` + hook + ` "$@"; ` +
		`else printf '%s\n' "ledger: not installed at "` + ledger + `", so the record isn't checked" >&2; fi; }; ledger_hook`
}

// ParseEntry reads an entry under Ledger's name for the hook, its event
// and its command, as Ledger's own and current: the ledger it calls, and
// whether it is. It is only where it is exactly as Ledger writes it, with
// any whole path to a binary named ledger.
func ParseEntry(hook, event, command string) (string, bool) {
	rest, ok := strings.CutPrefix(command, commandStart)
	if !ok || event != hook {
		return "", false
	}
	binary, _, ok := unquote(rest)
	if !ok || !filepath.IsAbs(binary) || filepath.Base(binary) != "ledger" || Command(binary, hook) != command {
		return "", false
	}
	return binary, true
}

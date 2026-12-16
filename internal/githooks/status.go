package githooks

import (
	"context"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
)

// Status is whether Ledger's git hooks check the record, and, where they
// don't, why and what to do. Its zero value is hooks that are on.
type Status struct {
	noConfigHooks bool         // the git on the PATH runs no hooks set in its config
	entries       []entryFault // what keeps Ledger's entries in git's config from checking the record
}

// What git says, and what to do, where the git on the PATH runs no hooks set
// in its config, as init's refusal and the reports word it.
const (
	NoConfigHooks    = "the git on the PATH runs no config hooks"
	NoConfigHooksFix = "upgrade git, then run ledger init"
)

// entryFault is what keeps one of Ledger's entries in git's config from
// checking the record: its state, unless current, and whether it is
// disabled, which is a fault beside any state, since init can't mend it.
type entryFault struct {
	hook     string // the hook's name, such as pre-commit
	state    EntryState
	binary   string // the ledger the entry calls, as ReadEntry finds it
	disabled bool   // the entry's enabled is false, so git skips it
}

// Read is the status of Ledger's git hooks in the repository whose checkout
// is at repo.Dir: whether the git on the PATH runs hooks set in its config,
// and, where it does, Ledger's three entries in the repository's own
// config, which every worktree shares. It reads nothing else, no hook
// file included.
func Read(ctx context.Context, repo git.Repo) (Status, error) {
	runs, err := repo.RunsConfigHooks(ctx)
	if err != nil {
		return Status{}, err
	}
	if !runs {
		return Status{noConfigHooks: true}, nil
	}
	held, err := repo.LocalSettings(ctx, EntryPattern)
	if err != nil {
		return Status{}, err
	}
	var s Status
	for _, hook := range Names() {
		state, binary := ReadEntry(hook, held)
		f := entryFault{hook: hook, state: state, binary: binary, disabled: disabled(held[Entry(hook)+".enabled"])}
		if f.disabled || f.state != EntryCurrent {
			s.entries = append(s.entries, f)
		}
	}
	return s, nil
}

// disabled reports whether value, a setting of git's config, is false as
// git reads a boolean.
func disabled(value string) bool {
	switch strings.ToLower(value) {
	case "false", "no", "off", "0":
		return true
	}
	return false
}

// On reports whether Ledger's git hooks check the record: git runs config
// hooks, and nothing keeps Ledger's entries from checking it.
func (s Status) On() bool {
	return !s.noConfigHooks && len(s.entries) == 0
}

// Reports word what keeps Ledger's git hooks from checking the record, a
// line for each kind of trouble, as init, check, the git hooks and the
// summary say it. There are none where the hooks are on.
func (s Status) Reports() []string {
	switch {
	case s.On():
		return nil
	case s.noConfigHooks:
		return []string{off(Names()) + NoConfigHooks + "; " + NoConfigHooksFix}
	}
	return s.entryLines()
}

// InitLines are what init says of git's hooks once it's done, a line
// each: that the hooks are on, where they are, or else Reports, each as a
// report.
func (s Status) InitLines() []string {
	if s.On() {
		return []string{"git hooks: on, so ledger hook checks the record before each commit, merge and push"}
	}
	var lines []string
	for _, report := range s.Reports() {
		lines = append(lines, "report: "+report)
	}
	return lines
}

// operations are what the hooks of the names guard, each after article:
// a commit for pre-commit, a merge for pre-merge-commit where pre-commit
// isn't among them, as a merge git makes is a commit too, and a push for
// pre-push.
func operations(names []string, article string) []string {
	var ops []string
	switch {
	case slices.Contains(names, PreCommit):
		ops = append(ops, article+"commit")
	case slices.Contains(names, PreMergeCommit):
		ops = append(ops, article+"merge")
	}
	if slices.Contains(names, PrePush) {
		ops = append(ops, article+"push")
	}
	return ops
}

// andList words items together: "a", "a and b", "a, b and c".
func andList(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// entryLines say what keeps Ledger's entries in git's config from checking
// the record, a line for each kind of fault.
func (s Status) entryLines() []string {
	lines := []string{s.unwrittenLine(), s.disabledLine()}
	lines = append(lines, s.entryLostLines()...)
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}

// entriesWhere are the faults that keep keeps, in the order of the hooks.
func (s Status) entriesWhere(keep func(entryFault) bool) []entryFault {
	return slices.DeleteFunc(slices.Clone(s.entries), func(f entryFault) bool { return !keep(f) })
}

// inStates is a filter for entriesWhere, keeping the faults in the states.
func inStates(states ...EntryState) func(entryFault) bool {
	return func(f entryFault) bool { return slices.Contains(states, f.state) }
}

// unwrittenLine says which of Ledger's entries init must write, where any:
// missing, or not as Ledger writes them now.
func (s Status) unwrittenLine() string {
	faults := s.entriesWhere(inStates(EntryMissing, EntryStale))
	if len(faults) == 0 {
		return ""
	}
	names, why := make([]string, len(faults)), make([]string, len(faults))
	for i, f := range faults {
		names[i], why[i] = f.hook, Entry(f.hook)+" isn't as Ledger writes it now"
		if f.state == EntryMissing {
			why[i] = Entry(f.hook) + " isn't in git's config"
		}
	}
	return off(names) + andList(why) + "; run ledger init"
}

// disabledLine says which of Ledger's entries are disabled, where any, and
// how to enable them, which init never does, since someone disabled them on
// purpose.
func (s Status) disabledLine() string {
	faults := s.entriesWhere(func(f entryFault) bool { return f.disabled })
	if len(faults) == 0 {
		return ""
	}
	names, settings, unsets := make([]string, len(faults)), make([]string, len(faults)), make([]string, len(faults))
	for i, f := range faults {
		names[i], settings[i] = f.hook, Entry(f.hook)+".enabled"
		unsets[i] = "git config --unset " + settings[i]
	}
	verb := " is false; unset it with "
	if len(faults) > 1 {
		verb = " are false; unset them with "
	}
	return off(names) + andList(settings) + verb + andList(unsets)
}

// entryLostLines say which of Ledger's entries call a ledger that isn't
// there, or can't run, a line for each such ledger, naming it once.
func (s Status) entryLostLines() []string {
	var binaries []string
	byBinary := make(map[string][]string)
	for _, f := range s.entriesWhere(inStates(EntryLost)) {
		if _, seen := byBinary[f.binary]; !seen {
			binaries = append(binaries, f.binary)
		}
		byBinary[f.binary] = append(byBinary[f.binary], f.hook)
	}
	lines := make([]string, 0, len(binaries))
	for _, binary := range binaries {
		hooks := byBinary[binary]
		entries := make([]string, len(hooks))
		for i, hook := range hooks {
			entries[i] = Entry(hook)
		}
		verb := " calls "
		if len(hooks) > 1 {
			verb = " call "
		}
		lines = append(lines, andList(entries)+verb+binary+", which isn't there or can't run, so every "+andList(operations(hooks, ""))+
			" goes unchecked; run ledger init as the ledger on the PATH")
	}
	return lines
}

// off is how a line saying git's hooks are off starts, for the hooks of
// the names, up to why.
func off(names []string) string {
	return "git hooks are off, so nothing checks the record before " + strings.Join(operations(names, "a "), " or ") + ": "
}

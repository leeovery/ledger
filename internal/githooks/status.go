package githooks

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
)

// Status is whether the hooks git runs are Ledger's own, and, where they
// aren't, why and what to do. Its zero value is hooks that are on.
//
// Read gives it from Ledger's entries in git's config; Place.Status gives
// it from hook files, for init alone until init writes the entries.
type Status struct {
	noConfigHooks bool         // the git on the PATH runs no hooks set in its config
	entries       []entryFault // what keeps Ledger's entries in git's config from checking the record
	none          bool         // core.hooksPath is empty, so git runs no hooks
	ledgers       bool         // the hooks are in git's own folder, where ledger init writes Ledger's
	hooksPath     string       // core.hooksPath, where it is set
	lefthook      bool         // a hook git runs is lefthook's
	inTree        bool         // git runs hooks from a folder in the working tree
	lapsing       bool         // Ledger's own hooks, but in the working tree, where a reset takes them away
	faults        []fault
}

// fault is one of the three hooks that isn't Ledger's own, there and
// running.
type fault struct {
	name   string // the hook's
	path   string // the hook git runs, as shown
	source string // the file to change so it calls Ledger, as shown
	binary string // the ledger a hook of Ledger's calls, where that is the fault
	older  bool   // a hook an older Ledger wrote, which fails where its ledger is gone
	kind   faultKind
}

type faultKind int

const (
	fine        faultKind = iota
	missing               // no file of the name
	notRunnable           // Ledger's hook, but git can't execute it
	lostBinary            // Ledger's hook, calling a ledger that isn't there, so it checks nothing
	lfsStock              // Git LFS's own pre-push, which ledger init folds into Ledger's
	lfsSkipped            // Ledger's pre-push, not running Git LFS's where the repository uses it, and git-lfs is installed
	lfsAbsent             // Ledger's pre-push, not running Git LFS's where the repository uses it, as git-lfs isn't installed
	lfsStops              // Ledger's pre-push running Git LFS's, where git-lfs isn't installed, so every push stops
	outdated              // Ledger's hook as an older Ledger wrote it, which fails once its ledger is gone
	foreign               // a hook that isn't Ledger's own
)

// entryFault is what keeps one of Ledger's entries in git's config from
// checking the record.
type entryFault struct {
	hook   string // the hook's name, such as pre-commit
	kind   entryKind
	binary string // the ledger the entry calls, where that is the fault
}

type entryKind int

const (
	entryMissing  entryKind = iota // no entry of Ledger's name
	entryStale                     // an entry of Ledger's name, but not as Ledger writes it now
	entryDisabled                  // the entry's enabled is false, so git skips it
	entryLost                      // Ledger's entry, calling a ledger that isn't there or can't run, so it checks nothing
)

// Read is the status of Ledger's git hooks in the repository whose checkout
// is at repo.Dir: whether the git on the PATH runs hooks set in its config,
// and, where it does, Ledger's three entries in the repository's own
// config, which every worktree shares. It reads nothing else: no hook
// file, and not core.hooksPath.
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
		s.entries = append(s.entries, examineEntry(hook, held)...)
	}
	return s, nil
}

// examineEntry reads Ledger's entry for the hook from held, the settings of
// git's config by key: what keeps it from checking the record. A disabled
// entry is a fault beside any other, since init can't mend it.
func examineEntry(hook string, held map[string]string) []entryFault {
	key := Entry(hook)
	var faults []entryFault
	if disabled(held[key+".enabled"]) {
		faults = append(faults, entryFault{hook: hook, kind: entryDisabled})
	}
	event, hasEvent := held[key+".event"]
	command, hasCommand := held[key+".command"]
	binary, ledgers := ParseEntry(hook, event, command)
	switch {
	case !hasEvent && !hasCommand:
		faults = append(faults, entryFault{hook: hook, kind: entryMissing})
	case !ledgers:
		faults = append(faults, entryFault{hook: hook, kind: entryStale})
	case !Runnable(binary):
		faults = append(faults, entryFault{hook: hook, kind: entryLost, binary: binary})
	}
	return faults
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

// Status is whether the hooks git runs from the place are Ledger's own:
// pre-commit, pre-merge-commit and pre-push each there, executable, and as
// init writes them, calling a ledger that is there, and pre-push running
// Git LFS's where the repository uses it and git-lfs is installed; and in a
// folder outside the working tree, where no reset can take them away.
func (p Place) Status() Status {
	if p.none() {
		return Status{none: true}
	}
	s := Status{ledgers: p.Ledgers(), hooksPath: p.HooksPath, inTree: p.inWorkingTree()}
	for _, name := range Names() {
		path := filepath.Join(p.Dir, name)
		script, kind, lost := p.examine(name, path)
		s.lefthook = s.lefthook || strings.Contains(string(script), "lefthook")
		if kind != fine {
			s.faults = append(s.faults, fault{name: name, path: p.Shown(path), source: p.Shown(p.source(name)), binary: lost.Binary, older: lost.Older, kind: kind})
		}
	}
	if len(s.faults) == 0 && !s.inTree {
		return Status{}
	}
	s.lapsing = len(s.faults) == 0
	return s
}

// examine reads the hook of the name at path: its script, what keeps it
// from being Ledger's own, running, as the place uses Git LFS; and, where
// Ledger's calls a ledger that isn't there, its call. A hook that can't be
// read, or a link that leads nowhere, isn't Ledger's.
func (p Place) examine(name, path string) ([]byte, faultKind, Call) {
	there, err := There(path)
	if err == nil && !there {
		return nil, missing, Call{}
	}
	script, err := os.ReadFile(path)
	if err != nil {
		return nil, foreign, Call{}
	}
	call, ok := ParseHook(name, script)
	switch {
	case !ok && name == PrePush && IsLFSStock(PrePush, script):
		return script, lfsStock, Call{}
	case !ok:
		return script, foreign, Call{}
	case !Runnable(path):
		return script, notRunnable, Call{}
	case !Runnable(call.Binary):
		return script, lostBinary, call
	case call.LFS && !p.LFSInstalled:
		return script, lfsStops, Call{}
	case name == PrePush && p.LFS && !call.LFS && p.LFSInstalled:
		return script, lfsSkipped, Call{}
	case name == PrePush && p.LFS && !call.LFS:
		return script, lfsAbsent, Call{}
	case call.Older && p.Ledgers():
		return script, outdated, Call{}
	}
	return script, fine, Call{}
}

// On reports whether git's hooks are Ledger's own, running.
func (s Status) On() bool {
	return s.entriesOn() && !s.none && !s.lapsing && len(s.faults) == 0
}

// entriesOn reports whether git runs config hooks and nothing keeps
// Ledger's entries from checking the record: true of a Status from hook
// files, which reads no entries.
func (s Status) entriesOn() bool {
	return !s.noConfigHooks && len(s.entries) == 0
}

// checks reports whether git's hooks check the record: on, or Ledger's
// own, with pre-push's Git LFS's alone at fault.
func (s Status) checks() bool {
	return s.entriesOn() && !s.none && !s.lapsing && !slices.ContainsFunc(s.faults, func(f fault) bool {
		return s.own(f) || !slices.Contains([]faultKind{lfsSkipped, lfsAbsent, lfsStops, outdated}, f.kind)
	})
}

// Reports word what's wrong with git's hooks, a line for each kind of
// trouble, as the summary says it at each session start, and check run by
// hand: for hooks of the project's own, one short line, pointing to init
// for what each must run. There are none where the hooks are on.
func (s Status) Reports() []string {
	if s.On() {
		return nil
	}
	return s.reports(s.lapsingLine(), s.shortOwn())
}

// HookReports are Reports as a check run by one of git's hooks says them:
// without the lines saying Ledger can't confirm git's hooks check the
// record, since that hook running is proof they call Ledger.
func (s Status) HookReports() []string {
	if s.On() {
		return nil
	}
	return s.reports()
}

// InitReports are Reports as init words them, once: for hooks of the
// project's own, what each must run, calling the ledger at binary, the
// one on the PATH, or by name where it isn't known.
func (s Status) InitReports(binary string) []string {
	if s.On() {
		return nil
	}
	return s.reports(s.lapsingLine(), s.fullOwn(binary))
}

// InitLines are what init says of git's hooks once it's done, a line
// each: where git runs the project's own, that it wrote none; that the
// hooks are on, where they check the record, Git LFS's running or not; and
// InitReports, each as a report.
func (s Status) InitLines(binary string) []string {
	var lines []string
	if !s.ledgers && s.hooksPath != "" {
		lines = append(lines, "wrote no git hooks: core.hooksPath is "+s.hooksPath+", where git runs the project's own")
	}
	if s.checks() {
		lines = append(lines, "git hooks: on, so ledger hook checks the record before each commit, merge and push")
	}
	for _, report := range s.InitReports(binary) {
		lines = append(lines, "report: "+report)
	}
	return lines
}

// reports are the lines saying what's wrong, unconfirmed last: the lines
// saying Ledger can't confirm git's hooks check the record, where the
// caller gives them.
func (s Status) reports(unconfirmed ...string) []string {
	if s.noConfigHooks {
		return []string{off(Names()) + "the git on the PATH runs no config hooks; upgrade git, then run ledger init"}
	}
	if len(s.entries) > 0 {
		return s.entryLines()
	}
	if s.none {
		return []string{"git hooks are off, so nothing checks the record before a commit or a push: core.hooksPath is empty, so git runs no hooks; " +
			"unset it with git config --unset core.hooksPath, then run ledger init"}
	}
	lines := []string{s.offLine()}
	lines = append(lines, s.lostLines()...)
	lines = append(lines, s.outdatedLine(), s.lfsLine())
	lines = append(lines, unconfirmed...)
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}

// own reports whether the fault is in a hook of the project's own, which
// Ledger can only say what to run in: one that isn't Ledger's, or any but
// a hook git can't execute where git runs hooks from a folder of the
// project's choosing.
func (s Status) own(f fault) bool {
	return f.kind == foreign || (!s.ledgers && f.kind != notRunnable)
}

// ownFaults are the faults in hooks of the project's own.
func (s Status) ownFaults() []fault {
	return slices.DeleteFunc(slices.Clone(s.faults), func(f fault) bool { return !s.own(f) })
}

// offLine says which of Ledger's hooks don't check the record, where any
// don't: missing, not executable, or Git LFS's in pre-push's place.
func (s Status) offLine() string {
	var names, why, mends []string
	needsInit := false
	for _, f := range s.faults {
		if s.own(f) {
			continue
		}
		switch f.kind {
		case missing:
			why = append(why, f.path+" isn't there")
			needsInit = true
		case notRunnable:
			why = append(why, "git can't run "+f.path+", as it isn't executable")
			mends = append(mends, "chmod +x "+f.path)
		case lfsStock:
			why = append(why, f.path+" is Git LFS's alone")
			needsInit = true
		case fine, lostBinary, lfsSkipped, lfsAbsent, lfsStops, outdated, foreign:
			continue
		}
		names = append(names, f.name)
	}
	if len(names) == 0 {
		return ""
	}
	if needsInit {
		mends = append([]string{"run ledger init"}, mends...)
	}
	return off(names) + andList(why) + "; " + andList(mends)
}

// lostCall is a ledger that isn't there, called by hooks of one form.
type lostCall struct {
	binary string
	older  bool
}

// lostLines say which of Ledger's hooks call a ledger that isn't there, a
// line for each such ledger and form of hook, naming it once: each such
// hook passes unchecked, or, where an older Ledger wrote it, fails.
func (s Status) lostLines() []string {
	var calls []lostCall
	byCall := make(map[lostCall][]fault)
	for _, f := range s.faults {
		if f.kind != lostBinary || s.own(f) {
			continue
		}
		c := lostCall{binary: f.binary, older: f.older}
		if _, seen := byCall[c]; !seen {
			calls = append(calls, c)
		}
		byCall[c] = append(byCall[c], f)
	}
	lines := make([]string, 0, len(calls))
	for _, c := range calls {
		var paths, names []string
		for _, f := range byCall[c] {
			paths, names = append(paths, f.path), append(names, f.name)
		}
		verb, them := " calls ", "it"
		if len(paths) > 1 {
			verb, them = " call ", "them"
		}
		passes := " goes unchecked"
		if c.older {
			passes = " fails"
		}
		lines = append(lines, andList(paths)+verb+c.binary+", which isn't there, so every "+andList(operations(names, ""))+
			passes+" until ledger init rewrites "+them)
	}
	return lines
}

// outdatedLine says, once for them all, that an older Ledger wrote some of
// Ledger's hooks, which still check the record but fail once its ledger is
// gone.
func (s Status) outdatedLine() string {
	if !slices.ContainsFunc(s.faults, func(f fault) bool { return f.kind == outdated }) {
		return ""
	}
	return "Ledger's git hooks were written by an older Ledger, and stop every commit and push once ledger is uninstalled; ledger init rewrites them"
}

// lfsLine says, where the repository uses Git LFS, that Ledger's pre-push
// doesn't run it, or, where it runs it, that git-lfs isn't installed.
func (s Status) lfsLine() string {
	for _, f := range s.faults {
		if s.own(f) {
			continue
		}
		switch f.kind {
		case lfsSkipped:
			return "Git LFS is used here, but " + f.path + " doesn't run it, so a push sends no LFS objects; run ledger init"
		case lfsAbsent:
			return "Git LFS is used here, but git-lfs isn't installed, so a push sends no LFS objects; install git-lfs, then run ledger init"
		case lfsStops:
			return f.path + " runs Git LFS's pre-push, but git-lfs isn't installed, so every push stops; install git-lfs"
		case fine, missing, notRunnable, lostBinary, lfsStock, outdated, foreign:
		}
	}
	return ""
}

// lapsingLine says, where Ledger's own hooks are in a folder in the working
// tree, that Ledger can't confirm them.
func (s Status) lapsingLine() string {
	if !s.lapsing {
		return ""
	}
	return "Ledger can't confirm git's hooks check the record: Ledger's are in " + s.hooksPath + ", a folder in the working tree that a reset " +
		"to before they existed takes away; unset core.hooksPath with git config --unset core.hooksPath, then run ledger init, " +
		"or protect the default branch against force pushes on the remote"
}

// shortOwn is the one line for hooks of the project's own, where there
// are any: why Ledger can't confirm them, and that init says what to do.
func (s Status) shortOwn() string {
	own := s.ownFaults()
	if len(own) == 0 {
		return ""
	}
	why := "core.hooksPath is " + s.hooksPath
	if s.ledgers {
		why = andList(ownWhys(own))
	}
	return "Ledger can't confirm git's hooks check the record: " + why + "; ledger init says what each must run"
}

// fullOwn is what hooks of the project's own must run, where there are
// any, each in the file to change, calling the ledger at binary.
func (s Status) fullOwn(binary string) string {
	own := s.ownFaults()
	if len(own) == 0 {
		return ""
	}
	ledger := "ledger"
	if binary != "" {
		ledger = Quote(binary)
	}
	advice := hookAdvice(own, ledger)
	if s.lefthook {
		advice = lefthookAdvice(own, ledger)
	}
	if s.inTree {
		advice += "; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote"
	}
	return "Ledger can't confirm git's hooks check the record: " + andList(ownWhys(own)) + "; " + advice
}

// hookAdvice is what each of the hooks own must run, in the file to change,
// calling ledger, a shell word.
func hookAdvice(own []fault, ledger string) string {
	runs := make([]string, len(own))
	pushes := false
	for i, f := range own {
		runs[i] = f.source + " run `" + ledger + " " + Call{}.command(f.name) + "`"
		pushes = pushes || f.name == PrePush
	}
	advice := "make " + andList(runs) + ", " + eachBefore(own)
	if pushes {
		advice += ", pre-push given git's stdin, saved first where another command reads it too, such as Git LFS"
	}
	return advice
}

// lefthookAdvice is what each of the hooks own must run where lefthook
// makes them: a command in lefthook.yml, which lefthook runs through sh -c,
// so pre-push takes git's arguments as {1} {2}, and its stdin by
// use_stdin.
func lefthookAdvice(own []fault, ledger string) string {
	runs := make([]string, len(own))
	pushes := false
	for i, f := range own {
		command := "hook " + f.name
		if f.name == PrePush {
			command, pushes = "hook pre-push {1} {2}", true
		}
		runs[i] = f.name + " run `" + ledger + " " + command + "`"
	}
	advice := "in lefthook.yml, make " + andList(runs)
	if pushes {
		advice += ", pre-push's with use_stdin: true"
	}
	return advice + ", " + eachBefore(own)
}

// eachBefore says the hooks own run their line before anything else.
func eachBefore(own []fault) string {
	if len(own) > 1 {
		return "each before anything else"
	}
	return "before anything else"
}

// ownWhys say why Ledger can't confirm each hook of the project's own.
func ownWhys(own []fault) []string {
	why := make([]string, len(own))
	for i, f := range own {
		why[i] = f.path + " isn't Ledger's"
		if f.kind == missing {
			why[i] = f.path + " isn't there"
		}
	}
	return why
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

// entriesOf are the faults of the kinds, in the order of the hooks.
func (s Status) entriesOf(kinds ...entryKind) []entryFault {
	return slices.DeleteFunc(slices.Clone(s.entries), func(f entryFault) bool { return !slices.Contains(kinds, f.kind) })
}

// unwrittenLine says which of Ledger's entries init must write, where any:
// missing, or not as Ledger writes them now.
func (s Status) unwrittenLine() string {
	faults := s.entriesOf(entryMissing, entryStale)
	if len(faults) == 0 {
		return ""
	}
	names, why := make([]string, len(faults)), make([]string, len(faults))
	for i, f := range faults {
		names[i], why[i] = f.hook, Entry(f.hook)+" isn't as Ledger writes it now"
		if f.kind == entryMissing {
			why[i] = Entry(f.hook) + " isn't in git's config"
		}
	}
	return off(names) + andList(why) + "; run ledger init"
}

// disabledLine says which of Ledger's entries are disabled, where any, and
// how to enable them, which init never does, since someone disabled them on
// purpose.
func (s Status) disabledLine() string {
	faults := s.entriesOf(entryDisabled)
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
	for _, f := range s.entriesOf(entryLost) {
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

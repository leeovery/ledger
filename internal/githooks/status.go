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
type Status struct {
	none      bool   // core.hooksPath is empty, so git runs no hooks
	ledgers   bool   // the hooks are in git's own folder, where ledger init writes Ledger's
	hooksPath string // core.hooksPath, where it is set
	inTree    bool   // git runs hooks from a folder in the working tree
	lapsing   bool   // Ledger's own hooks, but in the working tree, where a reset takes them away
	faults    []fault
}

// fault is one of the three hooks that isn't Ledger's own, there and
// running.
type fault struct {
	name     string // the hook's
	path     string // the hook git runs, as shown
	source   string // the file to change so it calls Ledger, as shown
	inTree   bool   // source is in the working tree
	noSource bool   // nothing is at source yet
	lefthook bool   // the hook git runs is lefthook's
	binary   string // the ledger a hook of Ledger's calls, where that is the fault
	kind     faultKind
}

type faultKind int

const (
	fine        faultKind = iota
	missing               // no file of the name
	notRunnable           // Ledger's hook, but git can't execute it
	lostBinary            // Ledger's hook, calling a ledger that isn't there
	lfsStock              // Git LFS's own pre-push, which ledger init folds into Ledger's
	lfsSkipped            // Ledger's pre-push, not running Git LFS's where the repository uses it, and git-lfs is installed
	lfsAbsent             // Ledger's pre-push, not running Git LFS's where the repository uses it, as git-lfs isn't installed
	lfsStops              // Ledger's pre-push running Git LFS's, where git-lfs isn't installed, so every push stops
	foreign               // a hook that isn't Ledger's own
)

// Read is the status of the hooks of the repository whose checkout's root
// is repo.Dir.
func Read(ctx context.Context, repo git.Repo) (Status, error) {
	p, err := Locate(ctx, repo)
	if err != nil {
		return Status{}, err
	}
	return p.Status(), nil
}

// Status is whether the hooks git runs from the place are Ledger's own:
// pre-commit, pre-merge-commit and pre-push each there, executable, and as
// init writes them, calling a ledger that is there, and pre-push running
// Git LFS's where the repository uses it and git-lfs is installed; and in a
// folder outside the working tree, where no reset can take them away.
func (p Place) Status() Status {
	return p.StatusWriting(nil)
}

// StatusWriting is Status once each script in scripts, keyed by its hook's
// name, is written in Dir, executable, as init writes Ledger's hooks: it
// reads them in place of what is on disk, so what init leaves can be said
// before it writes.
func (p Place) StatusWriting(scripts map[string][]byte) Status {
	if p.none() {
		return Status{none: true}
	}
	s := Status{ledgers: p.Ledgers(), hooksPath: p.HooksPath, inTree: p.inWorkingTree()}
	for _, name := range Names() {
		path := filepath.Join(p.Dir, name)
		script, kind, binary := p.examine(name, path, scripts)
		if kind == fine {
			continue
		}
		source := p.source(name)
		s.faults = append(s.faults, fault{
			name: name, path: p.Shown(path), source: p.Shown(source), inTree: p.inTree(source), noSource: unmade(source, path, scripts[name]),
			lefthook: strings.Contains(string(script), "lefthook"), binary: binary, kind: kind,
		})
	}
	if len(s.faults) == 0 && !s.inTree {
		return Status{}
	}
	s.lapsing = len(s.faults) == 0
	return s
}

// examine reads the hook of the name at path, or in scripts, as hook
// does: its script, what keeps it from being Ledger's own, running, as the
// place uses Git LFS; and, where Ledger's calls a ledger that isn't there,
// which. A hook that can't be
// read, or a link that leads nowhere, isn't Ledger's.
func (p Place) examine(name, path string, scripts map[string][]byte) ([]byte, faultKind, string) {
	script, kind, runnable := hook(name, path, scripts)
	if kind != fine {
		return script, kind, ""
	}
	call, ok := ParseHook(name, script)
	switch {
	case !ok && name == PrePush && IsLFSStock(PrePush, script):
		return script, lfsStock, ""
	case !ok:
		return script, foreign, ""
	case !runnable:
		return script, notRunnable, ""
	case !Runnable(call.Binary):
		return script, lostBinary, call.Binary
	case call.LFS && !p.LFSInstalled:
		return script, lfsStops, ""
	case name == PrePush && p.LFS && !call.LFS && p.LFSInstalled:
		return script, lfsSkipped, ""
	case name == PrePush && p.LFS && !call.LFS:
		return script, lfsAbsent, ""
	}
	return script, fine, ""
}

// hook is the script of the hook of the name at path, and whether git can
// run it: the one scripts holds, to be written executable, where it holds
// one, else what is on disk. Its kind is missing where nothing is there,
// and foreign where it can't be read; else fine.
func hook(name, path string, scripts map[string][]byte) ([]byte, faultKind, bool) {
	if script, ok := scripts[name]; ok {
		return script, fine, true
	}
	there, err := There(path)
	if err == nil && !there {
		return nil, missing, false
	}
	script, err := os.ReadFile(path)
	if err != nil {
		return nil, foreign, false
	}
	return script, fine, Runnable(path)
}

// unmade reports whether nothing is at source, the file to change, nor
// will be once script, where there is one, is written at path, the hook
// git runs.
func unmade(source, path string, script []byte) bool {
	if script != nil && source == path {
		return false
	}
	there, err := There(source)
	return err == nil && !there
}

// On reports whether git's hooks are Ledger's own, running.
func (s Status) On() bool {
	return !s.none && !s.lapsing && len(s.faults) == 0
}

// checks reports whether git's hooks check the record: on, or Ledger's
// own, with pre-push's Git LFS's alone at fault.
func (s Status) checks() bool {
	return !s.none && !s.lapsing && !slices.ContainsFunc(s.faults, func(f fault) bool {
		return s.own(f) || !slices.Contains([]faultKind{lfsSkipped, lfsAbsent, lfsStops}, f.kind)
	})
}

// Reports word what's wrong with git's hooks, a line for each kind of
// trouble, as check and the summary say it at every commit and session
// start: for hooks of the project's own, one short line, pointing to init
// for what each must run. There are none where the hooks are on.
func (s Status) Reports() []string {
	if s.On() {
		return nil
	}
	return s.reports(s.shortOwn(), s.lapsingLine())
}

// HookReports are Reports as ledger hook says them, run by the very hook
// in question: without the lines saying Ledger can't confirm git's hooks,
// which there would only be noise.
func (s Status) HookReports() []string {
	if s.On() {
		return nil
	}
	return s.reports("", "")
}

// InitReports are Reports as init words them, once: for hooks of the
// project's own, what each must run, calling the ledger at binary, the
// one on the PATH, or by name where it isn't known.
func (s Status) InitReports(binary string) []string {
	if s.On() {
		return nil
	}
	return s.reports(s.fullOwn(binary), s.lapsingLine())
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

// reports are the lines saying what's wrong, own being the line for the
// project's own hooks, where there are any, and lapsing the line for
// Ledger's own in the working tree, where they are there.
func (s Status) reports(own, lapsing string) []string {
	if s.none {
		return []string{"git hooks are off, so nothing checks the record before a commit or a push: core.hooksPath is empty, so git runs no hooks; " +
			"unset it with git config --unset core.hooksPath, then run ledger init"}
	}
	lines := []string{s.offLine()}
	lines = append(lines, s.lostLines()...)
	lines = append(lines, s.lfsLine(), lapsing, own)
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
		case fine, lostBinary, lfsSkipped, lfsAbsent, lfsStops, foreign:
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
	return "git hooks are off, so nothing checks the record before " + strings.Join(operations(names, "a "), " or ") + ": " +
		andList(why) + "; " + andList(mends)
}

// lostLines say which of Ledger's hooks call a ledger that isn't there, a
// line for each such ledger, naming it once: each such hook fails.
func (s Status) lostLines() []string {
	var binaries []string
	byBinary := make(map[string][]fault)
	for _, f := range s.faults {
		if f.kind != lostBinary || s.own(f) {
			continue
		}
		if _, seen := byBinary[f.binary]; !seen {
			binaries = append(binaries, f.binary)
		}
		byBinary[f.binary] = append(byBinary[f.binary], f)
	}
	lines := make([]string, 0, len(binaries))
	for _, binary := range binaries {
		var paths, names []string
		for _, f := range byBinary[binary] {
			paths, names = append(paths, f.path), append(names, f.name)
		}
		calls, them := " calls ", "it"
		if len(paths) > 1 {
			calls, them = " call ", "them"
		}
		lines = append(lines, andList(paths)+calls+binary+", which isn't there, so every "+andList(operations(names, ""))+
			" fails until ledger init rewrites "+them)
	}
	return lines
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
		case fine, missing, notRunnable, lostBinary, lfsStock, foreign:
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
// any, each in the file to change, calling the ledger at binary as caller
// says: chosen hook by hook, from the file git runs, as lefthook's or a
// shell script.
func (s Status) fullOwn(binary string) string {
	own := s.ownFaults()
	if len(own) == 0 {
		return ""
	}
	var shell, lefthook []fault
	for _, f := range own {
		if f.lefthook {
			lefthook = append(lefthook, f)
		} else {
			shell = append(shell, f)
		}
	}
	var advices []string
	if len(shell) > 0 {
		advices = append(advices, hookAdvice(shell, binary))
	}
	if len(lefthook) > 0 {
		advices = append(advices, lefthookAdvice(lefthook))
	}
	advice := strings.Join(advices, "; ")
	if s.inTree {
		advice += "; a hook kept in the working tree lapses on a reset to before it existed, so protect the default branch against force pushes on the remote"
	}
	return "Ledger can't confirm git's hooks check the record: " + andList(ownWhys(own)) + "; " + advice
}

// caller is the shell word a line in the file to change for f calls the
// ledger at binary by: its name in a file in the working tree, which is
// committed, while each machine's ledger lives where it lives; its full
// path in git's own folder or outside the working tree, as Ledger's own
// hooks call it; and its name where the path isn't known.
func caller(f fault, binary string) string {
	if binary == "" || f.inTree {
		return "ledger"
	}
	return quote(binary)
}

// hookAdvice is what each of the hooks own must run, in the file to change,
// calling the ledger at binary as caller says. Each is a line of a shell
// script, so it ends || exit 1: its failure then stops the hook, even
// without set -e.
func hookAdvice(own []fault, binary string) string {
	runs := make([]string, len(own))
	pushes := false
	for i, f := range own {
		runs[i] = f.source + " run `" + caller(f, binary) + " " + Call{}.command(f.name) + " || exit 1`"
		pushes = pushes || f.name == PrePush
	}
	advice := "make " + andList(runs) + ", " + eachBefore(own)
	if pushes {
		advice += ", pre-push given git's stdin, saved first where another command reads it too, such as Git LFS"
	}
	return advice + toCreate(own)
}

// toCreate says which of the files to change aren't there yet, and that
// each must be made executable, as git runs only a hook it can execute;
// nothing where all are there.
func toCreate(own []fault) string {
	var absent []string
	for _, f := range own {
		if f.noSource && !slices.Contains(absent, f.source) {
			absent = append(absent, f.source)
		}
	}
	switch len(absent) {
	case 0:
		return ""
	case 1:
		return "; " + absent[0] + " isn't there yet, so create it, executable"
	}
	return "; " + andList(absent) + " aren't there yet, so create them, executable"
}

// lefthookAdvice is what each of the hooks own must run where lefthook
// makes them: a command in lefthook.yml, which lefthook runs through sh -c,
// so pre-push takes git's arguments as {1} {2}, and its stdin by
// use_stdin. lefthook.yml is in the working tree, so each calls ledger by
// name; lefthook fails the hook where a command fails, so none needs
// || exit 1.
func lefthookAdvice(own []fault) string {
	const ledger = "ledger"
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

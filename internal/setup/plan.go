package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// filePerm is the permissions of a file init creates.
const filePerm fs.FileMode = 0o644

// dirPerm is the permissions of a folder init creates, whatever the umask,
// as its files' are.
const dirPerm fs.FileMode = 0o755

// plan is every write init makes, decided before the first.
type plan struct {
	root      string
	hooksCall binary         // the ledger Ledger's git hooks call
	place     githooks.Place // where git runs hooks from, found by gitHooks
	dirs      []string       // folders to make, outermost first
	files     []atomicfile.File
	// settings is .ledger.toml, where init writes it, put in place after
	// every other file: a repository holding it is set up, so an init that
	// fails before it can run again.
	settings atomicfile.File
	// mending is a repository already set up, where a file init can't add
	// Ledger's part to is left as it is, and the rest written.
	mending bool
	report  Report
}

// planFor plans setting proj up for owner: what it writes, and what it
// leaves as it was.
func planFor(ctx context.Context, repo git.Repo, proj project.Project, owner string, ledger binary) (plan, error) {
	p := plan{root: proj.Root, hooksCall: ledger, report: Report{Owner: owner, Binary: ledger.path}}
	err := p.ledger(owner, proj.Writes())
	if err == nil {
		err = p.ledgersOwn(ctx, repo)
	}
	if err != nil {
		return plan{}, err
	}
	return p, nil
}

// ledgersOwn plans Ledger's own parts beside the record in a fresh init:
// its git hooks, then its Claude Code files, as claudeParts lists them.
func (p *plan) ledgersOwn(ctx context.Context, repo git.Repo) error {
	if err := p.gitHooks(ctx, repo); err != nil {
		return err
	}
	for _, part := range claudeParts() {
		if err := part.plan(p); err != nil {
			return err
		}
	}
	return nil
}

// claudePart is one of Ledger's Claude Code files: the file a failure to
// write it names, and how init plans it.
type claudePart struct {
	name string
	plan func(*plan) error
}

// claudeParts are Ledger's Claude Code files, as both a fresh init and
// init in a repository already set up plan them: its hooks in the
// settings, and its section of CLAUDE.md.
func claudeParts() []claudePart {
	return []claudePart{
		{name: claudehooks.SettingsFile, plan: (*plan).claudeSettings},
		{name: claudesetup.File, plan: (*plan).claudeInstructions},
	}
}

// mendClaude plans and writes each of Ledger's Claude Code files in the
// repository at root, already set up, each on its own, once git's hooks
// are written. Whatever keeps one from being planned or written, it is
// skipped, saying why and to mend it, and the rest go on: the steps say
// what became of each.
func mendClaude(root string) []Step {
	var steps []Step
	for _, part := range claudeParts() {
		p := plan{root: root, mending: true}
		if err := part.plan(&p); err != nil {
			steps = append(steps, unwritten(part.name, err))
			continue
		}
		if err := p.write(); err != nil {
			steps = append(steps, p.unwrittenSteps(err)...)
			continue
		}
		steps = append(steps, p.report.Steps...)
	}
	return steps
}

// unwrittenSteps are p's steps once its write failed for err: each file it
// would have changed skipped, saying why.
func (p *plan) unwrittenSteps(err error) []Step {
	steps := slices.Clone(p.report.Steps)
	for i, s := range steps {
		if s.Action != ActionSkipped {
			steps[i] = unwritten(s.Path, err)
		}
	}
	return steps
}

// unwritten is the file at name, from the root, skipped for err, and what
// lets init write it.
func unwritten(name string, err error) Step {
	return Step{Path: name, Action: ActionSkipped, Detail: err.Error() + "; mend " + name + ", then ledger init"}
}

// ledger plans the settings, at format, the record's folder, its empty log,
// its folders and its three pages.
func (p *plan) ledger(owner string, format int) error {
	text, err := settings.Encode(settings.Settings{Format: format, Owner: owner})
	if err != nil {
		return err
	}
	p.settings = atomicfile.File{Path: p.at(settings.File), Data: text, Perm: filePerm}
	p.report.Steps = append(p.report.Steps, Step{Path: settings.File, Action: ActionCreated})
	p.dirs = append(p.dirs, p.at(project.Dir))
	p.create(project.LogPath, []byte{}, filePerm)
	for _, dir := range recordFolders() {
		p.folder(dir)
	}
	for _, page := range project.CurrentPicture(format) {
		p.create(page, []byte(pageText(page)), filePerm)
	}
	return nil
}

// recordFolders are the folders the record keeps its files in, from the
// root: the session files' and the research reports'.
func recordFolders() []string {
	return []string{project.SessionsDir, path.Join(project.Dir, "research")}
}

// missingFolders plans the record's folders that aren't there, as in a
// clone, where git keeps no empty folder.
func (p *plan) missingFolders() error {
	for _, dir := range recordFolders() {
		there, err := p.exists(dir)
		if err != nil {
			return err
		}
		if there {
			continue
		}
		if err := p.ensureFolder(p.at(project.Dir)); err != nil {
			return err
		}
		p.folder(dir)
	}
	return nil
}

// pageText is a new page: a heading, its file's name capitalised, such as
// "# Product" for product.md.
func pageText(page string) string {
	name := strings.TrimSuffix(path.Base(page), path.Ext(page))
	return "# " + strings.ToUpper(name[:1]) + name[1:] + "\n"
}

// gitHooks plans Ledger's git hooks in git's own hooks folder, as hookPlan
// says, calling p.hooksCall, pre-push running Git LFS's where the
// repository uses it and git-lfs is installed. Where core.hooksPath is set,
// git runs the project's own hooks, so it plans none. Where a hook must be
// written but p.hooksCall can't be called, it refuses.
func (p *plan) gitHooks(ctx context.Context, repo git.Repo) error {
	place, err := githooks.Locate(ctx, repo)
	if err != nil {
		return err
	}
	p.place = place
	if !place.Ledgers() {
		return nil
	}
	for _, name := range githooks.Names() {
		at := filepath.Join(place.Dir, name)
		call, step, err := hookPlan(name, at, p.hooksCall.path, place.LFS && place.LFSInstalled)
		if err != nil {
			return err
		}
		if step.Action == ActionSkipped {
			p.skip(place.Shown(at), step.Detail)
			continue
		}
		if call.Binary == "" {
			return p.hooksCall.unusable
		}
		if err := p.ensureFolder(place.Dir); err != nil {
			return err
		}
		p.change(place.Shown(at), atomicfile.File{Path: at, Data: []byte(call.Script(name)), Perm: githooks.Perm}, step)
	}
	return nil
}

// lfsNote is what init adds where Ledger's pre-push takes in Git LFS's.
const lfsNote = "; git lfs install will now say the pre-push hook already exists, which is expected"

// hookPlan is what init does with the hook of the name at the path at,
// for Ledger's hooks to call the ledger at binary, "" where none can be
// called, and pre-push to run Git LFS's where lfs says it must: the call to
// write, and the step. It writes Ledger's where none is
// there; Ledger's again where it calls another ledger, or one that isn't
// there, or pre-push must take in Git LFS's; and Ledger's in place of Git
// LFS's stock pre-push, running it, so a push stops where git-lfs isn't
// installed as LFS's own stops it. It skips any other, saying whether it is
// Ledger's.
// A hook that can't be read isn't Ledger's.
func hookPlan(name, at, binary string, lfs bool) (githooks.Call, Step, error) {
	lfs = lfs && name == githooks.PrePush
	there, err := githooks.There(at)
	if err != nil {
		return githooks.Call{}, Step{}, err
	}
	if !there {
		return githooks.Call{Binary: binary, LFS: lfs}, Step{Action: ActionCreated}, nil
	}
	script, _ := os.ReadFile(at) // a hook that can't be read reads as nothing, which isn't Ledger's
	if call, ledgers := githooks.ParseHook(name, script); ledgers {
		return rewritePlan(call, binary, lfs)
	}
	if name == githooks.PrePush && githooks.IsLFSStock(name, script) {
		return githooks.Call{Binary: binary, LFS: true}, Step{Action: ActionReplaced, Detail: "Git LFS's, with Ledger's, which runs Git LFS's once its check passes" + lfsNote}, nil
	}
	return githooks.Call{}, Step{Action: ActionSkipped, Detail: "a hook of that name is already there, and isn't Ledger's"}, nil
}

// rewritePlan is what init does with Ledger's own hook making call: write
// it again, calling binary, where it calls another ledger, or one that
// isn't there, or, lfs being set, doesn't run Git LFS's, or an older Ledger
// wrote it; else leave it.
func rewritePlan(call githooks.Call, binary string, lfs bool) (githooks.Call, Step, error) {
	moved := binary != "" && call.Binary != binary
	lost := !githooks.Runnable(call.Binary)
	lfsAdded := lfs && !call.LFS
	if !moved && !lost && !lfsAdded && !call.Older {
		return call, Step{Action: ActionSkipped, Detail: "Ledger's hook is already there"}, nil
	}
	var why []string
	if moved || lost {
		why = append(why, "to call "+binary)
	}
	if lfsAdded {
		why = append(why, "to run Git LFS's too")
	}
	if call.Older {
		why = append(why, "to pass with a warning where its ledger is gone")
	}
	detail := "Ledger's, " + strings.Join(why, " and ")
	if lfsAdded {
		detail += lfsNote
	}
	return githooks.Call{Binary: binary, LFS: call.LFS || lfsAdded}, Step{Action: ActionRewritten, Detail: detail}, nil
}

// binary is the ledger Ledger's git hooks call: path, the first on the
// PATH, where it is this ledger; else "", and why it can't be called.
type binary struct {
	path     string
	unusable error
}

// gitCall is a way git calls a ledger, as a refusal to set it up words it.
type gitCall struct {
	caller string // what would call it, as "the git hooks init writes"
	undone string // what was left undone, as "it wrote nothing"
	// fixNone and fixOther say what lets it be set up: where no ledger is on
	// the PATH, and where another is first on it.
	fixNone, fixOther string
}

// hooksCall is Ledger's git hooks calling a ledger.
var hooksCall = gitCall{
	caller:   "the git hooks init writes",
	undone:   "it wrote nothing",
	fixNone:  "put ledger on the PATH, then ledger init",
	fixOther: "run ledger init as the ledger on the PATH, or put this one first on it",
}

// hookLedger is the ledger Ledger's git hooks call, as calledLedger finds it.
func hookLedger(onPath, self string) binary {
	return calledLedger(onPath, self, hooksCall)
}

// calledLedger is the ledger git calls, the way c says: the first on the
// PATH, at onPath, as the PATH gives it, where it is this ledger, at self,
// their links resolved. Git calling another would run another ledger's
// code.
func calledLedger(onPath, self string, c gitCall) binary {
	if onPath == "" {
		return binary{unusable: &refusedError{
			why: fmt.Sprintf("ledger isn't on the PATH, so %s would have nothing to call, and %s", c.caller, c.undone),
			fix: c.fixNone,
		}}
	}
	if resolved(onPath) != resolved(self) {
		return binary{unusable: &refusedError{
			why: fmt.Sprintf("the ledger first on the PATH is %s, not this one, %s, so %s would run another, and %s", onPath, self, c.caller, c.undone),
			fix: c.fixOther,
		}}
	}
	return binary{path: onPath}
}

// resolved is path with its links resolved, or path where they can't be.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// claudeSettings plans Ledger's Claude Code hooks, merged into the
// project's settings. Settings it can't read are unaddable.
func (p *plan) claudeSettings() error {
	name := claudehooks.SettingsFile
	f, err := p.read(name)
	if err != nil {
		return p.leave(err)
	}
	text, added, err := claudehooks.Merge(f.text)
	if err != nil {
		return p.cantAdd(unaddable{
			name:    name,
			refusal: fmt.Sprintf("can't add Ledger's hooks to Claude Code's settings, so nothing was written: %v", err),
			skip:    fmt.Sprintf("Ledger's hooks can't be added: %v", err),
			fix:     "mend " + name + ", then ledger init",
		})
	}
	switch {
	case !f.there:
		if err := p.ensureFolder(p.at(path.Dir(name))); err != nil {
			return err
		}
		p.create(name, text, filePerm)
	case len(added) == 0:
		p.skip(name, "Ledger's hooks are already there")
	default:
		p.change(name, f.write(text), Step{Action: ActionMerged, Detail: "added Ledger's " + claudehooks.Events(added) + " hooks"})
	}
	return nil
}

// claudeInstructions plans Ledger's section of the project's CLAUDE.md, at
// its end: in .claude/CLAUDE.md where that is the project's only one, else
// in the root's. Where either already holds the section, it adds none, and
// the other needn't be readable; else one it can't read is unaddable.
func (p *plan) claudeInstructions() error {
	root, rootErr := p.read(claudesetup.File)
	inDir, dirErr := p.read(claudesetup.DirFile)
	name, f := claudesetup.File, root
	if !root.there && inDir.there {
		name, f = claudesetup.DirFile, inDir
	}
	switch {
	case rootErr == nil && claudesetup.HasSection(root.text):
		p.skip(claudesetup.File, "its section on the design record is already there")
	case dirErr == nil && claudesetup.HasSection(inDir.text):
		p.skip(claudesetup.DirFile, "its section on the design record is already there")
	case rootErr != nil:
		return p.leave(rootErr)
	case dirErr != nil:
		return p.leave(dirErr)
	case !f.there:
		p.create(name, []byte(claudesetup.Section), filePerm)
	default:
		p.change(name, f.write(appended(f.text, claudesetup.Section)), Step{Action: ActionAppended, Detail: "Ledger's section on the design record"})
	}
	return nil
}

// appended is text with section after it, a blank line between.
func appended(text []byte, section string) []byte {
	out := slices.Clone(text)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	if len(out) > 0 {
		out = append(out, '\n')
	}
	return append(out, section...)
}

// unaddable is a file init can't add Ledger's part to: what a fresh init
// refuses with, why init in a repository already set up leaves it, and
// what lets init add it.
type unaddable struct {
	name, refusal, skip, fix string
}

// unaddableError is a file read can't give, being unaddable.
type unaddableError struct{ unaddable }

func (e *unaddableError) Error() string { return e.refusal }

// unreadable is the file at name, which can't be read for err, as a link
// that leads nowhere or a file without read permission can't.
func unreadable(name string, err error) *unaddableError {
	return &unaddableError{unaddable{
		name:    name,
		refusal: fmt.Sprintf("can't read %s, so init can't add Ledger's part to it, and wrote nothing: %v", name, err),
		skip:    fmt.Sprintf("it can't be read, so Ledger's part can't be added to it: %v", err),
		fix:     "mend " + name + ", then ledger init",
	}}
}

// leave is what init does with a file read failed on, as cantAdd says;
// any other error is a failure to plan.
func (p *plan) leave(err error) error {
	if u, ok := errors.AsType[*unaddableError](err); ok {
		return p.cantAdd(u.unaddable)
	}
	return err
}

// cantAdd refuses the file u names, writing nothing, in a fresh init; in
// a repository already set up, it leaves the file as it is, saying why and
// what to do, so the rest is still written.
func (p *plan) cantAdd(u unaddable) error {
	if !p.mending {
		return &refusedError{why: u.refusal, fix: u.fix}
	}
	p.skip(u.name, u.skip+"; "+u.fix)
	return nil
}

// exists reports whether anything is at name, from the root: a file, a
// folder, or a link, even one that leads nowhere.
func (p *plan) exists(name string) (bool, error) {
	return existsAt(p.at(name))
}

// existsAt reports whether anything is at the path at: a file, a folder, or
// a link, even one that leads nowhere.
func existsAt(at string) (bool, error) {
	_, err := os.Lstat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// current is a file init adds to, as it found it.
type current struct {
	there bool
	text  []byte // nil where it isn't there
	at    string // where it is on disk, through any link
	perm  fs.FileMode
}

// write is the file's new text, written where it is, so a link to it stays
// a link.
func (f current) write(text []byte) atomicfile.File {
	return atomicfile.File{Path: f.at, Data: text, Perm: f.perm}
}

// read is the file at name, from the root, as it is now, followed through
// any link. Every failure is unaddable: what isn't a file, and what can't
// be read.
func (p *plan) read(name string) (current, error) {
	there, err := p.exists(name)
	if err != nil {
		return current{}, unreadable(name, err)
	}
	if !there {
		return current{}, nil
	}
	at, err := filepath.EvalSymlinks(p.at(name))
	if err != nil {
		return current{}, unreadable(name, err)
	}
	info, err := os.Stat(at)
	if err != nil {
		return current{}, unreadable(name, err)
	}
	if !info.Mode().IsRegular() {
		return current{}, &unaddableError{unaddable{
			name:    name,
			refusal: fmt.Sprintf("%s isn't a file, so init can't add Ledger's part to it, and wrote nothing", name),
			skip:    "it isn't a file, so Ledger's part can't be added to it",
			fix:     "move " + name + " aside, then ledger init",
		}}
	}
	text, err := os.ReadFile(at)
	if err != nil {
		return current{}, unreadable(name, err)
	}
	return current{there: true, text: text, at: at, perm: info.Mode().Perm()}, nil
}

// ensureFolder plans the folder at the path full, where it isn't there and
// isn't planned already.
func (p *plan) ensureFolder(full string) error {
	if slices.Contains(p.dirs, full) {
		return nil
	}
	_, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		p.dirs = append(p.dirs, full)
		return nil
	}
	return err
}

// folder plans a folder init creates, and reports it.
func (p *plan) folder(name string) {
	p.dirs = append(p.dirs, p.at(name))
	p.report.Steps = append(p.report.Steps, Step{Path: name + "/", Action: ActionCreated})
}

// recordPaths are the paths of the record p writes, from the root:
// .ledger.toml, and the files and folders under .ledger/; a folder's ends
// in /.
func (p *plan) recordPaths() []string {
	var paths []string
	for _, s := range p.report.Steps {
		if s.Path == settings.File || strings.HasPrefix(s.Path, project.Dir+"/") {
			paths = append(paths, s.Path)
		}
	}
	return paths
}

// create plans a file init creates.
func (p *plan) create(name string, text []byte, perm fs.FileMode) {
	p.change(name, atomicfile.File{Path: p.at(name), Data: text, Perm: perm}, Step{Action: ActionCreated})
}

// change plans the file at name, from the root, written as f, and reports
// it as step says.
func (p *plan) change(name string, f atomicfile.File, step Step) {
	p.files = append(p.files, f)
	step.Path = name
	p.report.Steps = append(p.report.Steps, step)
}

// skip reports a file init leaves as it was, and why.
func (p *plan) skip(name, why string) {
	p.report.Steps = append(p.report.Steps, Step{Path: name, Action: ActionSkipped, Detail: why})
}

// at is the path on disk of name, a path from the root.
func (p *plan) at(name string) string {
	return filepath.Join(p.root, filepath.FromSlash(name))
}

// write makes the planned folders, then writes every planned file together.
// Where a write fails, it removes the folders it made that are still empty.
func (p *plan) write() error {
	var made []string
	for _, dir := range p.dirs {
		if err := makeDir(dir); err != nil {
			unmake(made)
			return fmt.Errorf("%w; nothing was written", err)
		}
		made = append(made, dir)
	}
	if err := atomicfile.WriteAll(p.writes()); err != nil {
		unmake(made)
		return err
	}
	return nil
}

// writes are the planned files, in the order they are put in place:
// .ledger.toml last, where init writes it.
func (p *plan) writes() []atomicfile.File {
	if p.settings.Path == "" {
		return slices.Clone(p.files)
	}
	return append(slices.Clone(p.files), p.settings)
}

// makeDir makes the folder dir, its permissions dirPerm whatever the umask.
func makeDir(dir string) error {
	if err := os.Mkdir(dir, dirPerm); err != nil {
		return err
	}
	if err := os.Chmod(dir, dirPerm); err != nil {
		return errors.Join(err, os.Remove(dir))
	}
	return nil
}

// unmake removes the folders made, innermost first. A folder WriteAll put a
// file in isn't empty, so it stays, as WriteAll's error says.
func unmake(made []string) {
	for _, dir := range slices.Backward(made) {
		_ = os.Remove(dir)
	}
}

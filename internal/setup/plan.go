package setup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// ClaudeFile is the project's instructions for Claude, from the
// repository's root.
const ClaudeFile = "CLAUDE.md"

// claudeHeading opens Ledger's section of CLAUDE.md, and tells init it is
// there already.
const claudeHeading = "## The design record"

// claudeSection is what init adds to CLAUDE.md: a pointer to the practice,
// which ledger agent prints from the binary, so an upgrade reaches every
// project.
const claudeSection = claudeHeading + `

The design record is kept with Ledger, in ` + "`" + project.Dir + "/`" + `.

- ` + "`ledger agent`" + ` prints how to keep it; the session-start hook prints the same at each start and after each compaction.
- Only ` + "`ledger add`" + ` writes the record. Never edit ` + "`" + project.LogPath + "`" + `.
`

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
	hooks    map[string][]byte // Ledger's git hooks it writes, by name
	report   Report
}

// written is what init reports once the plan is written: each file, and
// git's hooks as they are on disk.
func (p plan) written() Report {
	r := p.report
	r.Hooks = p.place.Status()
	return r
}

// previewed is what init would report once the plan is written: each file,
// and git's hooks as the plan would leave them.
func (p plan) previewed() Report {
	r := p.report
	r.Hooks = p.place.StatusWriting(p.hooks)
	return r
}

// planFor plans setting proj up for owner: what it writes, and what it
// leaves as it was.
func planFor(ctx context.Context, repo git.Repo, proj project.Project, owner string, ledger binary) (plan, error) {
	p := plan{root: proj.Root, hooksCall: ledger, report: Report{Owner: owner, Binary: ledger.path}}
	err := p.ledger(owner, proj.Writes())
	if err == nil {
		err = p.gitHooks(ctx, repo)
	}
	if err == nil {
		err = p.claudeSettings()
	}
	if err == nil {
		err = p.claudeInstructions()
	}
	if err != nil {
		return plan{}, err
	}
	return p, nil
}

// ledger plans the settings, at format, the record's folder, its empty log,
// its folders and its three pages.
func (p *plan) ledger(owner string, format int) error {
	if err := p.ensureAbsent(settings.File); err != nil {
		return err
	}
	text, err := settings.Encode(settings.Settings{Format: format, Owner: owner, PageLimit: settings.DefaultPageLimit})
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
	for _, page := range project.CurrentPicture() {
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
	if err := p.ensureFolder(p.at(project.Dir)); err != nil {
		return err
	}
	for _, dir := range recordFolders() {
		there, err := p.exists(dir)
		if err != nil {
			return faultAt(dir, err)
		}
		if !there {
			p.folder(dir)
		}
	}
	return nil
}

// pageText is a new page: a heading, its file's name capitalised, such as
// "# Product" for product.md. The plan's "where we are" part, which the
// practice says to rewrite in place, comes with it.
func pageText(page string) string {
	name := strings.TrimSuffix(path.Base(page), path.Ext(page))
	text := "# " + strings.ToUpper(name[:1]) + name[1:] + "\n"
	if name == "plan" {
		text += "\n## Where we are\n"
	}
	return text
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
	if err := p.ensureFolder(place.Dir); err != nil {
		return err
	}
	p.hooks = make(map[string][]byte)
	for _, name := range githooks.Names() {
		at := filepath.Join(place.Dir, name)
		call, step, err := hookPlan(name, at, p.hooksCall.path, place.LFS && place.LFSInstalled)
		if err != nil {
			return faultAt(place.Shown(at), err)
		}
		if step.Action == ActionSkipped {
			p.skip(place.Shown(at), step.Detail)
			continue
		}
		if call.Binary == "" {
			return p.hooksCall.unusable
		}
		script := []byte(call.Script(name))
		p.hooks[name] = script
		p.change(place.Shown(at), atomicfile.File{Path: at, Data: script, Perm: githooks.Perm}, step)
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
// isn't there, or, lfs being set, doesn't run Git LFS's; else leave it.
func rewritePlan(call githooks.Call, binary string, lfs bool) (githooks.Call, Step, error) {
	moved := binary != "" && call.Binary != binary
	lost := !githooks.Runnable(call.Binary)
	lfsAdded := lfs && !call.LFS
	if !moved && !lost && !lfsAdded {
		return call, Step{Action: ActionSkipped, Detail: "Ledger's hook is already there"}, nil
	}
	var why []string
	if moved || lost {
		why = append(why, "to call "+binary)
	}
	if lfsAdded {
		why = append(why, "to run Git LFS's too")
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

// hookLedger is the ledger Ledger's git hooks call: the first on the PATH,
// at onPath, as the PATH gives it, where it is this ledger, at self, their
// links resolved. A hook calling another would run another ledger's checks.
func hookLedger(onPath, self string) binary {
	if onPath == "" {
		return binary{unusable: &refusedError{
			why: "ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing",
			fix: "put ledger on the PATH, then ledger setup again",
		}}
	}
	if resolved(onPath) != resolved(self) {
		return binary{unusable: &refusedError{
			why: fmt.Sprintf("the ledger first on the PATH is %s, not this one, %s, so the git hooks init writes would run another, and it wrote nothing", onPath, self),
			fix: "put this ledger first on the PATH, or run the one there, then ledger setup again",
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
// project's settings. It refuses settings it can't read.
func (p *plan) claudeSettings() error {
	name := claudehooks.SettingsFile
	if err := p.ensureFolder(p.at(path.Dir(name))); err != nil {
		return err
	}
	f, err := p.read(name)
	if err != nil {
		return err
	}
	text, added, err := claudehooks.Merge(f.text)
	if err != nil {
		return &refusedError{
			why: fmt.Sprintf("can't add Ledger's hooks to Claude Code's settings, so nothing was written: %v", err),
			fix: "mend " + name + ", then ledger setup again",
		}
	}
	switch {
	case !f.there:
		p.create(name, text, filePerm)
	case len(added) == 0:
		p.skip(name, "Ledger's hooks are already there")
	default:
		p.change(name, f.write(text), Step{Action: ActionMerged, Detail: "added Ledger's " + events(added) + " hooks"})
	}
	return nil
}

// events names the events the hooks run on, each once: "SessionStart and
// PreToolUse".
func events(hooks []claudehooks.Hook) string {
	var names []string
	for _, h := range hooks {
		if !slices.Contains(names, h.Event) {
			names = append(names, h.Event)
		}
	}
	return strings.Join(names, " and ")
}

// claudeInstructions plans Ledger's section of CLAUDE.md, at its end, where
// it isn't there already.
func (p *plan) claudeInstructions() error {
	f, err := p.read(ClaudeFile)
	if err != nil {
		return err
	}
	switch {
	case !f.there:
		p.create(ClaudeFile, []byte(claudeSection), filePerm)
	case slices.Contains(strings.Split(strings.ReplaceAll(string(f.text), "\r\n", "\n"), "\n"), claudeHeading):
		p.skip(ClaudeFile, "its section on the design record is already there")
	default:
		p.change(ClaudeFile, f.write(appended(f.text, claudeSection)), Step{Action: ActionAppended, Detail: "Ledger's section on the design record"})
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
// any link. It refuses what isn't a file, and a path it can't follow or
// read, as faultAt says.
func (p *plan) read(name string) (current, error) {
	there, err := p.exists(name)
	if err != nil {
		return current{}, faultAt(name, err)
	}
	if !there {
		return current{}, nil
	}
	// Stat first: it says ELOOP for a link round to itself, where
	// EvalSymlinks gives an error of no kind.
	info, err := os.Stat(p.at(name))
	if err != nil {
		return current{}, faultAt(name, err)
	}
	at, err := filepath.EvalSymlinks(p.at(name))
	if err != nil {
		return current{}, faultAt(name, err)
	}
	if !info.Mode().IsRegular() {
		return current{}, &refusedError{
			why: fmt.Sprintf("%s isn't a file, so init can't add Ledger's part to it, and wrote nothing", name),
			fix: "move " + name + " aside, then ledger setup again",
		}
	}
	text, err := os.ReadFile(at)
	if err != nil {
		return current{}, faultAt(name, err)
	}
	return current{there: true, text: text, at: at, perm: info.Mode().Perm()}, nil
}

// ensureFolder plans the folder at the path full, where it isn't there and
// isn't planned already. It refuses what is there but isn't a folder,
// through any link, or is a folder init can't look in, as faultAt says.
func (p *plan) ensureFolder(full string) error {
	if slices.Contains(p.dirs, full) {
		return nil
	}
	shown := p.shown(full)
	_, err := os.Lstat(full)
	if errors.Is(err, fs.ErrNotExist) {
		p.dirs = append(p.dirs, full)
		return nil
	}
	if err != nil {
		return faultAt(shown, err)
	}
	info, err := os.Stat(full)
	if err != nil {
		return faultAt(shown, err)
	}
	if !info.IsDir() {
		return &refusedError{
			why: shown + " is a file where init needs a folder, so it can't set the project up, and wrote nothing",
			fix: "move " + shown + " aside, then ledger setup again",
		}
	}
	return faultAt(shown, syscall.Access(full, accessSearch))
}

// Access modes, as access(2) takes them: a folder searched, to reach what
// is in it, and written in.
const (
	accessSearch = 0o1
	accessWrite  = 0o2
)

// ensureWritable refuses a folder init writes a file or a folder into that
// it can't write in, as its permissions stand, before anything is written.
// A folder it makes, it can.
func (p *plan) ensureWritable() error {
	var into []string
	for _, f := range p.writes() {
		into = append(into, filepath.Dir(f.Path))
	}
	for _, dir := range p.dirs {
		into = append(into, filepath.Dir(dir))
	}
	for _, dir := range into {
		if slices.Contains(p.dirs, dir) {
			continue
		}
		if err := unwritable(p.shown(dir), syscall.Access(dir, accessSearch|accessWrite)); err != nil {
			return err
		}
	}
	return nil
}

// unwritable is the refusal for a folder, shown, that err says init can't
// write in: its permissions, or a volume mounted read-only. It is nil for
// nil, and any other error as it is.
func unwritable(shown string, err error) error {
	switch {
	case errors.Is(err, syscall.EROFS):
		return &refusedError{
			why: shown + " is on a volume mounted read-only, so init can't write in it, and wrote nothing",
			fix: "mount the volume " + shown + " is on so it can be written, then ledger setup again",
		}
	case errors.Is(err, fs.ErrPermission):
		return &refusedError{
			why: shown + " is a folder init can't write in, as its permissions stand, so it wrote nothing",
			fix: "mend the permissions of " + shown + ", then ledger setup again",
		}
	}
	return err
}

// ensureAbsent refuses anything at name, from the root, where init creates
// a file: it is there, though the setup found none, so it is a link that
// leads nowhere, or round to itself, which the new file would replace.
func (p *plan) ensureAbsent(name string) error {
	there, err := p.exists(name)
	if err != nil || !there {
		return faultAt(name, err)
	}
	_, err = os.Stat(p.at(name))
	return faultAt(name, cmp.Or(err, fs.ErrNotExist))
}

// faultAt is the refusal for a fault at name, a path from the root that
// init must follow or read: a link that leads nowhere or round to itself,
// a file where a folder should be, or a path it may not read. It is nil
// for nil, and any other error as it is.
func faultAt(name string, err error) error {
	var why string
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		why = "is a link to something that isn't there"
	case errors.Is(err, syscall.ELOOP):
		why = "is a link that leads round to itself"
	case errors.Is(err, syscall.ENOTDIR):
		why = "is under a file where a folder should be"
	case errors.Is(err, fs.ErrPermission):
		why = "can't be read, as its permissions stand"
	default:
		return err
	}
	return &refusedError{
		why: name + " " + why + ", so init can't set the project up, and wrote nothing",
		fix: "mend or move " + name + ", then ledger setup again",
	}
}

// shown is the path on disk full as init shows it, as githooks.Shown says.
func (p *plan) shown(full string) string {
	return githooks.Shown(p.root, full)
}

// folder plans a folder init creates, and reports it.
func (p *plan) folder(name string) {
	p.dirs = append(p.dirs, p.at(name))
	p.report.Steps = append(p.report.Steps, Step{Path: name + "/", Action: ActionCreated})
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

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
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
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
	root   string
	gitDir string   // the git folder every worktree shares
	dirs   []string // folders to make, outermost first
	files  []atomicfile.File
	// settings is .ledger.toml, put in place after every other file: a
	// repository holding it is set up, so an init that fails before it can
	// run again.
	settings atomicfile.File
	report   Report
}

// planFor plans setting proj up for owner: what it writes, and what it
// leaves as it was.
func planFor(ctx context.Context, repo git.Repo, proj project.Project, owner string) (plan, error) {
	p := plan{root: proj.Root, gitDir: proj.GitDir(), report: Report{Owner: owner}}
	err := p.ledger(owner)
	if err == nil {
		err = p.gitHooks()
	}
	if err == nil {
		err = p.claudeSettings()
	}
	if err == nil {
		err = p.claudeInstructions()
	}
	if err == nil {
		err = p.hooksPath(ctx, repo)
	}
	if err != nil {
		return plan{}, err
	}
	return p, nil
}

// ledger plans the settings, the record's folder, its empty log, its
// folders and its three pages.
func (p *plan) ledger(owner string) error {
	text, err := settings.Encode(settings.Settings{Format: record.Format, Owner: owner, PageLimit: settings.DefaultPageLimit})
	if err != nil {
		return err
	}
	p.settings = atomicfile.File{Path: p.at(settings.File), Data: text, Perm: filePerm}
	p.report.Steps = append(p.report.Steps, Step{Path: settings.File, Action: ActionCreated})
	p.dirs = append(p.dirs, p.at(project.Dir))
	p.create(project.LogPath, []byte{}, filePerm)
	for _, dir := range []string{"sessions", "research"} {
		p.folder(path.Join(project.Dir, dir))
	}
	for _, page := range project.CurrentPicture() {
		p.create(page, []byte(pageText(page)), filePerm)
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

// gitHooks plans each git hook where no hook of its name is there.
func (p *plan) gitHooks() error {
	for _, h := range githooks.Hooks() {
		name := path.Join(githooks.Dir, h.Name)
		there, err := p.exists(name)
		if err != nil {
			return err
		}
		if there {
			p.skip(name, "a hook of that name is already there, so Ledger's isn't installed")
			continue
		}
		if err := p.ensureFolder(githooks.Dir); err != nil {
			return err
		}
		p.create(name, []byte(h.Script), githooks.Perm)
	}
	return nil
}

// claudeSettings plans Ledger's Claude Code hooks, merged into the
// project's settings. It refuses settings it can't read.
func (p *plan) claudeSettings() error {
	name := claudehooks.SettingsFile
	f, err := p.read(name)
	if err != nil {
		return err
	}
	text, added, err := claudehooks.Merge(f.text)
	if err != nil {
		return &refusedError{
			why: fmt.Sprintf("can't add Ledger's hooks to Claude Code's settings, so nothing was written: %v", err),
			fix: "mend " + name + ", then ledger init",
		}
	}
	switch {
	case !f.there:
		if err := p.ensureFolder(path.Dir(name)); err != nil {
			return err
		}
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

// hooksPath plans core.hooksPath: set to .githooks where it is unset, and
// left where it names a folder already, or where git's own hooks folder
// holds hooks that setting it would stop.
func (p *plan) hooksPath(ctx context.Context, repo git.Repo) error {
	was, set, err := repo.HooksPath(ctx)
	if err != nil {
		return err
	}
	var own []string
	if !set {
		if own, err = p.gitsOwnHooks(); err != nil {
			return err
		}
	}
	switch {
	case len(own) > 0:
		p.report.HooksPath, p.report.GitHooks, p.report.GitHooksDir = HooksPathLeftUnset, own, p.shown(filepath.Join(p.gitDir, "hooks"))
	case !set:
		p.report.HooksPath = HooksPathSet
	case githooks.TurnedOn(was, p.root):
		p.report.HooksPath = HooksPathKept
	default:
		p.report.HooksPath, p.report.HooksPathWas = HooksPathElsewhere, was
	}
	return nil
}

// gitsOwnHooks are the hooks in git's own hooks folder, by name: each file
// there git can run, but its samples.
func (p *plan) gitsOwnHooks() ([]string, error) {
	dir := filepath.Join(p.gitDir, "hooks")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hooks []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sample") {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, e.Name()))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			hooks = append(hooks, e.Name())
		}
	}
	return hooks, nil
}

// shown is a path on disk as the report gives it: from the root, where it
// is inside it.
func (p *plan) shown(at string) string {
	rel, err := filepath.Rel(p.root, at)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return at
	}
	return filepath.ToSlash(rel)
}

// exists reports whether anything is at name, from the root: a file, a
// folder, or a link, even one that leads nowhere.
func (p *plan) exists(name string) (bool, error) {
	_, err := os.Lstat(p.at(name))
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
// any link. It refuses what isn't a file.
func (p *plan) read(name string) (current, error) {
	there, err := p.exists(name)
	if !there || err != nil {
		return current{}, err
	}
	at, err := filepath.EvalSymlinks(p.at(name))
	if err != nil {
		return current{}, err
	}
	info, err := os.Stat(at)
	if err != nil {
		return current{}, err
	}
	if !info.Mode().IsRegular() {
		return current{}, &refusedError{
			why: fmt.Sprintf("%s isn't a file, so init can't add Ledger's part to it, and wrote nothing", name),
			fix: "move " + name + " aside, then ledger init",
		}
	}
	text, err := os.ReadFile(at)
	if err != nil {
		return current{}, err
	}
	return current{there: true, text: text, at: at, perm: info.Mode().Perm()}, nil
}

// ensureFolder plans the folder at name, from the root, where it isn't
// there and isn't planned already.
func (p *plan) ensureFolder(name string) error {
	full := p.at(name)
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
// .ledger.toml last.
func (p *plan) writes() []atomicfile.File {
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

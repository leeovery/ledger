package migrate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Migrator moves a project's record on to the format this Ledger writes,
// the project's Writes, through Migrations.
type Migrator struct {
	Git        git.Runner  // asks which of the working tree's files are pages, and stages what it writes
	Migrations []Migration // one to each format after the first, up to the one this Ledger writes
}

// Applied is a migration that ran: the format it moved the record to, what
// it did, and what that format brings.
type Applied struct {
	To     int
	Did    string
	Brings string
}

// Report is what Migrate did: the record's format before and after, each
// migration applied, in order, and the files it wrote or removed, from the
// repository's root, the settings last, but a file it moved from a path git
// didn't track, which stays untracked. Where From is To, nothing was
// written.
type Report struct {
	From    int
	To      int
	Applied []Applied
	Changed []string
	// Unstaged is why git didn't stage Changed, where it didn't: the record
	// is migrated, and its files are left to stage by hand. Nil where git
	// staged them, or nothing was written.
	Unstaged error
	// OneOff is where format 9's one-off rewrite of committed lines stands,
	// where the record's move reached it; nil where it didn't.
	OneOff *OneOff
	// Leftover is whether, the record at format 9 or later already, format
	// 9's worksheet is left over, as a teammate's is once a pull brings the
	// migration in: to delete, as LeftoverWorksheet says.
	Leftover bool
}

// OneOff is where format 9's one-off rewrite of the log's committed lines
// stands (D55v7q): the items its worksheet leaves to fill in, each a line of
// the log, whether this run wrote the worksheet, and of its items, how
// many it added to one written before, and how many it moved to the line
// they stand on now, every answer there kept; or none, once it has
// rewritten the lines, as many as Rewrote, and the record moved on to
// format 9. Until then, the record stays at format 8. Why says what is
// wrong with each item left that was answered, by its item: a commit the
// rewrite can't take.
type OneOff struct {
	Left    []Item
	Why     map[Item]string
	Wrote   bool
	Added   int
	Moved   int
	Rewrote int
}

// Waits reports whether the one-off waits on its worksheet, so the record
// stays at format 8.
func (o OneOff) Waits() bool { return len(o.Left) > 0 }

// Rewrites reports whether the one-off rewrote committed lines, as a move
// that reached it and found none to rewrite didn't: false for none.
func (o *OneOff) Rewrites() bool { return o != nil && o.Rewrote > 0 }

// Waits reports whether the move waits on format 9's worksheet, so the
// record stays at format 8, or moved to it alone.
func (r Report) Waits() bool { return r.OneOff != nil && r.OneOff.Waits() }

// Migrate applies each migration from the record's format up to the one
// this Ledger writes, p's Writes, in order, in memory; replays the log they
// leave, which must load, and reads the settings they leave, their format
// moved on, which must read; then writes every file they changed together,
// removing those they removed, .ledger.toml last. Any failure writes
// nothing. It holds the log's lock throughout, and reads the record's format
// under it. Once written, it stages every file it wrote or removed, a move
// as both, and commits nothing (D123); where git can't stage them, the
// record is still migrated, and Unstaged says why. A record of this
// Ledger's format is left as it is; a newer one is refused. A move across
// format 9 also makes that format's one-off rewrite of committed lines, with
// git and the worksheet Worksheet9 (D55v7q): until nothing is left to fill
// in, it moves the record to format 8 and no further, writing the worksheet
// where there is none, or adding what the log asks that it lacks, which it
// keeps out of git by the repository's own exclude file; once nothing is,
// it rewrites the lines and deletes the worksheet, staging its removal
// where git holds it, and takes its rule out of the exclude file, as
// OneOff says.
func (m Migrator) Migrate(ctx context.Context, p project.Project) (Report, error) {
	var r Report
	var removed []string
	err := p.Log().Hold(ctx, func() error {
		var err error
		r, removed, err = m.migrate(ctx, p)
		return err
	})
	if err != nil {
		return r, err
	}
	if r.Waits() {
		if err := p.Git(m.Git).Exclude(ctx, Worksheet9); err != nil {
			return r, fmt.Errorf("keep %s out of git: %w", Worksheet9, err)
		}
	}
	if slices.Contains(removed, Worksheet9) {
		if err := p.Git(m.Git).Unexclude(ctx, Worksheet9); err != nil {
			return r, fmt.Errorf("take %s's rule out of git's exclude file: %w", Worksheet9, err)
		}
	}
	if r.From == r.To {
		return r, nil
	}
	r.Unstaged = m.stage(ctx, p, r.Changed, removed)
	return r, nil
}

// migrate is Migrate under the log's lock, with the files it removed. A
// move across format 9 waits on that format's one-off rewrite of committed
// lines, as moveAcross says.
func (m Migrator) migrate(ctx context.Context, p project.Project) (Report, []string, error) {
	text, s, err := p.CurrentSettings()
	if err != nil {
		return Report{}, nil, err
	}
	from, to := s.Format, p.Writes() // reading the settings refuses a newer format
	steps, err := m.steps(from, to)
	if err != nil {
		return Report{}, nil, fmt.Errorf("%w; nothing was written", err)
	}
	if len(steps) == 0 {
		leftover, err := leftoverAt(p.Root, from)
		return Report{From: from, To: from, Leftover: leftover}, nil, err
	}
	before, parts, err := readParts(m.working(ctx, p), steps, text)
	if err != nil {
		return Report{}, nil, err
	}
	mv := move{p: p, before: before, from: from, to: to}
	if mv.after, mv.applied, err = moveOn(before, parts, steps, from, to); err != nil {
		return Report{}, nil, fmt.Errorf("%w; nothing was written", err)
	}
	if CrossesRewrite(from, to) {
		if mv, err = m.moveAcross(ctx, mv, parts, steps); err != nil {
			return Report{}, nil, fmt.Errorf("%w; nothing was written", err)
		}
	}
	return m.write(ctx, mv)
}

// move is a migration of the record in p planned in memory: the texts of
// the files it read, before, and as it leaves them, after; the formats from
// and to; each migration applied; where it crosses format 9, where that
// format's one-off stands; and the worksheet's change, a file to write or
// remove, where it changes it.
type move struct {
	p       project.Project
	before  Texts
	after   migrated
	from    int
	to      int
	applied []Applied
	oneOff  *OneOff
	sheet   *atomicfile.File
}

// moveAcross is mv, a move across format 9, once that format's one-off
// rewrite of committed lines is planned (D55v7q): where nothing is left to
// fill in, the log rewritten and the worksheet, where there is one, gone;
// otherwise, the record moved only to format 8, the items left named, and
// the worksheet written, where there was none. parts and steps are those
// mv was planned by.
func (m Migrator) moveAcross(ctx context.Context, mv move, parts map[Part][]string, steps []Migration) (move, error) {
	rw, err := m.rewrite(ctx, mv.p, mv.after.texts[record.LogPath])
	if err != nil {
		return move{}, err
	}
	sheetAt := at(mv.p.Root, Worksheet9)
	if len(rw.left) == 0 {
		mv.after.texts[record.LogPath] = rw.log
		mv.applied = withDid(mv.applied, RewriteFormat, rw.did)
		mv.oneOff = &OneOff{Rewrote: rw.lines}
		if rw.sheeted {
			mv.sheet = &atomicfile.File{Path: sheetAt, Remove: true}
		}
		return mv, nil
	}
	mv.oneOff = &OneOff{Left: rw.left, Why: rw.why, Wrote: rw.sheet != nil, Added: rw.added, Moved: rw.moved}
	if rw.sheet != nil {
		mv.sheet = &atomicfile.File{Path: sheetAt, Data: rw.sheet, Perm: atomicfile.PermOf(sheetAt)}
	}
	mv.to = max(mv.from, RewriteFormat-1)
	toEight := slices.DeleteFunc(slices.Clone(steps), func(s Migration) bool { return s.To > mv.to })
	if mv.after, mv.applied, err = moveOn(mv.before, parts, toEight, mv.from, mv.to); err != nil {
		return move{}, err
	}
	return mv, nil
}

// rewrite plans format 9's one-off over log, the log as format 8 leaves it,
// in the project p, with the worksheet it finds there, if any.
func (m Migrator) rewrite(ctx context.Context, p project.Project, log []byte) (rewrite, error) {
	specs, err := p.Specs(ctx)
	if err != nil {
		return rewrite{}, err
	}
	sheet, err := os.ReadFile(at(p.Root, Worksheet9))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return rewrite{}, err
	}
	o := oneOff{repo: p.Git(m.Git), commits: p.Files(m.Git), ks: p.Rules().Kinds, cited: func(id record.ID) bool { return len(specs.Citing(id)) > 0 }}
	return o.plan(ctx, log, sheet)
}

// withDid is applied with what the migration to format to did said as did.
func withDid(applied []Applied, to int, did string) []Applied {
	out := slices.Clone(applied)
	for i := range out {
		if out[i].To == to {
			out[i].Did = did
		}
	}
	return out
}

// write writes mv: where it moves the record on, its log must load, and
// every file it changed is written together, the worksheet's change last;
// where it doesn't, the worksheet's change alone. It gives what it did,
// and the files it removed to stage the removal of, the worksheet among
// them where it removed it, as one staged by hand is left out of the
// commit.
func (m Migrator) write(ctx context.Context, mv move) (Report, []string, error) {
	r := Report{From: mv.from, To: mv.to, OneOff: mv.oneOff}
	if mv.from == mv.to {
		if mv.sheet == nil {
			return r, nil, nil
		}
		if err := writeAll([]atomicfile.File{*mv.sheet}); err != nil {
			return Report{}, nil, fmt.Errorf("write %s: %w", Worksheet9, err)
		}
		return r, nil, nil
	}
	p := mv.p
	if err := replays(p, mv.after.texts, mv.from, mv.to); err != nil {
		return Report{}, nil, fmt.Errorf("%w; nothing was written", err)
	}
	untracked, err := m.untrackedMoves(ctx, p, mv.after.movedFrom)
	if err != nil {
		return Report{}, nil, fmt.Errorf("%w; nothing was written", err)
	}
	files := changed(p.Root, mv.before, mv.after)
	if mv.sheet != nil {
		files = append(files, *mv.sheet)
	}
	if err := writeAll(files); err != nil {
		return Report{}, nil, fmt.Errorf("write the migrated record: %w", err)
	}
	writes, removes := changedPaths(mv.before, mv.after)
	tracked := func(files []string) []string {
		return slices.DeleteFunc(files, func(f string) bool { return slices.Contains(untracked, f) })
	}
	writes, removes = tracked(writes), tracked(removes)
	r.Applied, r.Changed = mv.applied, slices.Concat(writes, removes, []string{settings.File})
	if mv.sheet != nil && mv.sheet.Remove {
		removes = append(removes, Worksheet9)
	}
	return r, removes, nil
}

// untrackedMoves are the files the migrations moved, movedFrom giving the
// path each lay at before by its new one, whose path before git didn't
// track, as a draft of a spec: each at both its paths, as it stays
// untracked, so is staged at neither.
func (m Migrator) untrackedMoves(ctx context.Context, p project.Project, movedFrom map[string]string) ([]string, error) {
	index, err := p.Git(m.Git).IndexTree(ctx, slices.Sorted(maps.Values(movedFrom)), func(string) bool { return false })
	if err != nil {
		return nil, fmt.Errorf("list what git tracks of the files the migration moves: %w", err)
	}
	var untracked []string
	for to, from := range movedFrom {
		if !index.Holds(from) {
			untracked = append(untracked, to, from)
		}
	}
	return untracked, nil
}

// Current is t, a tree read out of git and opened, at the format p writes:
// where the settings t holds name an older format, the record t holds read
// through the migrations from that format, in memory (D6ujs8), each file
// they write holding its new text, each they move at its new path, each
// they remove gone, and the settings at p's format. Where t holds no
// settings, or settings at p's format or newer, it is t as it is. It reads
// only what t holds, its pages and its session files among it, and never
// its access files: they are left as they are, as a commit may hold access
// files beyond the one the migration to format 7 names, which it refuses.
// Nothing checks that the log it leaves loads, as the record is read, not
// written. Its error is a format it has no migration from, settings in t
// that don't read, a file of the record in t it can't read, a migration
// that fails, or settings the migrations leave that don't read.
func Current(migrations []Migration, p project.Project, t git.Tree) (git.Tree, error) {
	from, ok := project.FormatIn(t)
	if !ok || !project.Older(from, p.Writes()) {
		return t, nil
	}
	steps, err := stepsOf(migrations, from, p.Writes())
	if err != nil {
		return git.Tree{}, err
	}
	text, err := t.ReadFile(settings.File)
	if err != nil {
		return git.Tree{}, err
	}
	s, err := settings.Parse(text)
	if err != nil {
		return git.Tree{}, err
	}
	before, parts, err := readParts(committed(s, t), steps, text)
	if err != nil {
		return git.Tree{}, err
	}
	after, _, err := moveOn(before, parts, steps, from, p.Writes())
	if err != nil {
		return git.Tree{}, err
	}
	writes, removes := changedPaths(before, after)
	written := make(map[string][]byte, len(writes)+1)
	for _, f := range append(writes, settings.File) {
		written[f] = after.texts[f]
	}
	return t.Changed(written, removes), nil
}

// moveOn is before, the texts of the files steps read, parts naming each
// part's, migrated from format from through each of steps in turn to
// format to, in memory, the settings' format moved on last, which must
// read. before is left as it is.
func moveOn(before Texts, parts map[Part][]string, steps []Migration, from, to int) (migrated, []Applied, error) {
	after, applied, err := apply(before, parts, steps)
	if err != nil {
		return migrated{}, nil, err
	}
	if after.texts[settings.File], err = settings.SetFormat(after.texts[settings.File], to); err != nil {
		return migrated{}, nil, err
	}
	if _, err := settings.Parse(after.texts[settings.File]); err != nil {
		return migrated{}, nil, fmt.Errorf("the settings migrated from format %d to %d don't read: %w", from, to, err)
	}
	return after, applied, nil
}

// stage stages changed, the files a migration wrote or removed, as git add
// does each it wrote, and git rm --cached each of removed.
func (m Migrator) stage(ctx context.Context, p project.Project, changed, removed []string) error {
	repo := p.Git(m.Git)
	written := slices.DeleteFunc(slices.Clone(changed), func(f string) bool { return slices.Contains(removed, f) })
	if err := repo.Stage(ctx, written); err != nil {
		return err
	}
	return repo.StageRemoved(ctx, removed)
}

// steps are the migrations from format from up to format to, in order.
func (m Migrator) steps(from, to int) ([]Migration, error) {
	return stepsOf(m.Migrations, from, to)
}

// stepsOf are those of migrations from format from up to format to, in
// order.
func stepsOf(migrations []Migration, from, to int) ([]Migration, error) {
	var steps []Migration
	for next := from + 1; next <= to; next++ {
		i := slices.IndexFunc(migrations, func(mg Migration) bool { return mg.To == next })
		if i < 0 {
			return nil, fmt.Errorf("this Ledger writes format %d but has no migration to format %d, so it can't move the record from format %d",
				to, next, from)
		}
		steps = append(steps, migrations[i])
	}
	return steps, nil
}

// source is where the migrations read the record from: its files, from the
// repository's root; its log; and the paths of the parts listed beyond the
// log and the settings, as each part's lister lists them. A part with no
// lister is handed nothing.
type source struct {
	files fs.FS
	log   func() ([]byte, error)
	parts map[Part]func() ([]string, error)
}

// working is the working tree as a source, as git sees it: the pages, the
// files under sessions/ and the specs it sees, the log read as its store
// reads it, and the access files on disk.
func (m Migrator) working(ctx context.Context, p project.Project) source {
	work := p.WorkingTree()
	return source{
		files: work,
		log:   func() ([]byte, error) { return p.Log().Read(ctx) },
		parts: map[Part]func() ([]string, error){
			Pages: func() ([]string, error) {
				seen, err := p.SeenWorkingTree(ctx, m.Git, p.Pages().Under(), p.Pages().Holds)
				if err != nil {
					return nil, err
				}
				return p.Pages().In(seen), nil
			},
			Sessions: func() ([]string, error) {
				folder, err := p.WorkingSessions(ctx, m.Git)
				return folder.Outside, err
			},
			Access: func() ([]string, error) { return accessFiles(work) },
			Specs: func() ([]string, error) {
				seen, err := p.SeenWorkingTree(ctx, m.Git, []string{project.SpecsDir}, project.IsNamedSpec)
				if err != nil {
					return nil, err
				}
				return namedSpecs(seen.Files()), nil
			},
		},
	}
}

// committed is t, a tree read out of git, whose settings are s, as a
// source: the pages, the files under sessions/ and the specs it holds, and
// no access file, as Current says.
func committed(s settings.Settings, t git.Tree) source {
	return source{
		files: t,
		log: func() ([]byte, error) {
			log, err := t.ReadFile(record.LogPath)
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return log, err
		},
		parts: map[Part]func() ([]string, error){
			Pages:    func() ([]string, error) { return project.PagesOf(s).In(t), nil },
			Sessions: func() ([]string, error) { return project.SessionFiles(t.Files()).Outside, nil },
			Specs:    func() ([]string, error) { return namedSpecs(t.Files()), nil },
		},
	}
}

// readParts are the texts of what steps read from src: the log and the
// settings, settingsText, always, then the files of each part a step reads,
// and each of their Files there is; and the paths in each part.
func readParts(src source, steps []Migration, settingsText []byte) (Texts, map[Part][]string, error) {
	log, err := src.log()
	if err != nil {
		return nil, nil, err
	}
	texts := Texts{record.LogPath: log, settings.File: settingsText}
	parts := map[Part][]string{Log: {record.LogPath}, Settings: {settings.File}}
	for _, part := range []Part{Pages, Sessions, Access, Specs} {
		list, listed := src.parts[part]
		if !listed || !anyReads(steps, part) {
			continue
		}
		paths, err := list()
		if err != nil {
			return nil, nil, err
		}
		if parts[part], err = readEach(src.files, paths, texts); err != nil {
			return nil, nil, err
		}
	}
	var files []string
	for _, step := range steps {
		files = append(files, step.Files...)
	}
	if _, err := readEach(src.files, files, texts); err != nil {
		return nil, nil, err
	}
	return texts, parts, nil
}

// namedSpecs are those of files that are specs the record can name.
func namedSpecs(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !project.IsNamedSpec(f) })
}

// accessFiles are the access files in tree, dotfiles aside.
func accessFiles(tree fs.FS) ([]string, error) {
	files, err := filesIn(tree, access.Dir)
	return slices.DeleteFunc(files, func(f string) bool { return access.Ignored(path.Base(f)) }), err
}

// filesIn are the files in the folder dir of tree, by their paths from its
// root; none where there's no such folder.
func filesIn(tree fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(tree, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			files = append(files, path.Join(dir, e.Name()))
		}
	}
	return files, nil
}

// readEach reads each of files that tree holds into texts, and gives those
// it read.
func readEach(tree fs.FS, files []string, texts Texts) ([]string, error) {
	var found []string
	for _, f := range files {
		text, err := fs.ReadFile(tree, f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		texts[f] = text
		found = append(found, f)
	}
	return found, nil
}

func anyReads(steps []Migration, part Part) bool {
	return slices.ContainsFunc(steps, func(m Migration) bool { return m.reads(part) })
}

// apply runs each step in turn on before, handing each the texts of the
// files it reads as the steps before it left them, and gives the files they
// leave, and what each did. before is left as it is.
func apply(before Texts, parts map[Part][]string, steps []Migration) (migrated, []Applied, error) {
	files := migrated{texts: before.clone(), movedFrom: make(map[string]string)}
	applied := make([]Applied, 0, len(steps))
	for _, step := range steps {
		c, err := step.run(step.handed(files.texts, parts))
		if err != nil {
			return migrated{}, nil, fmt.Errorf("the migration to format %d failed: %w", step.To, err)
		}
		files.take(c)
		applied = append(applied, Applied{To: step.To, Did: c.Did, Brings: step.Brings})
	}
	return files, applied, nil
}

// migrated are the files as migrations leave them: their texts, and for
// each file they moved, where it lay before them, whose mode it keeps.
type migrated struct {
	texts     Texts
	movedFrom map[string]string
}

// take makes c of the files: its moves, its writes, then its removals.
func (m migrated) take(c Change) {
	for from, to := range c.Move {
		m.texts[to] = m.texts[from]
		m.movedFrom[to] = m.origin(from)
	}
	maps.Copy(m.texts, c.Write)
	_, removes := c.writesAndRemoves()
	for _, f := range removes {
		delete(m.texts, f)
	}
}

// origin is where the file at f lay before the migrations: where they moved
// it from, or f itself.
func (m migrated) origin(f string) string {
	if from, ok := m.movedFrom[f]; ok {
		return from
	}
	return f
}

// replays is the problem with texts, the record p's migrations from format
// from to format to leave, where it doesn't load: its log replayed by the
// rules its own settings give.
func replays(p project.Project, texts Texts, from, to int) error {
	migrated := fmt.Sprintf("the record migrated from format %d to %d", from, to)
	at, _, err := p.As(git.Tree{}.Changed(texts, nil), migrated)
	if err != nil {
		return err
	}
	lines, err := record.ParseLog(texts[record.LogPath], at.Rules().Kinds)
	if err == nil {
		_, err = record.Replay(lines, at.Rules())
	}
	if err != nil {
		return fmt.Errorf("%s doesn't load: %w", migrated, err)
	}
	return nil
}

// changedPaths are, but the settings, the files after holds that before
// doesn't, or holds otherwise, to write; and those before holds that after
// doesn't, to remove.
func changedPaths(before Texts, after migrated) (writes, removes []string) {
	for _, f := range after.texts.paths() {
		if old, ok := before[f]; f != settings.File && (!ok || !bytes.Equal(old, after.texts[f])) {
			writes = append(writes, f)
		}
	}
	for _, f := range before.paths() {
		if _, ok := after.texts[f]; !ok {
			removes = append(removes, f)
		}
	}
	return writes, removes
}

// changed are the files to write, in order: each changedPaths writes, with
// the mode of the file it was moved from, if it was; then each it removes;
// then the settings, last. So a file a migration moves is written at its new
// path before its old one goes, and the format moves on only once every
// other file has.
func changed(root string, before Texts, after migrated) []atomicfile.File {
	writes, removes := changedPaths(before, after)
	var files []atomicfile.File
	for _, f := range writes {
		files = append(files, file(at(root, f), after.texts[f], atomicfile.PermOf(at(root, after.origin(f)))))
	}
	for _, f := range removes {
		files = append(files, atomicfile.File{Path: at(root, f), Remove: true})
	}
	settingsAt := at(root, settings.File)
	return append(files, file(settingsAt, after.texts[settings.File], atomicfile.PermOf(settingsAt)))
}

// writeAll writes files as atomicfile.WriteAll does, first making each
// folder they lie in that isn't there, as one a file moves into; where it
// fails, it removes the folders it made, so nothing is written.
func writeAll(files []atomicfile.File) error {
	made, err := makeFolders(files)
	if err == nil {
		err = atomicfile.WriteAll(files)
	}
	if err != nil {
		removeFolders(made)
	}
	return err
}

// makeFolders makes each folder the files to write lie in that isn't there,
// and gives those it made, outermost first.
func makeFolders(files []atomicfile.File) ([]string, error) {
	var made []string
	for _, f := range files {
		if f.Remove {
			continue
		}
		missing, err := missingFolders(filepath.Dir(f.Path))
		if err != nil {
			return made, err
		}
		for _, dir := range missing {
			if err := os.Mkdir(dir, 0o755); err != nil {
				return made, err
			}
			made = append(made, dir)
		}
	}
	return made, nil
}

// missingFolders are dir and each folder above it that isn't there,
// outermost first.
func missingFolders(dir string) ([]string, error) {
	var missing []string
	for ; ; dir = filepath.Dir(dir) {
		_, err := os.Stat(dir)
		switch {
		case err == nil:
			slices.Reverse(missing)
			return missing, nil
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		missing = append(missing, dir)
	}
}

// removeFolders removes each of made, innermost first.
func removeFolders(made []string) {
	for _, dir := range slices.Backward(made) {
		_ = os.Remove(dir) // a folder something else filled stays
	}
}

// at is the path on disk of f, a path from the repository's root at root.
func at(root, f string) string {
	return filepath.Join(root, filepath.FromSlash(f))
}

// file is data to write at path with perm, through any link there, so a
// page that is a link stays one.
func file(path string, data []byte, perm os.FileMode) atomicfile.File {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	return atomicfile.File{Path: path, Data: data, Perm: perm}
}

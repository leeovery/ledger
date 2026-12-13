package migrate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Migrator moves a project's record on to the format this Ledger writes,
// the project's Writes, through Migrations.
type Migrator struct {
	Git        git.Runner  // asks which of the working tree's files are pages
	Migrations []Migration // one to each format after the first, up to the one this Ledger writes
}

// Applied is a migration that ran: the format it moved the record to, and
// what it did.
type Applied struct {
	To  int
	Did string
}

// Report is what Migrate did: the record's format before and after, and each
// migration applied, in order. Where From is To, nothing was written.
type Report struct {
	From    int
	To      int
	Applied []Applied
}

// Migrate applies each migration from the record's format up to the one
// this Ledger writes, p's Writes, in order, in memory; replays the log they
// leave, which must load, and reads the settings they leave, their format
// moved on, which must read; then writes every file they changed together,
// removing those they removed, .ledger.toml last. Any failure writes
// nothing. It holds the log's lock throughout, and reads the record's format
// under it. A record of this Ledger's format is left as it is; a newer one
// is refused.
func (m Migrator) Migrate(ctx context.Context, p project.Project) (Report, error) {
	var r Report
	err := p.Log().Hold(ctx, func() error {
		var err error
		r, err = m.migrate(ctx, p)
		return err
	})
	return r, err
}

func (m Migrator) migrate(ctx context.Context, p project.Project) (Report, error) {
	text, s, err := p.CurrentSettings()
	if err != nil {
		return Report{}, err
	}
	from, to := s.Format, p.Writes() // reading the settings refuses a newer format
	steps, err := m.steps(from, to)
	if err != nil {
		return Report{}, err
	}
	if len(steps) == 0 {
		return Report{From: from, To: from}, nil
	}
	before, parts, err := m.read(ctx, p, steps, text)
	if err != nil {
		return Report{}, err
	}
	after, applied, err := apply(before, parts, steps)
	if err != nil {
		return Report{}, fmt.Errorf("%w; nothing was written", err)
	}
	if err := replays(after[record.LogPath], p.Rules()); err != nil {
		return Report{}, fmt.Errorf("the record migrated from format %d to %d doesn't load: %w; nothing was written", from, to, err)
	}
	if after[settings.File], err = settings.SetFormat(after[settings.File], to); err != nil {
		return Report{}, fmt.Errorf("%w; nothing was written", err)
	}
	if _, err := settings.Parse(after[settings.File]); err != nil {
		return Report{}, fmt.Errorf("the settings migrated from format %d to %d don't read: %w; nothing was written", from, to, err)
	}
	if err := atomicfile.WriteAll(changed(p.Root, before, after)); err != nil {
		return Report{}, fmt.Errorf("write the migrated record: %w", err)
	}
	return Report{From: from, To: to, Applied: applied}, nil
}

// steps are the migrations from format from up to format to, in order.
func (m Migrator) steps(from, to int) ([]Migration, error) {
	var steps []Migration
	for next := from + 1; next <= to; next++ {
		i := slices.IndexFunc(m.Migrations, func(mg Migration) bool { return mg.To == next })
		if i < 0 {
			return nil, fmt.Errorf("this Ledger writes format %d but has no migration to format %d, so it can't move the record from format %d; nothing was written",
				to, next, from)
		}
		steps = append(steps, m.Migrations[i])
	}
	return steps, nil
}

// read are the texts of the parts steps read, the log and the settings,
// settingsText, always, and of each of their Files there is; and the paths
// in each part. The pages are those git sees in the working tree; a page
// that doesn't exist is left out.
func (m Migrator) read(ctx context.Context, p project.Project, steps []Migration, settingsText []byte) (Texts, map[Part][]string, error) {
	log, err := p.Log().Read(ctx)
	if err != nil {
		return nil, nil, err
	}
	texts := Texts{record.LogPath: log, settings.File: settingsText}
	parts := map[Part][]string{Log: {record.LogPath}, Settings: {settings.File}}
	work := p.WorkingTree()
	if anyReads(steps, Pages) {
		seen, err := p.SeenWorkingTree(ctx, m.Git, p.Pages().Under(), p.Pages().Holds)
		if err != nil {
			return nil, nil, err
		}
		if parts[Pages], err = readEach(work, p.Pages().In(seen), texts); err != nil {
			return nil, nil, err
		}
	}
	if anyReads(steps, Sessions) {
		sessions, err := project.SessionFiles(work)
		if err != nil {
			return nil, nil, err
		}
		if parts[Sessions], err = readEach(work, sessions, texts); err != nil {
			return nil, nil, err
		}
	}
	var files []string
	for _, step := range steps {
		files = append(files, step.Files...)
	}
	if _, err := readEach(work, files, texts); err != nil {
		return nil, nil, err
	}
	return texts, parts, nil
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
// files it reads as the steps before it left them, and gives the texts they
// leave, those of the files they removed taken out. before is left as it is.
func apply(before Texts, parts map[Part][]string, steps []Migration) (Texts, []Applied, error) {
	texts := before.clone()
	applied := make([]Applied, 0, len(steps))
	for _, step := range steps {
		c, err := step.run(step.handed(texts, parts))
		if err != nil {
			return nil, nil, fmt.Errorf("the migration to format %d failed: %w", step.To, err)
		}
		maps.Copy(texts, c.Write)
		for _, f := range c.Remove {
			delete(texts, f)
		}
		applied = append(applied, Applied{To: step.To, Did: c.Did})
	}
	return texts, applied, nil
}

// replays is the problem with the log's text, if it doesn't load.
func replays(log []byte, rules record.Rules) error {
	lines, err := record.ParseLog(log, rules.Kinds)
	if err != nil {
		return err
	}
	_, err = record.Replay(lines, rules)
	return err
}

// changed are the files to write, in order: each text after holds that
// before doesn't, or holds otherwise; then each file before holds that after
// doesn't, to remove; then the settings, last. So a file a migration moves
// is written at its new path before its old one goes, and the format moves
// on only once every other file has.
func changed(root string, before, after Texts) []atomicfile.File {
	var writes, removes []atomicfile.File
	for _, f := range after.paths() {
		if old, ok := before[f]; f != settings.File && (!ok || !bytes.Equal(old, after[f])) {
			writes = append(writes, file(at(root, f), after[f]))
		}
	}
	for _, f := range before.paths() {
		if _, ok := after[f]; !ok {
			removes = append(removes, atomicfile.File{Path: at(root, f), Remove: true})
		}
	}
	return slices.Concat(writes, removes, []atomicfile.File{file(at(root, settings.File), after[settings.File])})
}

// at is the path on disk of f, a path from the repository's root at root.
func at(root, f string) string {
	return filepath.Join(root, filepath.FromSlash(f))
}

// file is data to write at path, through any link there, so a page that
// is a link stays one, keeping the permissions of the file there, or with
// the usual ones for a new file.
func file(path string, data []byte) atomicfile.File {
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	return atomicfile.File{Path: path, Data: data, Perm: perm}
}

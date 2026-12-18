package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Files are the files the record names: in .ledger/, by their paths from
// there, session and frozen files by their headings and research reports;
// and evidence, by its path from the repository's root, as the subject's
// holdings judge it.
type Files struct {
	root     fs.FS // the repository, as the working tree, the index or a commit holds it
	settings settings.Settings
	holdings Holdings
}

// NewFiles are the files in root, the repository's root, frozen as s says,
// held as h judges.
func NewFiles(root fs.FS, s settings.Settings, h Holdings) Files {
	return Files{root: root, settings: s, holdings: h}
}

// Headings are the file's headings outside fenced code, in order.
func (f Files) Headings(p string) ([]markdown.Heading, error) {
	text, err := fs.ReadFile(f.root, path.Join(Dir, p))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	return markdown.Headings(string(text)), nil
}

// Frozen reports whether the file never changes once committed: a built
// spec, or a file the settings freeze.
func (f Files) Frozen(p string) bool {
	return Freezes(f.settings, path.Join(Dir, p))
}

// Absent is why the subject lacks a file, a link, a submodule, or a folder
// holding one, at p, a path from the repository's root, as its holdings
// judge it.
func (f Files) Absent(ctx context.Context, p string) (record.Absence, error) {
	return f.holdings.Absent(ctx, p)
}

// Reports are the research reports: each file in .ledger/research/ whose
// name is a number of two digits or more, then a hyphen, then anything, is
// report R<number>.
func (f Files) Reports() (record.Reports, error) {
	files, err := reportFiles(f.root)
	if err != nil {
		return record.Reports{}, err
	}
	return record.NewReports(slices.Collect(maps.Keys(files))...), nil
}

// Unreported is the file, from .ledger/, the working tree's research/ holds
// for report n where the subject, the index or a commit, holds none, and
// why the subject lacks it; "" where the working tree holds none either.
func (f Files) Unreported(ctx context.Context, n int) (string, record.Absence, error) {
	if f.holdings.subject == working {
		return "", record.Absence{}, nil // its reports are those it holds
	}
	files, err := reportFiles(f.holdings.p.WorkingTree())
	name, ok := files[n]
	if err != nil || !ok {
		return "", record.Absence{}, err
	}
	file := path.Join("research", name)
	why, err := f.Absent(ctx, path.Join(Dir, file))
	return file, why, err
}

// Commit is the full hash of the commit c names, given by a hash, short or
// full, and whether the repository holds one.
func (f Files) Commit(ctx context.Context, c string) (record.Commit, bool, error) {
	full, ok, err := f.holdings.repo().Commit(ctx, c)
	return record.Commit(full), ok, err
}

// Holds reports which of objects the repository holds, asking git once.
func (f Files) Holds(ctx context.Context, objects []record.Object) (map[record.Object]bool, error) {
	names := make([]string, len(objects))
	for i, o := range objects {
		names[i] = string(o.Commit) + "^{commit}"
		if o.Path != "" {
			names[i] = string(o.Commit) + ":" + o.Path
		}
	}
	each, err := f.holdings.repo().HoldsEach(ctx, names)
	if err != nil {
		return nil, err
	}
	held := make(map[record.Object]bool, len(objects))
	for i, o := range objects {
		held[o] = each[i]
	}
	return held, nil
}

// Shallow reports whether the repository is a shallow clone, which lacks
// commits older than it fetched, so can't test the commits the record
// names.
func (f Files) Shallow(ctx context.Context) (bool, error) {
	return f.holdings.repo().Shallow(ctx)
}

// researchDir holds the research reports, from the repository's root.
const researchDir = Dir + "/research"

// reportFiles are the research reports tree holds in .ledger/research/, by
// number, each its file's name: of two with one number, which the check
// refuses, the first by name.
func reportFiles(tree fs.FS) (map[int]string, error) {
	entries, err := fs.ReadDir(tree, researchDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the research reports: %w", err)
	}
	files := make(map[int]string)
	for _, e := range entries {
		n, ok := reportNumber(e.Name())
		if _, taken := files[n]; ok && !taken && !e.IsDir() {
			files[n] = e.Name()
		}
	}
	return files, nil
}

// SharedReport is a research report two or more files are: its id, and
// those files, each from the repository's root, in order.
type SharedReport struct {
	ID    record.ID
	Files []string
}

// SharedReports are the research reports among files, each a path from the
// repository's root, that two or more files in .ledger/research/ are, in
// order of their numbers: the record names a report by its number alone, so
// each number is one file's.
func SharedReports(files []string) []SharedReport {
	byNumber := make(map[int][]string)
	for _, f := range files {
		name, in := strings.CutPrefix(f, researchDir+"/")
		if n, ok := reportNumber(name); in && ok && !strings.Contains(name, "/") {
			byNumber[n] = append(byNumber[n], f)
		}
	}
	var shared []SharedReport
	for _, n := range slices.Sorted(maps.Keys(byNumber)) {
		if len(byNumber[n]) > 1 {
			id := record.ID(fmt.Sprintf("%s%d", record.ResearchPrefix, n))
			shared = append(shared, SharedReport{ID: id, Files: slices.Sorted(slices.Values(byNumber[n]))})
		}
	}
	return shared
}

// reportNumber reads a report's number from the start of its file name.
func reportNumber(name string) (int, bool) {
	digits, _, ok := strings.Cut(name, "-")
	if !ok || len(digits) < 2 || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil && n > 0
}

// folder is the files under a folder on disk, as an fs.FS that opens nothing
// outside it: a link that leads out is refused.
type folder string

func (d folder) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	f, err := os.OpenInRoot(string(d), filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	return f, nil
}

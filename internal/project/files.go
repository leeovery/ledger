package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Files are the files in .ledger/ the record names, each by its path from
// there: session and frozen files by their headings, and research reports.
type Files struct {
	ledger   fs.FS // .ledger/, as the working tree, the index or a commit holds it
	settings settings.Settings
}

// NewFiles are the files in ledger, the record's folder, frozen as s says.
func NewFiles(ledger fs.FS, s settings.Settings) Files {
	return Files{ledger: ledger, settings: s}
}

// Headings are the file's headings outside fenced code, each as its slug
// path.
func (f Files) Headings(p string) ([][]string, error) {
	text, err := fs.ReadFile(f.ledger, p)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	var paths [][]string
	for _, h := range markdown.Headings(string(text)) {
		paths = append(paths, h.Path)
	}
	return paths, nil
}

// Frozen reports whether the settings freeze the file.
func (f Files) Frozen(p string) bool {
	return f.settings.Freezes(path.Join(Dir, p))
}

// Reports are the research reports: each file in .ledger/research/ whose
// name starts with a number of two digits or more, then a dash, is report
// R<number>.
func (f Files) Reports() (record.Reports, error) {
	entries, err := fs.ReadDir(f.ledger, "research")
	if errors.Is(err, fs.ErrNotExist) {
		return record.NewReports(), nil
	}
	if err != nil {
		return record.Reports{}, fmt.Errorf("list the research reports: %w", err)
	}
	var numbers []int
	for _, e := range entries {
		if n, ok := reportNumber(e.Name()); ok && !e.IsDir() {
			numbers = append(numbers, n)
		}
	}
	return record.NewReports(numbers...), nil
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

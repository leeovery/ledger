package project

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/record"
)

// Files are the files in .ledger/ the record names, each by its path from
// there: session and frozen files by their headings, and research reports.
type Files struct {
	dir    string   // .ledger/
	frozen []string // from the settings: paths from the repository's root
}

// Headings are the file's headings outside fenced code, each as its slug
// path. It reads only inside .ledger/, a link that leads out included.
func (f Files) Headings(p string) ([][]string, error) {
	file, err := os.OpenInRoot(f.dir, filepath.FromSlash(p))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	defer func() { _ = file.Close() }() // only read
	text, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	var paths [][]string
	for _, h := range markdown.Headings(string(text)) {
		paths = append(paths, h.Path)
	}
	return paths, nil
}

// Frozen reports whether the settings freeze the file: it, or a folder
// holding it, is among their frozen paths.
func (f Files) Frozen(p string) bool {
	fromRoot := path.Join(Dir, p)
	for _, frozen := range f.frozen {
		frozen = path.Clean(frozen)
		if fromRoot == frozen || strings.HasPrefix(fromRoot, frozen+"/") {
			return true
		}
	}
	return false
}

// Reports are the research reports: each file in .ledger/research/ whose
// name starts with a number of two digits or more, then a dash, is report
// R<number>.
func (f Files) Reports() (record.Reports, error) {
	entries, err := os.ReadDir(filepath.Join(f.dir, "research"))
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

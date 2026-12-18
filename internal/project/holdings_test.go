package project

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/record"
)

func TestHoldingsSayWhyEachSubjectLacksAPath(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	for _, f := range []string{"src/a.go", "src/b.go", "data/big.csv"} {
		write(t, filepath.Join(root, filepath.FromSlash(f)), "x\n")
	}
	if err := os.Symlink("../src/a.go", filepath.Join(root, "docs-link")); err != nil {
		t.Fatal(err)
	}
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("ls-files --cached --others --exclude-standard --full-name -z -- :(top,literal)data", "").
		Stdout("check-ignore --quiet -- :(top)data/big.csv", "")
	inIndex := listedTree{held: map[string]bool{"src/a.go": false, "docs-link": false, "vendor/lib": true}}
	inCommit := listedTree{held: map[string]bool{"src/a.go": false, "vendor/lib": true}}
	const ignored = "is ignored by git, so no commit holds it"
	tests := []struct {
		name string
		h    Holdings
		path string
		want record.Absence
	}{
		{"the working tree holds a file", p.WorkingHoldings(fake, nil), "src/a.go", record.Absence{}},
		{"the working tree holds a folder holding one", p.WorkingHoldings(fake, nil), "src", record.Absence{}},
		{"the working tree holds a link", p.WorkingHoldings(fake, nil), "docs-link", record.Absence{}},
		{"the working tree, a file git ignores", p.WorkingHoldings(fake, nil), "data/big.csv", record.Absence{Words: ignored}},
		{"the working tree, nothing there", p.WorkingHoldings(fake, nil), "nowhere.go", record.Absence{Words: "is not in the working tree", Nowhere: true}},
		{"the index holds a link", p.IndexHoldings(fake, inIndex), "docs-link", record.Absence{}},
		{"the index holds a submodule", p.IndexHoldings(fake, inIndex), "vendor/lib", record.Absence{}},
		{"the index holds what is inside a submodule", p.IndexHoldings(fake, inIndex), "vendor/lib/README.md", record.Absence{}},
		{"a commit holds what is inside a submodule", p.CommitHoldings(fake, inCommit), "vendor/lib/README.md", record.Absence{}},
		{"the index, a file not yet added", p.IndexHoldings(fake, inIndex), "src/b.go", record.Absence{Words: "is not in the index: git add src/b.go"}},
		{"the index, a file git ignores", p.IndexHoldings(fake, inIndex), "data/big.csv", record.Absence{Words: ignored}},
		{"the index, nothing there", p.IndexHoldings(fake, inIndex), "nowhere.go", record.Absence{Words: "is not in the index", Nowhere: true}},
		{"a commit, a file it lacks", p.CommitHoldings(fake, inCommit), "src/b.go", record.Absence{Words: "is not in this commit", Nowhere: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := tt.h.Absent(t.Context(), tt.path); err != nil || got != tt.want {
				t.Errorf("Absent(%s) = %+v, %v; want %+v", tt.path, got, err, tt.want)
			}
		})
	}
}

func TestFilesSayWhyTheIndexLacksAReportTheWorkingTreeHolds(t *testing.T) {
	root := newProject(t, "format = 1\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "research", "07-survey.md"), "report\n")
	p, err := Open(t.Context(), repoAt(root), record.Format)
	if err != nil {
		t.Fatal(err)
	}
	index := NewFiles(listedTree{}, p.Settings, p.IndexHoldings(gittest.New(), listedTree{}))

	file, why, err := index.Unreported(t.Context(), 7)
	none, _, noneErr := index.Unreported(t.Context(), 8)

	want := record.Absence{Words: "is not in the index: git add .ledger/research/07-survey.md"}
	if err != nil || file != "research/07-survey.md" || why != want || none != "" || noneErr != nil {
		t.Errorf("Unreported(7) = %q, %+v, %v and Unreported(8) = %q, %v; want research/07-survey.md, %+v, and none for 8",
			file, why, err, none, noneErr, want)
	}
}

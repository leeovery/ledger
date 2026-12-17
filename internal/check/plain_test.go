package check

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

// storedLine is a line in stored form.
const storedLine = "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"

// committed is the tree of the files a commit holds, as git stores them,
// read whole.
func committed(t *testing.T, files map[string]string) git.Tree {
	t.Helper()
	const commit = "c0ffee"
	tree, err := git.Repo{Runner: gittest.New().Tree(commit, files)}.CommitTree(t.Context(), commit, []string{"."}, func(string) bool { return true })
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}
	return tree
}

func TestPlainLinesNamesEachFileGitStoredWithALineLeftPlainByItsFirst(t *testing.T) {
	tree := committed(t, map[string]string{
		".ledger/record.jsonl":                  storedLine + storedLine,
		".ledger/now.md":                        storedLine + "- a thread\n" + "more\n",
		".ledger/sessions/2026/12/01-p4tq8n.md": "\n" + storedLine,
	})

	got, err := plainLines(tree)

	want := []Finding{
		{File: ".ledger/now.md", Line: 2, Text: storedPlain},
		{File: ".ledger/sessions/2026/12/01-p4tq8n.md", Line: 1, Text: storedPlain},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("plainLines() = %+v, %v; want %+v", got, err, want)
	}
}

func TestPlainLinesPassesARecordStoredWhollySealed(t *testing.T) {
	tree := committed(t, map[string]string{
		".ledger/record.jsonl": storedLine,
		".ledger/now.md":       storedLine + storedLine,
		".ledger/empty.md":     "",
	})

	if got, err := plainLines(tree); err != nil || len(got) != 0 {
		t.Errorf("plainLines() of a record wholly sealed = %+v, %v; want nothing", got, err)
	}
}

func TestPlainLinesPassesWhatTheFilterNeverSeals(t *testing.T) {
	tree := committed(t, map[string]string{
		".ledger/.gitattributes":          "* filter=ledger diff=ledger -text\n",
		".ledger/research/.gitattributes": "*.pdf binary\n",
		".ledger/access/lee":              "recipient: age1pq1x\n",
		".ledger.toml":                    settingsWith("encrypt = true\n"),
		"README.md":                       "# Read me\n",
	})

	if got, err := plainLines(tree); err != nil || len(got) != 0 {
		t.Errorf("plainLines() of the attributes at any depth, an access file and files beyond .ledger/ = %+v, %v; want nothing", got, err)
	}
}

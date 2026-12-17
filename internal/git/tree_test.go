package git_test

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	lsTree     = "ls-tree -r --full-tree -z --end-of-options " + headCommit + " .ledger"
	lsIndex    = "ls-files --stage --full-name -z -- :(top,literal).ledger"
	catBatch   = "cat-file --batch"
	logBlob    = "b37cc2ff11fba8dc077a10ebbc0aaca38093e9ab"
	logText    = `{"type":"decision"}` + "\n"
	ledgerOnly = ".ledger/"
)

// inLedger is a tree's want: the files under .ledger/.
func inLedger(p string) bool { return strings.HasPrefix(p, ledgerOnly) }

// ledger is the paths a tree lists in these tests: .ledger/.
var ledger = []string{".ledger"}

// trees are a commit's tree and the index's, each made through a fake git
// that lists the same files.
func trees(t *testing.T) map[string]func() (git.Tree, *gittest.Runner, error) {
	t.Helper()
	batch := git.Result{Stdout: sample(t, "cat-file-batch.stdout")}
	return map[string]func() (git.Tree, *gittest.Runner, error){
		"a commit": func() (git.Tree, *gittest.Runner, error) {
			fake := gittest.New().Seed(lsTree, git.Result{Stdout: sample(t, "ls-tree.stdout")}, nil).Seed(catBatch, batch, nil)
			tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, ledger, inLedger)
			return tree, fake, err
		},
		"the index": func() (git.Tree, *gittest.Runner, error) {
			fake := gittest.New().Seed(lsIndex, git.Result{Stdout: sample(t, "ls-files-stage.stdout")}, nil).Seed(catBatch, batch, nil)
			tree, err := git.Repo{Runner: fake}.IndexTree(t.Context(), ledger, inLedger)
			return tree, fake, err
		},
	}
}

func TestTreeReadsTheFilesItWantsInOneRun(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, fake, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}

			got, err := fs.ReadFile(tree, ".ledger/record.jsonl")

			if err != nil || string(got) != logText {
				t.Errorf("ReadFile(.ledger/record.jsonl) = %q, %v; want %q", got, err, logText)
			}
			ran := fake.Ran()
			wantStdin := logBlob + "\nd368bb5bcfaf7f9529f5dc0751fce526efdf93b6\n"
			// the listing, then the link's target, then the files wanted
			if last := ran[len(ran)-1]; len(ran) != 3 || string(last.Stdin) != wantStdin {
				t.Errorf("tree ran %d commands, the last piped %q; want 3, the last piped %q", len(ran), last.Stdin, wantStdin)
			}
		})
	}
}

func TestTreeListsFilesItDidNotReadButWillNotReadThem(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, _, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}

			info, statErr := fs.Stat(tree, "run.sh")
			_, readErr := fs.ReadFile(tree, "run.sh")

			if statErr != nil || info.IsDir() {
				t.Errorf("Stat(run.sh) = %v, %v; want the file", info, statErr)
			}
			if readErr == nil {
				t.Errorf("ReadFile(run.sh), a file not read, succeeded; want it refused")
			}
		})
	}
}

func TestTreeLeavesOutLinks(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, _, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}

			_, err = fs.Stat(tree, ".ledger/link")

			if !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Stat(.ledger/link) error = %v, want fs.ErrNotExist", err)
			}
		})
	}
}

func TestMapGivesEachFileReadWhatTheFunctionMakesOfIt(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, _, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}
			var given []string

			mapped, err := tree.Map(func(p string, data []byte) ([]byte, error) {
				given = append(given, p)
				return []byte(strings.ToUpper(string(data))), nil
			})

			if want := []string{".ledger/record.jsonl", ".ledger/sessions/2026-12-01.md"}; err != nil || !slices.Equal(given, want) {
				t.Fatalf("Map() = %v, giving %q; want the files read, %q", err, given, want)
			}
			if got, err := fs.ReadFile(mapped, ".ledger/record.jsonl"); err != nil || string(got) != strings.ToUpper(logText) {
				t.Errorf("the mapped log = %q, %v; want %q", got, err, strings.ToUpper(logText))
			}
			if got, err := fs.ReadFile(tree, ".ledger/record.jsonl"); err != nil || string(got) != logText {
				t.Errorf("the tree mapped, after Map = %q, %v; want it as it was, %q", got, err, logText)
			}
			if _, err := fs.ReadFile(mapped, "run.sh"); err == nil {
				t.Errorf("ReadFile(run.sh) of the mapped tree succeeded; want a file the tree didn't read still unread")
			}
		})
	}
}

func TestMapStopsAtTheFunctionsFirstError(t *testing.T) {
	tree, _, err := trees(t)["a commit"]()
	if err != nil {
		t.Fatalf("tree error = %v", err)
	}
	refused := errors.New("refused")

	_, err = tree.Map(func(string, []byte) ([]byte, error) { return nil, refused })

	if !errors.Is(err, refused) {
		t.Errorf("Map() error = %v, want the function's", err)
	}
}

func TestTreeListsItsFolders(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, _, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}

			var got []string
			err = fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
				if err == nil {
					got = append(got, p)
				}
				return err
			})

			want := []string{".", ".ledger", ".ledger/record.jsonl", ".ledger/sessions", ".ledger/sessions/2026-12-01.md", "run.sh"}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("WalkDir(.) = %q, %v; want %q", got, err, want)
			}
		})
	}
}

func TestTreeIsAnFS(t *testing.T) {
	for name, make := range trees(t) {
		t.Run(name, func(t *testing.T) {
			tree, _, err := make()
			if err != nil {
				t.Fatalf("tree error = %v", err)
			}
			ledger, err := fs.Sub(tree, ".ledger")
			if err != nil {
				t.Fatal(err)
			}

			if err := fstest.TestFS(ledger, "record.jsonl", "sessions/2026-12-01.md"); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestTreeLeavesOutAnUnmergedPathsStages(t *testing.T) {
	fake := gittest.New().Seed(lsIndex, git.Result{Stdout: sample(t, "ls-files-unmerged.stdout")}, nil)

	tree, err := git.Repo{Runner: fake}.IndexTree(t.Context(), ledger, inLedger)

	if _, statErr := fs.Stat(tree, ".ledger/record.jsonl"); err != nil || !errors.Is(statErr, fs.ErrNotExist) {
		t.Errorf("IndexTree() of an index holding only an unmerged path = %v, Stat %v; want no file", err, statErr)
	}
}

func TestTreeRefusesWhatGitWouldNeverPrint(t *testing.T) {
	const listed = "100644 blob " + logBlob + "\t.ledger/record.jsonl\x00"
	tests := []struct {
		name    string
		listing string
		batch   string
		want    string
	}{
		{"a missing blob", listed, logBlob + " missing\n", `git cat-file printed "` + logBlob + ` missing", not a blob's id, type and size`},
		{"contents cut short", listed, logBlob + " blob 20\n{\"type\"", `git cat-file printed "` + logBlob + ` blob 20", then less than its size`},
		{"a blob left out", listed, "", "git cat-file printed nothing for " + logBlob + ", the blob of .ledger/record.jsonl"},
		{"a path from the disk's root", "100644 blob " + logBlob + "\t/.ledger/record.jsonl\x00", "", `git listed "/.ledger/record.jsonl", not a file's path from the repository's root`},
		{"a path climbing out", "100644 blob " + logBlob + "\t.ledger/../../x\x00", "", `git listed ".ledger/../../x", not a file's path from the repository's root`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := gittest.New().Stdout(lsTree, tt.listing).Stdout(catBatch, tt.batch)

			_, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, ledger, inLedger)

			if err == nil || err.Error() != tt.want {
				t.Errorf("CommitTree() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func FuzzCommitTree(f *testing.F) {
	f.Add(sample(f, "ls-tree.stdout"), sample(f, "cat-file-batch.stdout"))
	f.Add(sample(f, "ls-files-stage.stdout"), sample(f, "cat-file-batch.stdout"))
	f.Fuzz(func(t *testing.T, listing, batch []byte) {
		fake := gittest.New().Seed(lsTree, git.Result{Stdout: listing}, nil).Seed(catBatch, git.Result{Stdout: batch}, nil)

		tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, ledger, func(string) bool { return true })
		if err != nil {
			return
		}

		err = fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				_, err = fs.ReadFile(tree, p)
			}
			return err
		})
		if err != nil {
			t.Errorf("CommitTree() of listing %q and batch %q made a tree that doesn't read whole: %v", listing, batch, err)
		}
	})
}

func TestTreesListOnlyThePathsAskedFor(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{".ledger/record.jsonl": "{}\n", "docs/a.md": "# A\n", "code.go": "package x\n"})
	repo := git.Repo{Runner: fake}
	all := func(string) bool { return true }

	tree, err := repo.CommitTree(t.Context(), headCommit, []string{".ledger", "docs/a.md"}, all)
	if err != nil {
		t.Fatal(err)
	}

	got, err := fs.Glob(tree, "*")
	if want := []string{".ledger", "docs"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("CommitTree(.ledger, docs/a.md) holds %q, %v; want %q", got, err, want)
	}
	if want := ": ls-tree -r --full-tree -z --end-of-options " + headCommit + " .ledger docs/a.md"; ran(fake)[0] != want {
		t.Errorf("CommitTree ran %q, want %q", ran(fake)[0], want)
	}
}

func TestTreesOfNoPathsAskGitNothing(t *testing.T) {
	fake := gittest.New()
	repo := git.Repo{Runner: fake}

	commit, err := repo.CommitTree(t.Context(), headCommit, nil, inLedger)
	index, indexErr := repo.IndexTree(t.Context(), nil, inLedger)

	for _, tree := range []git.Tree{commit, index} {
		if got, _ := fs.Glob(tree, "*"); len(got) != 0 {
			t.Errorf("a tree of no paths holds %q, want nothing", got)
		}
	}
	if err != nil || indexErr != nil || len(fake.Ran()) != 0 {
		t.Errorf("trees of no paths = %v, %v, running %d commands; want none", err, indexErr, len(fake.Ran()))
	}
}

func TestJoinHoldsWhatEachTreeHolds(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{".ledger/record.jsonl": "{}\n", "docs/a.md": "# A\n"})
	repo := git.Repo{Runner: fake}
	ledgerTree, err := repo.CommitTree(t.Context(), headCommit, ledger, inLedger)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := repo.CommitTree(t.Context(), headCommit, []string{"docs"}, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}

	joined := ledgerTree.Join(docs)

	if err := fstest.TestFS(joined, ".ledger/record.jsonl", "docs/a.md"); err == nil {
		t.Errorf("TestFS(joined) passed reading docs/a.md, which its tree was made without reading")
	}
	if data, err := fs.ReadFile(joined, ".ledger/record.jsonl"); err != nil || string(data) != "{}\n" {
		t.Errorf("the joined tree's log = %q, %v; want it read", data, err)
	}
	if _, err := fs.Stat(joined, "docs/a.md"); err != nil {
		t.Errorf("the joined tree doesn't hold docs/a.md: %v", err)
	}
}

func TestJoinKeepsAFileOnlyOneTreeRead(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{".ledger/record.jsonl": "{}\n", "docs/a.md": "# A\n"})
	repo := git.Repo{Runner: fake}
	ledgerTree, err := repo.CommitTree(t.Context(), headCommit, ledger, inLedger)
	if err != nil {
		t.Fatal(err)
	}
	everything, err := repo.CommitTree(t.Context(), headCommit, []string{"."}, func(p string) bool { return p == "docs/a.md" })
	if err != nil {
		t.Fatal(err)
	}

	joined := ledgerTree.Join(everything)

	if data, err := fs.ReadFile(joined, ".ledger/record.jsonl"); err != nil || string(data) != "{}\n" {
		t.Errorf("the joined tree's log, read by the first tree alone = %q, %v; want it read", data, err)
	}
	if data, err := fs.ReadFile(joined, "docs/a.md"); err != nil || string(data) != "# A\n" {
		t.Errorf("the joined tree's docs/a.md, read by the second = %q, %v; want it read", data, err)
	}
}

// walked are the paths WalkDir finds in tree, folders among them, in order.
func walked(t *testing.T, tree fs.FS) []string {
	t.Helper()
	var got []string
	err := fs.WalkDir(tree, ".", func(p string, _ fs.DirEntry, err error) error {
		got = append(got, p)
		return err
	})
	if err != nil {
		t.Fatalf("WalkDir(.) error = %v", err)
	}
	return got
}

func TestChangedWritesMovesAndRemovesFilesTakingOutFoldersLeftEmpty(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{
		".ledger/record.jsonl":           "old\n",
		".ledger/sessions/2026-12-01.md": "# 1 Dec\n",
		"docs/a.md":                      "# A\n",
	})
	tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, []string{"."}, func(p string) bool { return p != "docs/a.md" })
	if err != nil {
		t.Fatal(err)
	}
	written := map[string][]byte{".ledger/record.jsonl": []byte("new\n"), ".ledger/sessions/2026/12/01-p4tq8n.md": []byte("# 1 Dec\n")}

	changed := tree.Changed(written, []string{".ledger/sessions/2026-12-01.md"})

	want := []string{".", ".ledger", ".ledger/record.jsonl", ".ledger/sessions", ".ledger/sessions/2026", ".ledger/sessions/2026/12",
		".ledger/sessions/2026/12/01-p4tq8n.md", "docs", "docs/a.md"}
	if got := walked(t, changed); !slices.Equal(got, want) {
		t.Errorf("WalkDir(the tree changed) = %q, want %q", got, want)
	}
	if data, err := fs.ReadFile(changed, ".ledger/record.jsonl"); err != nil || string(data) != "new\n" {
		t.Errorf("the changed tree's log = %q, %v; want %q", data, err, "new\n")
	}
	if _, err := fs.ReadFile(changed, "docs/a.md"); err == nil {
		t.Error("the changed tree read docs/a.md, which its tree was made without reading; want it still unread")
	}
	if changed.Holds(".ledger/sessions/2026-12-01.md") || !changed.Holds("docs/a.md") {
		t.Errorf("the changed tree holds the session file removed %t, and docs/a.md %t; want false and true",
			changed.Holds(".ledger/sessions/2026-12-01.md"), changed.Holds("docs/a.md"))
	}
	if data, err := fs.ReadFile(tree, ".ledger/record.jsonl"); err != nil || string(data) != "old\n" {
		t.Errorf("the tree changed reads its log as %q, %v; want it left as it was", data, err)
	}
}

func TestChangedTakesOutAFolderLeftEmptyAllTheWayUp(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{".ledger/sessions/2026-12-01.md": "# 1 Dec\n", "README.md": "# R\n"})
	tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, []string{"."}, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}

	changed := tree.Changed(nil, []string{".ledger/sessions/2026-12-01.md"})

	if got, want := walked(t, changed), []string{".", "README.md"}; !slices.Equal(got, want) {
		t.Errorf("WalkDir(the tree changed) = %q, want %q", got, want)
	}
}

func TestTheZeroTreeChangedIsATreeOfItsFilesAlone(t *testing.T) {
	tree := git.Tree{}.Changed(map[string][]byte{".ledger.toml": []byte("format = 7\n"), ".ledger/people.toml": []byte("people = []\n")}, nil)

	if err := fstest.TestFS(tree, ".ledger.toml", ".ledger/people.toml"); err != nil {
		t.Error(err)
	}
}

func TestWorkingFilesAreWhatGitListsEachOnceInOrder(t *testing.T) {
	fake := gittest.New().Stdout("ls-files --cached --others --exclude-standard --full-name -z -- :(top,literal) :(top,literal)docs",
		"docs/b.md\x00a.md\x00docs/b.md\x00")

	got, err := git.Repo{Runner: fake}.WorkingFiles(t.Context(), []string{".", "docs"})

	if want := []string{"a.md", "docs/b.md"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("WorkingFiles(., docs) = %q, %v; want %q: an unmerged file is listed once for each side", got, err, want)
	}
}

func TestTreeFilesAreTheFilesItHoldsInOrder(t *testing.T) {
	fake := gittest.New().Tree(headCommit, map[string]string{"docs/b.md": "b\n", "a.md": "a\n"})
	tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headCommit, []string{"."}, func(string) bool { return false })

	if want := []string{"a.md", "docs/b.md"}; err != nil || !slices.Equal(tree.Files(), want) {
		t.Errorf("Files() = %q, %v; want %q", tree.Files(), err, want)
	}
}

func TestTreesHoldLinksSubmodulesAndWhatLiesInsideThemButListOnlyFiles(t *testing.T) {
	const (
		blobID   = "b37cc2ff11fba8dc077a10ebbc0aaca38093e9ab"
		commitID = "d368bb5bcfaf7f9529f5dc0751fce526efdf93b6"
	)
	listings := map[string]struct {
		args, out string
		tree      func(git.Repo) (git.Tree, error)
	}{
		"a commit": {
			args: "ls-tree -r --full-tree -z --end-of-options " + headCommit + " .",
			out:  "100644 blob " + blobID + "\ta.md\x00120000 blob " + blobID + "\tlink\x00160000 commit " + commitID + "\tvendor/lib\x00",
			tree: func(r git.Repo) (git.Tree, error) {
				return r.CommitTree(t.Context(), headCommit, []string{"."}, func(string) bool { return false })
			},
		},
		"the index": {
			args: "ls-files --stage --full-name -z -- :(top,literal)",
			out:  "100644 " + blobID + " 0\ta.md\x00120000 " + blobID + " 0\tlink\x00160000 " + commitID + " 0\tvendor/lib\x00",
			tree: func(r git.Repo) (git.Tree, error) {
				return r.IndexTree(t.Context(), []string{"."}, func(string) bool { return false })
			},
		},
	}
	for name, l := range listings {
		t.Run(name, func(t *testing.T) {
			fake := gittest.New().Stdout(l.args, l.out).Stdout(catBatch, blobID+" blob 10\n../outside\n") // the link leads out of the repository
			tree, err := l.tree(git.Repo{Runner: fake})
			if err != nil {
				t.Fatal(err)
			}

			for _, p := range []string{"a.md", "link", "vendor/lib", "vendor", ".", "vendor/lib/docs/README.md"} {
				if !tree.Holds(p) {
					t.Errorf("Holds(%s) = false, want true: a path inside a submodule is held where the submodule is", p)
				}
			}
			for _, p := range []string{"nowhere", "link/x", "a.md/x", "vendor/library"} {
				if tree.Holds(p) {
					t.Errorf("Holds(%s) = true, want false", p)
				}
			}
			if got := tree.Files(); !slices.Equal(got, []string{"a.md"}) {
				t.Errorf("Files() = %q, want a.md alone", got)
			}
		})
	}
}

func TestIgnoredAsksGit(t *testing.T) {
	fake := gittest.New().Stdout("check-ignore --quiet -- :(top)data/big.csv", "").Exit("check-ignore --quiet -- :(top)src/a.go", 1)
	r := git.Repo{Runner: fake}

	big, bigErr := r.Ignored(t.Context(), "data/big.csv")
	src, srcErr := r.Ignored(t.Context(), "src/a.go")

	if !big || src || bigErr != nil || srcErr != nil {
		t.Errorf("Ignored(data/big.csv) = %v, %v and Ignored(src/a.go) = %v, %v; want true then false", big, bigErr, src, srcErr)
	}
}

func TestReadAllReadsEachFileTheTreeLeftUnreadInOneRun(t *testing.T) {
	const notes = "# Notes\n"
	fake := gittest.New().Tree(headCommit, map[string]string{".ledger/record.jsonl": logText, ".ledger/notes.md": notes})
	repo := git.Repo{Runner: fake}
	tree, err := repo.CommitTree(t.Context(), headCommit, ledger, func(p string) bool { return p == ".ledger/record.jsonl" })
	if err != nil {
		t.Fatal(err)
	}
	before := len(fake.Ran())

	all, err := repo.ReadAll(t.Context(), tree)

	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	for f, want := range map[string]string{".ledger/record.jsonl": logText, ".ledger/notes.md": notes} {
		if got, err := fs.ReadFile(all, f); err != nil || string(got) != want {
			t.Errorf("ReadFile(%s) of the tree read whole = %q, %v; want %q", f, got, err, want)
		}
	}
	if ran := fake.Ran()[before:]; len(ran) != 1 || strings.Contains(string(ran[0].Stdin), logBlob) {
		t.Errorf("ReadAll() ran %d commands, piping %q; want one, reading only what the tree hadn't", len(ran), ran)
	}
	if _, err := fs.ReadFile(tree, ".ledger/notes.md"); err == nil {
		t.Error("ReadFile(.ledger/notes.md) of the tree first made succeeded; want it left as it was, unread")
	}
}

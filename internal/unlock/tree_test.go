package unlock_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/unlock"
)

// treeAt is the tree of the files under .ledger and docs that fake holds in
// the commit headTip, read whole.
func treeAt(t *testing.T, fake *gittest.Runner) git.Tree {
	t.Helper()
	tree, err := git.Repo{Runner: fake}.CommitTree(t.Context(), headTip, []string{".ledger", "docs"}, func(string) bool { return true })
	if err != nil {
		t.Fatalf("CommitTree() error = %v", err)
	}
	return tree
}

// noKeys is a Finder's Keys that fails the test where it is asked.
func noKeys(t *testing.T) func() ([]age.Identity, error) {
	t.Helper()
	return func() ([]age.Identity, error) {
		t.Errorf("the machine's keys were read")
		return nil, nil
	}
}

func readTree(t *testing.T, tree fs.FS, name string) string {
	t.Helper()
	data, err := fs.ReadFile(tree, name)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", name, err)
	}
	return string(data)
}

func TestOpenTreeOpensTheRecordsFilesWithTheRingThatOpensThem(t *testing.T) {
	ring := ringMadeAt(t, made)
	fake := gittest.New().Tree(headTip, map[string]string{
		".ledger/record.jsonl": string(sealed(t, ring, "{}\n")),
		".ledger/now.md":       string(sealed(t, ring, "# Now\n\n- a thread")),
	})
	f := finder(t, fake)
	f.Keys = noKeys(t)
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ring)); err != nil {
		t.Fatal(err)
	}

	opened, lock, err := f.Keyring().OpenTree(t.Context(), headTip, treeAt(t, fake))

	if err != nil || lock.Locked() {
		t.Fatalf("OpenTree() = locked at %+v, %v; want it opened", lock, err)
	}
	for name, want := range map[string]string{".ledger/record.jsonl": "{}\n", ".ledger/now.md": "# Now\n\n- a thread"} {
		if got := readTree(t, opened, name); got != want {
			t.Errorf("the opened %s = %q, want %q", name, got, want)
		}
	}
}

func TestOpenTreeLeavesLinesNoKeyOpensAndNamesTheFirst(t *testing.T) {
	ours, theirs := ringMadeAt(t, made), ringMadeAt(t, made)
	stored := string(sealed(t, ours, "ours\n")) + string(sealed(t, theirs, "theirs\n"))
	fake := withBranches(gittest.New().Tree(headTip, map[string]string{
		".ledger/now.md":     stored,
		".ledger/product.md": string(sealed(t, theirs, "theirs\n")),
	}).Exit(verify(headTip), 1).Exit(verify("HEAD"), 1))
	f := finder(t, fake, newIdentity(t))
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ours)); err != nil {
		t.Fatal(err)
	}

	opened, lock, err := f.Keyring().OpenTree(t.Context(), headTip, treeAt(t, fake))

	want := project.Lock{File: ".ledger/now.md", Line: 2, Key: newestID(theirs)}
	if err != nil || lock != want {
		t.Fatalf("OpenTree() = locked at %+v, %v; want %+v, the first line left sealed", lock, err, want)
	}
	if got, want := readTree(t, opened, ".ledger/now.md"), "ours\n"+string(sealed(t, theirs, "theirs\n")); got != want {
		t.Errorf("the opened now.md = %q, want %q: the line under our key opened, the other as it was", got, want)
	}
}

func TestOpenTreeLeavesFilesOutsideTheRecordAsTheyAre(t *testing.T) {
	ring := ringMadeAt(t, made)
	quoted := string(sealed(t, ring, "quoted\n"))
	fake := gittest.New().Tree(headTip, map[string]string{"docs/ciphertext.md": quoted})
	f := finder(t, fake)
	f.Keys = noKeys(t)
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ring)); err != nil {
		t.Fatal(err)
	}

	opened, lock, err := f.Keyring().OpenTree(t.Context(), headTip, treeAt(t, fake))

	if got := readTree(t, opened, "docs/ciphertext.md"); err != nil || lock.Locked() || got != quoted {
		t.Errorf("OpenTree() = docs/ciphertext.md %q, locked at %+v, %v; want it as git holds it, and nothing locked", got, lock, err)
	}
}

func TestOpenTreeOfPlainFilesReadsNoKeysAndAsksGitNothingMore(t *testing.T) {
	fake := gittest.New().Tree(headTip, map[string]string{".ledger/record.jsonl": "{}\n", "docs/a.md": "# A\n"})
	tree := treeAt(t, fake)
	listed := len(fake.Ran())
	cache := filepath.Join(t.TempDir(), "cache")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	keyring := unlock.Finder{Repo: git.Repo{Runner: fake}, Cache: unlock.Cache(cache), Keys: noKeys(t)}.Keyring()

	opened, lock, err := keyring.OpenTree(t.Context(), headTip, tree)

	if err != nil || lock.Locked() || readTree(t, opened, ".ledger/record.jsonl") != "{}\n" {
		t.Errorf("OpenTree() of plain files = locked at %+v, %v; want them as they are, the cache, a folder, never read", lock, err)
	}
	if ran := len(fake.Ran()); ran != listed {
		t.Errorf("OpenTree() of plain files ran %d git commands, want none", ran-listed)
	}
}

func TestOpenTreeTakesAPastedStoredLineAsTextNotLocked(t *testing.T) {
	ring := ringMadeAt(t, made)
	pasted := string(sealed(t, ring, "secret\n"))
	stored := string(sealed(t, ring, pasted)) // sealed as text, as clean seals a stored line pasted in
	fake := gittest.New().Tree(headTip, map[string]string{".ledger/now.md": stored})
	f := finder(t, fake)
	f.Keys = noKeys(t)
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ring)); err != nil {
		t.Fatal(err)
	}

	opened, lock, err := f.Keyring().OpenTree(t.Context(), headTip, treeAt(t, fake))

	if err != nil || lock.Locked() {
		t.Fatalf("OpenTree() of a pasted stored line = locked at %+v, %v; want it open", lock, err)
	}
	if got := readTree(t, opened, ".ledger/now.md"); got != pasted {
		t.Errorf("the opened now.md = %q, want the pasted line as it was typed, %q", got, pasted)
	}
}

func TestOpenFileOpensWhatTheKeysOpenAndNamesTheLineLeftSealed(t *testing.T) {
	ours, theirs := ringMadeAt(t, made), ringMadeAt(t, made)
	stored := string(sealed(t, ours, "ours\n")) + string(sealed(t, theirs, "theirs\n"))
	fake := withBranches(gittest.New().Index(map[string]string{}).Exit(verify("HEAD"), 1).
		Exit(verify("MERGE_HEAD"), 1).Exit(verify("CHERRY_PICK_HEAD"), 1).Exit(verify("REBASE_HEAD"), 1))
	f := finder(t, fake, newIdentity(t))
	if _, err := f.Cache.Add(t.Context(), unlock.Opens(ours)); err != nil {
		t.Fatal(err)
	}

	opened, lock, err := f.Keyring().OpenFile(t.Context(), ".ledger/now.md", []byte(stored))

	want := project.Lock{File: ".ledger/now.md", Line: 2, Key: newestID(theirs)}
	if err != nil || lock != want {
		t.Fatalf("OpenFile() = locked at %+v, %v; want %+v", lock, err, want)
	}
	if got, want := string(opened), "ours\n"+string(sealed(t, theirs, "theirs\n")); got != want {
		t.Errorf("OpenFile() = %q, want %q: the line under our key opened, the other as it was", got, want)
	}
}

func TestOpenFileOfAPlainFileReadsNoKeys(t *testing.T) {
	f := finder(t, gittest.New())
	f.Keys = noKeys(t)

	opened, lock, err := f.Keyring().OpenFile(t.Context(), ".ledger/now.md", []byte("# Now\n"))

	if err != nil || lock.Locked() || string(opened) != "# Now\n" {
		t.Errorf("OpenFile() of a plain file = %q, locked at %+v, %v; want it as it is", opened, lock, err)
	}
}

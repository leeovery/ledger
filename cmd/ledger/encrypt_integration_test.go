//go:build integration

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/unlock"
)

const (
	nowFile     = ".ledger/now.md"
	nowText     = "# Now\n\n- encryption: phase 1\n"
	sessionText = "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n"
)

// encrypted is a repository whose record Lee encrypted with the key lee,
// the keys folder and the global git config the test's own, and Ledger's
// git hooks off.
type encrypted struct {
	t    *testing.T
	root string
	keys string // the folder XDG_CONFIG_HOME names, holding ledger/keys
}

// newEncrypted is a repository whose record was committed plain, then
// encrypted with ledger key new and ledger encrypt on, and committed again.
func newEncrypted(t *testing.T) *encrypted {
	t.Helper()
	isolate(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	e := &encrypted{t: t, root: resolvedTemp(t), keys: t.TempDir()}
	t.Setenv("XDG_CONFIG_HOME", e.keys)
	t.Setenv("LEDGER_KEY", "")
	e.git("init", "-q", "-b", "main")
	e.git("config", "user.name", "Lee")
	e.git("config", "user.email", "lee@example.invalid")
	write(t, filepath.Join(e.root, ".ledger.toml"), "format = 4\nowner = \"Lee\"\n")
	write(t, filepath.Join(e.root, nowFile), nowText)
	write(t, filepath.Join(e.root, sessionFile), sessionText)
	write(t, filepath.Join(e.root, logFile), "")
	t.Chdir(e.root)
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "plain")

	if code, stdout, stderr := ledger(t, "", "key", "new", "lee"); code != 0 {
		t.Fatalf("ledger key new lee = %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, stderr := ledger(t, "", "encrypt", "on"); code != 0 {
		t.Fatalf("ledger encrypt on = %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")
	return e
}

func resolvedTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func (e *encrypted) git(args ...string) string {
	e.t.Helper()
	return gitAt(e.t, e.root, args...)
}

// gitAt runs git in dir, failing the test where it fails, and gives what
// it printed on stdout.
func gitAt(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, stderr, err := gitMay(t, dir, args...)
	if err != nil {
		t.Fatalf("git %q in %s: %v\n%s", args, dir, err, stderr)
	}
	return out
}

func gitMay(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// allStored reports whether every line of text is in stored form.
func allStored(text string) bool {
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, "L1:") {
			return false
		}
	}
	return text != ""
}

func TestEncryptOnStoresTheRecordSealedAndKeepsItPlainOnDisk(t *testing.T) {
	e := newEncrypted(t)

	for _, f := range []string{nowFile, sessionFile} {
		if blob := e.git("cat-file", "blob", "HEAD:"+f); !allStored(blob) {
			t.Errorf("git stores %s as %q, want every line sealed", f, blob)
		}
	}
	if got := read(t, filepath.Join(e.root, nowFile)); got != nowText {
		t.Errorf("%s reads %q on disk, want it plain", nowFile, got)
	}
	if status := e.git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the commit = %q, want nothing changed", status)
	}
	for _, f := range []string{".ledger/access/lee", ".ledger/.gitattributes"} {
		if blob := e.git("cat-file", "blob", "HEAD:"+f); strings.Contains(blob, "L1:") || blob == "" {
			t.Errorf("git stores %s as %q, want it as written", f, blob)
		}
	}
	if blob := e.git("cat-file", "blob", "HEAD:.ledger.toml"); !strings.Contains(blob, "encrypt = true") {
		t.Errorf("git stores .ledger.toml as %q, want encrypt = true", blob)
	}
}

func TestEncryptOnSaysWhatItDidAndLeavesTheCommit(t *testing.T) {
	isolate(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := resolvedTemp(t)
	gitAt(t, root, "init", "-q", "-b", "main")
	write(t, filepath.Join(root, ".ledger.toml"), "format = 4\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, nowFile), nowText)
	t.Chdir(root)

	code, stdout, stderr := ledger(t, "", "key", "new", "lee")
	if code != 0 || !strings.Contains(stdout, "\nage1pq1") || !strings.Contains(stdout, "a password manager is a good place for it\n") ||
		!strings.HasSuffix(stdout, "set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain\n") {
		t.Fatalf("ledger key new lee = %d, stdout %q, stderr %q; want its public key, where to keep it, and the filter set", code, stdout, stderr)
	}
	code, stdout, stderr = ledger(t, "", "encrypt", "on")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "wrote .ledger/access/lee, .ledger/.gitattributes, .ledger.toml\n") ||
		strings.Contains(stdout, "global git config") || !strings.HasSuffix(stdout, "next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk\n") {
		t.Errorf("ledger encrypt on = %d, stdout %q, stderr %q; want what it wrote, the filter already set, and the commit left to make", code, stdout, stderr)
	}
	for key, want := range map[string]string{"filter.ledger.process": "filter", "filter.ledger.required": "true", "diff.ledger.textconv": "cat"} {
		if got := gitAt(t, root, "config", "--global", "--get", key); !strings.HasSuffix(got, want+"\n") {
			t.Errorf("git config --global %s = %q, want it to end %q", key, got, want)
		}
	}
	if out, _, err := gitMay(t, root, "config", "--global", "--get", "diff.ledger.cachetextconv"); err == nil {
		t.Errorf("diff.ledger.cachetextconv = %q, want it never set", out)
	}
	if code, _, stderr := ledger(t, "", "encrypt", "on"); code != 1 || !strings.HasPrefix(stderr, "ledger: encryption is already on") {
		t.Errorf("ledger encrypt on again = %d, stderr %q; want it refused, as it's on", code, stderr)
	}
}

func TestACloneWithTheKeyChecksTheRecordOutPlain(t *testing.T) {
	e := newEncrypted(t)
	for _, workers := range []string{"1", "8"} {
		t.Run("checkout.workers "+workers, func(t *testing.T) {
			clone := filepath.Join(t.TempDir(), "clone")

			gitAt(t, e.root, "-c", "checkout.workers="+workers, "-c", "checkout.thresholdForParallelism=1", "clone", "-q", e.root, clone)

			for f, want := range map[string]string{nowFile: nowText, sessionFile: sessionText} {
				if got := read(t, filepath.Join(clone, f)); got != want {
					t.Errorf("the clone's %s reads %q, want %q", f, got, want)
				}
			}
			if status := gitAt(t, clone, "status", "--porcelain"); status != "" {
				t.Errorf("git status in the clone = %q, want nothing changed", status)
			}
		})
	}
}

func TestAWorktreeChecksTheRecordOutPlain(t *testing.T) {
	e := newEncrypted(t)
	worktree := filepath.Join(t.TempDir(), "wt")

	e.git("worktree", "add", "-q", "-b", "side", worktree)

	if got := read(t, filepath.Join(worktree, nowFile)); got != nowText {
		t.Errorf("the worktree's %s reads %q, want %q", nowFile, got, nowText)
	}
	if status := gitAt(t, worktree, "status", "--porcelain"); status != "" {
		t.Errorf("git status in the worktree = %q, want nothing changed", status)
	}
}

func TestACloneWithNoKeyHoldsCiphertextAndCantCommitAPlainLine(t *testing.T) {
	e := newEncrypted(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	clone := filepath.Join(t.TempDir(), "clone")

	gitAt(t, e.root, "clone", "-q", e.root, clone)

	if got := read(t, filepath.Join(clone, nowFile)); !allStored(got) {
		t.Errorf("the keyless clone's %s reads %q, want its lines sealed", nowFile, got)
	}
	if status := gitAt(t, clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in the keyless clone = %q, want nothing changed", status)
	}
	write(t, filepath.Join(clone, nowFile), read(t, filepath.Join(clone, nowFile))+"a plain line\n")
	_, stderr, err := gitMay(t, clone, "commit", "-q", "-am", "plain")
	if err == nil {
		t.Fatalf("git commit of a plain line with no key succeeded, want it refused")
	}
	if !strings.Contains(stderr, "ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored\n") {
		t.Errorf("git commit of a plain line with no key said %q, want the record locked", stderr)
	}
	if blob := gitAt(t, clone, "cat-file", "blob", "HEAD:"+nowFile); strings.Contains(blob, "a plain line") {
		t.Errorf("git stores %s as %q, want the plain line never stored", nowFile, blob)
	}
}

func TestGitDiffReadsPlainThroughTextconv(t *testing.T) {
	e := newEncrypted(t)
	write(t, filepath.Join(e.root, nowFile), nowText+"- the filter: phase 2\n")

	diff := e.git("diff")

	if !strings.Contains(diff, "\n+- the filter: phase 2\n") || !strings.Contains(diff, "\n # Now\n") || strings.Contains(diff, "L1:") {
		t.Errorf("git diff = %q, want the change and its context plain", diff)
	}
}

// TestAKeyOnlyAnotherBranchHoldsOpensButNeverSeals plants, on a branch, a
// ring holding a key dated ten years on, locked to lee's key, and a line
// sealed under it: lee's clone opens the line, but seals a new one with
// the key on main (D108).
func TestAKeyOnlyAnotherBranchHoldsOpensButNeverSeals(t *testing.T) {
	e := newEncrypted(t)
	cached, err := unlock.CacheIn(filepath.Join(e.root, ".git")).Read()
	if err != nil {
		t.Fatal(err)
	}
	ours, _ := cached.Opening().Newest()
	later, err := crypt.NewKey(time.Now().AddDate(10, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	planted, err := cached.Opening().Add(later)
	if err != nil {
		t.Fatal(err)
	}
	laterOnly, err := crypt.NewRing(later)
	if err != nil {
		t.Fatal(err)
	}
	line, err := laterOnly.Seal(crypt.File{Plain: []byte("planted\n")})
	if err != nil {
		t.Fatal(err)
	}
	e.git("switch", "-q", "-c", "planted")
	write(t, filepath.Join(e.root, ".ledger/access/lee"), string(lockFor(t, planted, e.recipient())))
	write(t, filepath.Join(e.root, ".ledger/planted.md"), string(line))
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "planted")
	e.git("switch", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	gitAt(t, e.root, "clone", "-q", e.root, clone)

	gitAt(t, clone, "switch", "-q", "planted")
	write(t, filepath.Join(clone, nowFile), nowText+"written on the branch\n")
	gitAt(t, clone, "commit", "-q", "-am", "a line on the branch")

	if got := read(t, filepath.Join(clone, ".ledger/planted.md")); got != "planted\n" {
		t.Errorf("the branch's planted.md reads %q, want it opened by the planted key", got)
	}
	blob := gitAt(t, clone, "cat-file", "blob", "HEAD:"+nowFile)
	lines := strings.Split(strings.TrimSuffix(blob, "\n"), "\n")
	if last, want := lines[len(lines)-1], "L1:"+string(ours.ID())+":"; !strings.HasPrefix(last, want) {
		t.Errorf("the new line is stored as %q, want it sealed with main's key, %s, never the planted %s", last, ours.ID(), later.ID())
	}
}

// recipient is lee's public key, as ledger key list prints it.
func (e *encrypted) recipient() string {
	e.t.Helper()
	code, stdout, stderr := ledger(e.t, "", "key", "list")
	name, key, ok := strings.Cut(strings.TrimSuffix(stdout, "\n"), " ")
	if code != 0 || !ok || name != "lee" || stderr != "" {
		e.t.Fatalf("ledger key list = %d, stdout %q, stderr %q; want lee's key alone", code, stdout, stderr)
	}
	return key
}

// lockFor is an access file locking ring for recipient.
func lockFor(t *testing.T, ring crypt.Ring, recipient string) []byte {
	t.Helper()
	f, err := access.Lock(ring, recipient)
	if err != nil {
		t.Fatal(err)
	}
	return f.Encode()
}

func TestCheckingOut400FilesOf40LinesTakesUnderASecond(t *testing.T) {
	shipped := shippedLedger(t)
	e := newEncrypted(t)
	e.git("config", "--global", "filter.ledger.process", "'"+shipped+"' filter")
	for f := range 400 {
		var text strings.Builder
		for l := range 40 {
			fmt.Fprintf(&text, "File %d, line %d: a decision talked through, then written down as D%d.\n", f, l, f*40+l)
		}
		write(t, filepath.Join(e.root, ".ledger", "many", fmt.Sprintf("%03d.md", f)), text.String())
	}
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "many")
	if err := os.RemoveAll(filepath.Join(e.root, ".ledger", "many")); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	e.git("checkout", "--", ".ledger/many")
	took := time.Since(start)

	if took >= time.Second {
		t.Errorf("checking out 400 files of 40 lines took %v, want under a second", took)
	}
	if got := read(t, filepath.Join(e.root, ".ledger", "many", "399.md")); !strings.HasPrefix(got, "File 399, line 0: ") {
		t.Errorf("399.md reads %q, want it plain", got)
	}
}

// shippedLedger is ledger built as it ships, for git to run as the filter
// where its speed is measured: this test binary, built with the race
// detector, takes about a second to start. It is built before the test
// isolates the environment, so the build reads the toolchain's own cache.
func shippedLedger(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ledger")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

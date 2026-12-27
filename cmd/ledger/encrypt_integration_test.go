//go:build integration

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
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
	*machine
	root string
	keys string // the folder XDG_CONFIG_HOME names, holding ledger/keys
}

// newPlain is a repository whose record was committed plain, the keys
// folder and the global git config the test's own, and lee's key made, so
// the machine is set up for the filter. The test runs in it.
func newPlain(t *testing.T) *encrypted {
	t.Helper()
	m := newMachine(t)
	e := &encrypted{machine: m, root: resolvedTemp(t), keys: m.getenv("XDG_CONFIG_HOME")}
	e.git("init", "-q", "-b", "main")
	e.git("config", "user.name", "Lee")
	e.git("config", "user.email", "lee@example.invalid")
	writeLeeAlone(t, e.root)
	write(t, filepath.Join(e.root, attributes.File), string(attributes.Union()))
	write(t, filepath.Join(e.root, nowFile), nowText)
	write(t, filepath.Join(e.root, sessionFile), sessionText)
	write(t, filepath.Join(e.root, logFile), "")
	m.cd(e.root)
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "plain")
	m.mustLedger("key", "new", "lee")
	return e
}

// newEncrypted is a repository whose record was committed plain, then
// encrypted with ledger key new and ledger encrypt on, and committed again.
func newEncrypted(t *testing.T) *encrypted {
	t.Helper()
	e := newPlain(t)
	e.mustLedger("encrypt", "on")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")
	return e
}

func (e *encrypted) git(args ...string) string {
	e.t.Helper()
	return e.gitAt(e.root, args...)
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
	t.Parallel()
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
	if blob := e.git("cat-file", "blob", "HEAD:.ledger/access/"+lee); strings.Contains(blob, "L1:") || blob == "" {
		t.Errorf("git stores .ledger/access/%s as %q, want it as written", lee, blob)
	}
	if blob, want := e.git("cat-file", "blob", "HEAD:"+attributes.File), string(attributes.Union())+string(filter.Attributes()); blob != want {
		t.Errorf("git stores %s as %q, want the union lines kept, the filter's beside them, %q", attributes.File, blob, want)
	}
	if blob := e.git("cat-file", "blob", "HEAD:.ledger.toml"); !strings.Contains(blob, "encrypt = true") {
		t.Errorf("git stores .ledger.toml as %q, want encrypt = true", blob)
	}
}

func TestEncryptOnSaysWhatItDidAndLeavesTheCommit(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	root := resolvedTemp(t)
	m.gitAt(root, "init", "-q", "-b", "main")
	writeLeeAlone(t, root)
	write(t, filepath.Join(root, nowFile), nowText)
	m.cd(root)

	code, stdout, stderr := m.ledger("", "key", "new", "lee")
	if code != 0 || !strings.Contains(stdout, "\nage1pq1") || !strings.Contains(stdout, "a password manager is a good place for it\n") ||
		!strings.HasSuffix(stdout, "set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain\n") {
		t.Fatalf("ledger key new lee = %d, stdout %q, stderr %q; want its public key, where to keep it, and the filter set", code, stdout, stderr)
	}
	code, stdout, stderr = m.ledger("", "encrypt", "on")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "wrote .ledger/access/"+lee+", .ledger/.gitattributes, .ledger.toml\n") ||
		strings.Contains(stdout, "global git config") || !strings.HasSuffix(stdout, "next: commit .ledger.toml and .ledger/, which git stores encrypted, and keeps plain on disk\n") {
		t.Errorf("ledger encrypt on = %d, stdout %q, stderr %q; want what it wrote, the filter already set, and the commit left to make", code, stdout, stderr)
	}
	for key, want := range map[string]string{"filter.ledger.process": "filter", "filter.ledger.required": "true", "diff.ledger.textconv": "cat"} {
		if got := m.gitAt(root, "config", "--global", "--get", key); !strings.HasSuffix(got, want+"\n") {
			t.Errorf("git config --global %s = %q, want it to end %q", key, got, want)
		}
	}
	if out, _, err := m.gitMayAt(root, "config", "--global", "--get", "diff.ledger.cachetextconv"); err == nil {
		t.Errorf("diff.ledger.cachetextconv = %q, want it never set", out)
	}
	if code, _, stderr := m.ledger("", "encrypt", "on"); code != 1 || !strings.HasPrefix(stderr, "ledger: encryption is already on") {
		t.Errorf("ledger encrypt on again = %d, stderr %q; want it refused, as it's on", code, stderr)
	}
}

func TestACloneWithTheKeyChecksTheRecordOutPlain(t *testing.T) {
	t.Parallel()
	e := newEncrypted(t)
	for _, workers := range []string{"1", "8"} {
		t.Run("checkout.workers "+workers, func(t *testing.T) {
			m := e.on(t)
			clone := filepath.Join(t.TempDir(), "clone")

			m.gitAt(e.root, "-c", "checkout.workers="+workers, "-c", "checkout.thresholdForParallelism=1", "clone", "-q", e.root, clone)

			for f, want := range map[string]string{nowFile: nowText, sessionFile: sessionText} {
				if got := read(t, filepath.Join(clone, f)); got != want {
					t.Errorf("the clone's %s reads %q, want %q", f, got, want)
				}
			}
			if status := m.gitAt(clone, "status", "--porcelain"); status != "" {
				t.Errorf("git status in the clone = %q, want nothing changed", status)
			}
		})
	}
}

func TestAWorktreeChecksTheRecordOutPlain(t *testing.T) {
	t.Parallel()
	e := newEncrypted(t)
	worktree := filepath.Join(t.TempDir(), "wt")

	e.git("worktree", "add", "-q", "-b", "side", worktree)

	if got := read(t, filepath.Join(worktree, nowFile)); got != nowText {
		t.Errorf("the worktree's %s reads %q, want %q", nowFile, got, nowText)
	}
	if status := e.gitAt(worktree, "status", "--porcelain"); status != "" {
		t.Errorf("git status in the worktree = %q, want nothing changed", status)
	}
}

func TestACloneWithNoKeyHoldsCiphertextAndCantCommitAPlainLine(t *testing.T) {
	t.Parallel()
	e := newEncrypted(t)
	e.setenv("XDG_CONFIG_HOME", t.TempDir())
	global := filepath.Join(t.TempDir(), "gitconfig") // a machine Ledger never set up
	write(t, global, noMaintenance)
	e.setenv("GIT_CONFIG_GLOBAL", global)
	clone := filepath.Join(t.TempDir(), "clone")

	e.gitAt(e.root, "clone", "-q", e.root, clone)
	e.cd(clone)
	code, _, stderr := e.ledger("", "list")

	want := "ledger: set Ledger's filter in the global git config, so git stores an encrypted record encrypted and checks it out plain\n" +
		"ledger: the record is locked on this machine, so only what it can read is shown: .ledger/now.md:1 is sealed with key "
	if code != 0 || !strings.HasPrefix(stderr, want) {
		t.Errorf("ledger list in the keyless clone = %d, stderr %q; want 0 and %q", code, stderr, want)
	}
	if got := e.gitAt(clone, "config", "--global", "--get", "filter.ledger.required"); got != "true\n" {
		t.Errorf("filter.ledger.required in %s = %q, want true", global, got)
	}
	if got := read(t, filepath.Join(clone, nowFile)); !allStored(got) {
		t.Errorf("the keyless clone's %s reads %q, want its lines sealed", nowFile, got)
	}
	if status := e.gitAt(clone, "status", "--porcelain"); status != "" {
		t.Errorf("git status in the keyless clone = %q, want nothing changed", status)
	}
	write(t, filepath.Join(clone, nowFile), read(t, filepath.Join(clone, nowFile))+"a plain line\n")
	_, stderr, err := e.gitMayAt(clone, "commit", "-q", "-am", "plain")
	if err == nil {
		t.Fatalf("git commit of a plain line with no key succeeded, want it refused")
	}
	if !strings.Contains(stderr, "ledger: can't store .ledger/now.md: the record is locked on this machine, so no plain line can be stored\n") {
		t.Errorf("git commit of a plain line with no key said %q, want the record locked", stderr)
	}
	if blob := e.gitAt(clone, "cat-file", "blob", "HEAD:"+nowFile); strings.Contains(blob, "a plain line") {
		t.Errorf("git stores %s as %q, want the plain line never stored", nowFile, blob)
	}
}

// TestAKeyFromAnEncryptOnUndoneNeverSeals: a clone, x, turns encryption on,
// then backs it out; later it pulls the encryption the first repository
// turned on earlier, and a line written in x is sealed with that key, never
// x's own newer one, which only x's cache holds (D108).
func TestAKeyFromAnEncryptOnUndoneNeverSeals(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	x := filepath.Join(resolvedTemp(t), "x")
	e.git("clone", "-q", e.root, x)
	e.mustLedger("encrypt", "on")
	e.cd(x)
	e.mustLedger("encrypt", "on")
	e.gitAt(x, "reset", "-q", "--hard")
	e.gitAt(x, "clean", "-fdq")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")
	shared, undone := madeIn(t, e.root), madeIn(t, x)
	if !undone.Made().After(shared.Made()) {
		t.Fatalf("x's key was made %v, the first's %v; want x's the newer", undone.Made(), shared.Made())
	}

	e.gitAt(x, "pull", "-q", "--ff-only")
	write(t, filepath.Join(x, nowFile), nowText+"written in x\n")
	e.gitAt(x, "-c", "user.name=Lee", "-c", "user.email=lee@example.invalid", "commit", "-q", "-am", "a line")

	blob := e.gitAt(x, "cat-file", "blob", "HEAD:"+nowFile)
	for line := range strings.Lines(blob) {
		if !strings.HasPrefix(line, "L1:"+string(shared.ID())+":") {
			t.Errorf("x stores the line %q, want it sealed with the key pulled, %s, never x's undone %s", line, shared.ID(), undone.ID())
		}
	}
}

// madeIn is the newest key the repository at root made, as its cache marks
// it.
func madeIn(t *testing.T, root string) crypt.Key {
	t.Helper()
	cached, err := unlock.CacheIn(filepath.Join(root, ".git")).Read()
	if err != nil {
		t.Fatal(err)
	}
	newest, ok := cached.Made().Newest()
	if !ok {
		t.Fatalf("the cache in %s marks no key made there", root)
	}
	return newest
}

func TestEncryptOnThatCantStageLeavesEncryptionOffAndCanBeRunAgain(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	lock := filepath.Join(e.root, ".git", "index.lock")
	write(t, lock, "")

	code, _, stderr := e.ledger("", "encrypt", "on")

	if code != 1 || !strings.HasPrefix(stderr, "ledger: can't stage .ledger/access/"+lee+", so encryption stays off: ") ||
		!strings.Contains(stderr, "\nfix: once git can stage, as when another git command holding the index has finished, run ledger encrypt on again\n") {
		t.Errorf("ledger encrypt on with the index locked = %d, stderr %q; want it to fail, saying encryption stays off, and the fix", code, stderr)
	}
	if got := read(t, filepath.Join(e.root, ".ledger.toml")); strings.Contains(got, "encrypt") {
		t.Fatalf(".ledger.toml after the failed encrypt on reads %q, want encryption off", got)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}

	stdout := e.mustLedger("encrypt", "on")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")

	key, _, _ := strings.Cut(strings.TrimPrefix(stdout, "made the project key "), ",")
	for line := range strings.Lines(e.git("cat-file", "blob", "HEAD:"+nowFile)) {
		if !strings.HasPrefix(line, "L1:"+key+":") {
			t.Errorf("git stores the line %q, want it sealed with the key the second encrypt on made, %s", line, key)
		}
	}
}

func TestGitDiffReadsPlainThroughTextconv(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	write(t, filepath.Join(e.root, ".ledger", "access", lee), string(lockFor(t, planted, e.leesRecipient())))
	write(t, filepath.Join(e.root, ".ledger/planted.md"), string(line))
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "planted")
	e.git("switch", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	e.gitAt(e.root, "clone", "-q", e.root, clone)

	e.gitAt(clone, "switch", "-q", "planted")
	write(t, filepath.Join(clone, nowFile), nowText+"written on the branch\n")
	e.gitAt(clone, "commit", "-q", "-am", "a line on the branch")

	if got := read(t, filepath.Join(clone, ".ledger/planted.md")); got != "planted\n" {
		t.Errorf("the branch's planted.md reads %q, want it opened by the planted key", got)
	}
	blob := e.gitAt(clone, "cat-file", "blob", "HEAD:"+nowFile)
	lines := strings.Split(strings.TrimSuffix(blob, "\n"), "\n")
	if last, want := lines[len(lines)-1], "L1:"+string(ours.ID())+":"; !strings.HasPrefix(last, want) {
		t.Errorf("the new line is stored as %q, want it sealed with main's key, %s, never the planted %s", last, ours.ID(), later.ID())
	}
}

// leesRecipient is lee's public key, the only one in the keys folder, as
// ledger key list prints it.
func (m *machine) leesRecipient() string {
	m.t.Helper()
	code, stdout, stderr := m.ledger("", "key", "list")
	name, key, ok := strings.Cut(strings.TrimSuffix(stdout, "\n"), " ")
	if code != 0 || !ok || name != "lee" || stderr != "" {
		m.t.Fatalf("ledger key list = %d, stdout %q, stderr %q; want lee's key alone", code, stdout, stderr)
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
	t.Parallel()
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

	took := e.gitCPU(e.root, "checkout", "--", ".ledger/many")

	if took >= time.Second {
		t.Errorf("checking out 400 files of 40 lines took %v of CPU, git's and the filter's, want under a second", took)
	}
	if got := read(t, filepath.Join(e.root, ".ledger", "many", "399.md")); !strings.HasPrefix(got, "File 399, line 0: ") {
		t.Errorf("399.md reads %q, want it plain", got)
	}
}

// shippedLedger is ledger built as it ships, for git to run as the filter
// where its speed is measured, rather than this test binary, built with the
// race detector. It is built in the test process's environment, so the
// build reads the toolchain's own cache.
func shippedLedger(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ledger")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func TestEncryptOnThatFailsStagingTheRecordAgainLeavesItPlain(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	session := filepath.Join(e.root, sessionFile)
	if err := os.Chmod(session, 0); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := e.ledger("", "encrypt", "on")

	if err := os.Chmod(session, 0o644); err != nil {
		t.Fatal(err)
	}
	if code != 1 || !strings.HasPrefix(stderr, "ledger: can't stage .ledger/ encrypted, so encryption stays off: ") {
		t.Errorf("ledger encrypt on, a file of the record unreadable = %d, stderr %q; want it to fail, encryption off", code, stderr)
	}
	e.offThenOnForAnotherKey()
}

func TestEncryptOnThatFailsWritingTheSettingsLeavesTheRecordPlain(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	if err := os.Chmod(e.root, 0o500); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := e.ledger("", "encrypt", "on")

	if err := os.Chmod(e.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if code != 1 || !strings.HasPrefix(stderr, "ledger: can't write .ledger.toml, so encryption stays off: ") {
		t.Errorf("ledger encrypt on, the settings unwritable = %d, stderr %q; want it to fail, encryption off", code, stderr)
	}
	e.offThenOnForAnotherKey()
}

// offThenOnForAnotherKey checks encryption is off after a failed encrypt
// on: its access file isn't left, the attributes hold the union lines
// alone, the index is the plain commit's, and nothing of the record stages
// encrypted. Then encrypt on for another key works, leaving no access file
// from the run that failed.
func (e *encrypted) offThenOnForAnotherKey() {
	t := e.t
	t.Helper()
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", lee)); !os.IsNotExist(err) {
		t.Errorf(".ledger/access/%s after the failed encrypt on: %v; want it gone", lee, err)
	}
	if got := read(t, filepath.Join(e.root, attributes.File)); got != string(attributes.Union()) {
		t.Errorf("%s after the failed encrypt on reads %q, want the union lines alone", attributes.File, got)
	}
	if staged := e.git("diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("the index after the failed encrypt on differs from the plain commit in %q, want in nothing", staged)
	}
	e.git("add", "-A")
	if status := e.git("status", "--porcelain"); status != "" {
		t.Fatalf("git status after git add -A = %q; want nothing changed from the plain commit", status)
	}

	e.mustLedger("key", "new", "desk")
	stdout := e.mustLedger("encrypt", "on", "--key", "desk")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")

	if got := e.git("ls-files", ".ledger/access"); got != ".ledger/access/"+lee+"\n" {
		t.Errorf("git tracks %q under .ledger/access, want Lee's access file alone, locked for desk", got)
	}
	key, _, _ := strings.Cut(strings.TrimPrefix(stdout, "made the project key "), ",")
	for line := range strings.Lines(e.git("cat-file", "blob", "HEAD:"+nowFile)) {
		if !strings.HasPrefix(line, "L1:"+key+":") {
			t.Errorf("git stores the line %q, want it sealed with desk's project key, %s", line, key)
		}
	}
}

func TestAddingAfterEncryptOnThenGitResetTellsTheKeysMakerToStageItsAccessFile(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	e.mustLedger("encrypt", "on")
	e.git("reset", "-q")

	_, stderr, err := e.gitMayAt(e.root, "add", "-A")

	if err == nil || !strings.Contains(stderr, "\nfix: stage the access file ledger encrypt on wrote first, with git add .ledger/access, then add again\n") {
		t.Fatalf("git add -A after encrypt on, then git reset = %v, stderr %q; want it refused, with the fix to stage the access file first", err, stderr)
	}
	e.git("add", ".ledger/access")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted")
	if blob := e.git("cat-file", "blob", "HEAD:"+nowFile); !allStored(blob) {
		t.Errorf("git stores %s as %q, want every line sealed", nowFile, blob)
	}
}

// TestALockedCleanAfterAFailedEncryptOnAsksForAccess: a clone's encrypt on
// fails, then it pulls encryption turned on for someone else's key alone.
// Writing a line is refused, and the fix is to ask for access: the failed
// run's key, undone, is no key of the person's to stage.
func TestALockedCleanAfterAFailedEncryptOnAsksForAccess(t *testing.T) {
	t.Parallel()
	e := newPlain(t)
	lee := e.keys
	x := filepath.Join(resolvedTemp(t), "x")
	e.git("clone", "-q", e.root, x)
	e.cd(x)
	lock := filepath.Join(x, ".git", "index.lock")
	write(t, lock, "")
	if code, _, stderr := e.ledger("", "encrypt", "on"); code != 1 {
		t.Fatalf("ledger encrypt on with the index locked = %d, stderr %q; want it to fail", code, stderr)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	e.setenv("XDG_CONFIG_HOME", t.TempDir())
	e.cd(e.root)
	e.mustLedger("key", "new", "sam")
	e.mustLedger("encrypt", "on")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "encrypted for sam")
	e.setenv("XDG_CONFIG_HOME", lee)

	e.gitAt(x, "pull", "-q", "--ff-only")
	write(t, filepath.Join(x, nowFile), read(t, filepath.Join(x, nowFile))+"a plain line\n")
	_, stderr, err := e.gitMayAt(x, "-c", "user.name=Lee", "-c", "user.email=lee@example.invalid", "commit", "-q", "-am", "a line")

	if want := editRefusedFix(nowFile, "ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder"); err == nil || !strings.Contains(stderr, want) {
		t.Errorf("git commit of a plain line, with no access = %v, stderr %q; want it refused, with %q", err, stderr, want)
	}
}

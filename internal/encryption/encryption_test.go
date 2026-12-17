package encryption_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/setup"
	"github.com/leeovery/ledger/internal/unlock"
)

// The people of every world these tests make, by id: Lee, at the
// keyboard, Sam and Kim.
const (
	leeID = "p4tq8n"
	samID = "p8nbdy"
	kimID = "p6gc8z"
)

const (
	settingsText = "format = 7\n"
	// peopleText lists the people of every world these tests make, and
	// its contact, counsel.
	peopleText = "people = [\n  { id = \"" + leeID + "\", name = \"Lee\" },\n  { id = \"" + samID + "\", name = \"Sam\" },\n  { id = \"" + kimID + "\", name = \"Kim\" },\n]\n\n" +
		"contacts = [\n  { id = \"c7hw2d\", name = \"counsel\" },\n]\n"
	stageLee      = "add -- :(top,literal).ledger/access/" + leeID
	stageAttrs    = "add -- :(top,literal).ledger/.gitattributes"
	renormalize   = "add --renormalize -- :(top,literal).ledger"
	stageSettings = "add -- :(top,literal).ledger.toml"
	// listStaged lists what the index holds under .ledger/ and of the
	// settings, every stage: what on and off stage.
	listStaged = "ls-files --stage --full-name -z -- :(top,literal).ledger :(top,literal).ledger.toml"
	// putBack puts entries back in the index.
	putBack = "update-index -z --index-info"
	// listUnmerged and listDeleted ask git for the files the index holds
	// unmerged, and those of the record gone from disk.
	listUnmerged = "ls-files --unmerged --full-name -z -- :/"
	listDeleted  = "ls-files --deleted --full-name -z -- :(top,literal).ledger"
	// mergeHead asks git where MERGE_HEAD is, which lists the commits a
	// merge under way joins.
	mergeHead = "rev-parse --path-format=absolute --git-path MERGE_HEAD"
)

// indexLocked is git refusing to stage, as another git command holds the
// index.
var indexLocked = git.Result{Stderr: []byte("fatal: Unable to create '.git/index.lock': File exists.\n")}

// world is a project set up for Ledger in a folder of its own, at this
// Ledger's format, its people Lee, Sam and Kim, its contact counsel, its attributes the union
// lines init writes, a keys folder beside it, and git
// faked: its global config holding nothing, and
// its index now.md sealed, as a renormalize may leave it, and plain.md
// plain, which each add that succeeds changes.
type world struct {
	root  string
	keys  keys.Folder
	git   *gittest.Runner
	index map[string]string // what the index holds, by path
}

func newWorld(t *testing.T) *world {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".ledger.toml"), settingsText)
	writeFile(t, filepath.Join(root, ".ledger", "people.toml"), peopleText)
	writeFile(t, filepath.Join(root, ".ledger", "now.md"), "# Now\n")
	writeFile(t, filepath.Join(root, ".ledger", ".gitattributes"), string(attributes.Union()))
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Stdout(stageLee, "").
		Stdout(stageAttrs, "").
		Stdout(renormalize, "").
		Stdout(stageSettings, "").
		Stdout(putBack, "").
		Stdout(listUnmerged, "").
		Stdout(listDeleted, "").
		Exit(headCommit, 1).
		Stdout(mergeHead, filepath.Join(root, ".git", "MERGE_HEAD")+"\n")
	fake.Exit(`config --global --null --get-regexp ^(filter\.ledger\.process|filter\.ledger\.required|diff\.ledger\.textconv)$`, 1)
	w := &world{root: root, keys: keys.Folder(filepath.Join(t.TempDir(), "keys")), git: fake}
	w.setIndex(map[string]string{".ledger/now.md": "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n", ".ledger/plain.md": "plain\n"})
	return w
}

// setIndex has the index hold files, each path mapped to its text.
func (w *world) setIndex(files map[string]string) {
	w.index = maps.Clone(files)
	w.git.Index(w.index)
}

// staging is git as w fakes it, where each add that succeeds changes the
// index, as git's does: each path added is then in it, staged.
type staging struct{ w *world }

func (s staging) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	res, err := s.w.git.Run(ctx, cmd)
	if err != nil || len(cmd.Args) == 0 || cmd.Args[0] != "add" {
		return res, err
	}
	_, added, _ := strings.Cut(strings.Join(cmd.Args, " "), " -- ")
	for p := range strings.FieldsSeq(added) {
		s.w.index[strings.TrimPrefix(p, ":(top,literal)")] = "staged\n"
	}
	s.w.git.Index(s.w.index)
	return res, nil
}

// enabler is an Enabler for w, the ledger on the PATH this one.
func (w *world) enabler(t *testing.T) encryption.Enabler {
	t.Helper()
	ledger := filepath.Join(t.TempDir(), "ledger")
	writeFile(t, ledger, "#!/bin/sh\n")
	for _, value := range []string{"'" + ledger + "' filter", "true", "cat"} {
		for _, key := range []string{"filter.ledger.process", "filter.ledger.required", "diff.ledger.textconv"} {
			w.git.Stdout("config --global --replace-all "+key+" "+value, "")
		}
	}
	return encryption.Enabler{
		Git:     staging{w},
		Keys:    w.keys,
		Machine: setup.Machine{Git: w.git, Binary: ledger, Self: ledger},
		Now:     func() time.Time { return time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC) },
	}
}

// on is what Enable takes to lock the project key for the key named key,
// the keys w's folder holds, Lee at the keyboard.
func (w *world) on(t *testing.T, key string) encryption.On {
	t.Helper()
	held, err := w.keys.Read("")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	return encryption.On{Held: held.Keys, Key: key, Person: leeID}
}

func (w *world) project(t *testing.T) project.Project {
	t.Helper()
	p, err := project.Open(t.Context(), git.Repo{Runner: w.git}, record.Format)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return p
}

func (w *world) newKey(t *testing.T, name string) keys.Key {
	t.Helper()
	k, err := w.keys.New(name)
	if err != nil {
		t.Fatalf("New(%s) error = %v", name, err)
	}
	return k
}

func (w *world) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func ran(fake *gittest.Runner) []string {
	var out []string
	for _, c := range fake.Ran() {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

func TestEnableLocksANewProjectKeyForThePersonsKey(t *testing.T) {
	w := newWorld(t)
	lee := w.newKey(t, "lee")

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+leeID)))
	if err != nil || file.Recipient() != lee.Recipient() {
		t.Fatalf("the access file reads %v; want one locked for lee's key", err)
	}
	ring, err := file.Open(lee.Identity())
	if newest, _ := ring.Newest(); err != nil || newest.ID() != got.Key {
		t.Errorf("lee's key opens %v, %v; want the ring of the project key made, %s", ring, err, got.Key)
	}
	want := encryption.Enabled{Key: got.Key, For: "lee", Wrote: []string{".ledger/access/" + leeID, ".ledger/.gitattributes", ".ledger.toml"}, Machine: true}
	if got.For != want.For || !slices.Equal(got.Wrote, want.Wrote) || !got.Machine {
		t.Errorf("Enable() = %+v, want %+v", got, want)
	}
}

func TestEnableNamesThePersonsAccessFileByTheirID(t *testing.T) {
	w := newWorld(t)
	lee := w.newKey(t, "laptop")

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	if file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+leeID))); err != nil || file.Recipient() != lee.Recipient() {
		t.Errorf("access/%s reads %v; want it locked for the key laptop", leeID, err)
	}
	if !slices.Contains(got.Wrote, ".ledger/access/"+leeID) || slices.Contains(got.Wrote, ".ledger/access/laptop") {
		t.Errorf("Enable() wrote %q, want the access file named by Lee's id, not the key's name", got.Wrote)
	}
}

func TestEnableStagesWhatItWritesAndTheRecordAgainThenTurnsTheSettingOnAndStagesIt(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	want := "record.jsonl merge=union\nsessions/** merge=union\npeople.toml merge=union\n* filter=ledger diff=ledger -text\n.gitattributes -filter -diff\naccess/** -filter -diff\npeople.toml -filter -diff\n"
	if got := w.read(t, ".ledger/.gitattributes"); got != want {
		t.Errorf(".ledger/.gitattributes reads %q, want %q: the filter's lines beside the union lines", got, want)
	}
	if got, want := w.read(t, ".ledger.toml"), "format = 7\nencrypt = true\n"; got != want {
		t.Errorf(".ledger.toml reads %q, want %q", got, want)
	}
	staged := slices.DeleteFunc(ran(w.git), func(c string) bool { return !strings.HasPrefix(c, "add ") })
	if want := []string{stageLee, stageAttrs, renormalize, stageSettings}; !slices.Equal(staged, want) {
		t.Errorf("Enable() staged with %q, want %q: the access file, the attributes, .ledger again, then the settings", staged, want)
	}
}

// indexBefore is what the index lists under .ledger/ and of the settings,
// every stage, before Enable runs.
func (w *world) indexBefore(t *testing.T) string {
	t.Helper()
	return w.listing(t, listStaged)
}

// listing is what git prints for list, a listing of the index.
func (w *world) listing(t *testing.T, list string) string {
	t.Helper()
	res, err := w.git.Run(t.Context(), git.Command{Args: strings.Fields(list)})
	if err != nil {
		t.Fatal(err)
	}
	return string(res.Stdout)
}

// putBackWith is what was last piped to git to put the index back, and
// whether it was.
func putBackWith(fake *gittest.Runner) (string, bool) {
	for _, c := range slices.Backward(fake.Ran()) {
		if strings.Join(c.Args, " ") == putBack {
			return string(c.Stdin), true
		}
	}
	return "", false
}

func TestEnableThatFailsUndoesWhatItWroteAndCanBeRunAgainForAnotherKey(t *testing.T) {
	tests := []struct {
		name     string
		fail     string // the git command that fails, if one does
		lockRoot bool   // whether the repository's root can't be written, so the settings can't
		staged   bool   // whether it staged anything before it failed, so the index is put back
	}{
		{name: "staging the access file", fail: stageLee},
		{name: "staging the attributes", fail: stageAttrs, staged: true},
		{name: "staging the record again", fail: renormalize, staged: true},
		{name: "writing the settings", lockRoot: true, staged: true},
		{name: "staging the settings", fail: stageSettings, staged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.newKey(t, "lee")
			before := w.indexBefore(t)
			if tt.fail != "" {
				w.git.Seed(tt.fail, indexLocked, &gittest.ExitError{Code: 128})
			}
			if tt.lockRoot {
				lockRoot(t, w.root)
			}

			_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.Contains(err.Error(), "so encryption stays off") || !strings.HasSuffix(fixer.Fix(), "run ledger encrypt on again") {
				t.Fatalf("Enable() failing at %s = %v; want encryption off, and the fix to run it again", tt.name, err)
			}
			if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf(".ledger/access after Enable() failed at %s: %v; want it gone", tt.name, err)
			}
			if got := w.read(t, ".ledger/.gitattributes"); got != string(attributes.Union()) {
				t.Errorf(".ledger/.gitattributes after Enable() failed at %s reads %q, want it put back as it was", tt.name, got)
			}
			if got := w.read(t, ".ledger.toml"); got != settingsText {
				t.Errorf(".ledger.toml after Enable() failed at %s reads %q, want it as it was", tt.name, got)
			}
			if got, ok := putBackWith(w.git); ok != tt.staged || ok && !strings.HasSuffix(got, before) {
				t.Errorf("Enable() failing at %s put the index back with %q, %t; want %t, ending in what the index held before, %q", tt.name, got, ok, tt.staged, before)
			}

			unlockRoot(t, w.root)
			if tt.fail != "" {
				w.git.Stdout(tt.fail, "")
			}
			desk := w.newKey(t, "desk")
			if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "desk")); err != nil {
				t.Fatalf("Enable(--key desk) again = %v, want encryption on", err)
			}
			if file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+leeID))); err != nil || file.Recipient() != desk.Recipient() {
				t.Errorf(".ledger/access/%s after the run for desk reads %v; want it locked for desk's key, nothing left from the run that failed", leeID, err)
			}
		})
	}
}

func TestEnableThatFailsLeavesTheFilesThatWereThereAsTheyWere(t *testing.T) {
	tests := []struct {
		name string
		// files are on disk before, from the root, given a public key of
		// someone else's.
		files func(recipient string) map[string]string
	}{
		{"attributes already the filter's", func(string) map[string]string {
			return map[string]string{".ledger/.gitattributes": string(filter.Attributes())}
		}},
		{"an access file kept from before", func(recipient string) map[string]string {
			return map[string]string{".ledger/access/" + samID: "recipient: " + recipient + "\n"}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.newKey(t, "lee")
			files := tt.files(newIdentity(t).Recipient().String())
			for path, text := range files {
				writeFile(t, filepath.Join(w.root, filepath.FromSlash(path)), text)
			}
			w.git.Stdout(stageSam, "")
			before := w.indexBefore(t)
			lockRoot(t, w.root)

			if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err == nil {
				t.Fatalf("Enable() with %s, the settings unwritable = no error, want it failed", tt.name)
			}

			for path, text := range files {
				if got := w.read(t, path); got != text {
					t.Errorf("%s after Enable() failed reads %q, want it as it was, %q", path, got, text)
				}
			}
			if got, ok := putBackWith(w.git); !ok || !strings.HasSuffix(got, before) {
				t.Errorf("Enable() failing put the index back with %q, %t; want it ending in what the index held before, %q, the record staged plain as it was", got, ok, before)
			}
		})
	}
}

func TestEnableThatFailsPutsBackAnAccessFileTrackedButNotOnDisk(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	w.setIndex(map[string]string{".ledger/now.md": "# Now\n", ".ledger/access/" + leeID: "an older access file\n"})
	before := w.indexBefore(t)
	w.git.Seed(stageAttrs, indexLocked, &gittest.ExitError{Code: 128})

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err == nil {
		t.Fatal("Enable() with the index locked = no error, want it failed")
	}

	if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access", leeID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger/access/%s after Enable() failed: %v; want it not on disk, as before", leeID, err)
	}
	if got, ok := putBackWith(w.git); !ok || !strings.HasSuffix(got, before) || !strings.Contains(before, ".ledger/access/"+leeID) {
		t.Errorf("Enable() failing put the index back with %q, %t; want it ending in what the index held before, %q, Lee's access file tracked", got, ok, before)
	}
	if got := ran(w.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "rm ") }) {
		t.Errorf("Enable() failing ran %q, want no file's deletion staged", got)
	}
}

func TestEnableThatFailsTakesAwayEveryFolderItMade(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	if err := os.RemoveAll(filepath.Join(w.root, ".ledger")); err != nil {
		t.Fatal(err)
	}
	w.git.Seed(stageLee, indexLocked, &gittest.ExitError{Code: 128})

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err == nil {
		t.Fatal("Enable() with the index locked = no error, want it failed")
	}

	if _, err := os.Stat(filepath.Join(w.root, ".ledger")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger after Enable() failed, made by it with access/ inside: %v; want it gone", err)
	}
}

// interrupting is git, as next runs it, interrupted, as Ctrl-C would, as it
// is asked to run at: it cancels the run's context and fails it. Like
// exec, it runs nothing once the context it is given has ended.
type interrupting struct {
	next   git.Runner
	at     string
	cancel context.CancelFunc
}

func (r interrupting) Run(ctx context.Context, cmd git.Command) (git.Result, error) {
	if strings.Join(cmd.Args, " ") == r.at {
		r.cancel()
	}
	if err := ctx.Err(); err != nil {
		return git.Result{}, err
	}
	return r.next.Run(ctx, cmd)
}

func TestEnableInterruptedStillUndoesWhatItWrote(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	before := w.indexBefore(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e := w.enabler(t)
	e.Git = interrupting{next: e.Git, at: renormalize, cancel: cancel}

	_, err := e.Enable(ctx, w.project(t), w.on(t, ""))

	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "so encryption stays off") {
		t.Fatalf("Enable() interrupted at the renormalize = %v; want it interrupted, encryption off", err)
	}
	if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".ledger/access after Enable() was interrupted: %v; want it gone", err)
	}
	if got := w.read(t, ".ledger/.gitattributes"); got != string(attributes.Union()) {
		t.Errorf(".ledger/.gitattributes after Enable() was interrupted reads %q, want it put back as it was", got)
	}
	if got, ok := putBackWith(w.git); !ok || !strings.HasSuffix(got, before) {
		t.Errorf("Enable() interrupted put the index back with %q, %t; want it put back all the same", got, ok)
	}
}

func TestEnableThatFailsTakesTheKeyItMadeOutOfTheCache(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	w.git.Seed(stageLee, indexLocked, &gittest.ExitError{Code: 128})

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err == nil {
		t.Fatal("Enable() with the index locked = no error, want it failed")
	}

	cached, err := unlock.CacheIn(filepath.Join(w.root, ".git")).Read()
	if err != nil || len(cached.Opening().Keys()) != 0 {
		t.Errorf("the cache after a failed Enable() holds %v, made here %v, %v; want nothing", cached.Opening(), cached.Made(), err)
	}
}

func TestEnableSaysWhereUndoingFailedToo(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	w.git.Seed(renormalize, indexLocked, &gittest.ExitError{Code: 128}).
		Seed(putBack, indexLocked, &gittest.ExitError{Code: 128})

	_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

	fixer, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	want := "once what stopped it is fixed, run ledger encrypt on again, which writes what it needs afresh"
	if !ok || strings.Contains(err.Error(), "stays off") || !strings.Contains(err.Error(), "undoing it failed too, so encryption may be half on") || fixer.Fix() != want {
		t.Errorf("Enable() whose undoing failed = %v; want it to say so, and the fix %q", err, want)
	}
}

// lockRoot takes writing away from the repository's root, so no file can be
// made there, its git folder made first for the cache; unlockRoot gives it
// back.
func lockRoot(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".git", "ledger"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unlockRoot(t, root) })
}

func unlockRoot(t *testing.T, root string) {
	t.Helper()
	if err := os.Chmod(root, 0o700); err != nil {
		t.Error(err)
	}
}

func TestEnableKeepsTheProjectKeyInTheCacheAsOneMadeHere(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	cached, err := unlock.CacheIn(filepath.Join(w.root, ".git")).Read()
	if err != nil || keyID(cached.Made()) != got.Key {
		t.Errorf("the cache marks %v made here, %v; want %s", cached.Made(), err, got.Key)
	}
}

// keyID is the id of r's newest key.
func keyID(r crypt.Ring) crypt.KeyID {
	newest, _ := r.Newest()
	return newest.ID()
}

func TestEnableLocksForTheKeyNamedAmongSeveral(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "laptop")
	desk := w.newKey(t, "desk")

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "desk")); err != nil {
		t.Fatalf("Enable(--key desk) error = %v", err)
	}

	if file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+leeID))); err != nil || file.Recipient() != desk.Recipient() {
		t.Errorf("Lee's access file reads %v; want one locked for desk's key", err)
	}
}

func TestEnableAddsTheFiltersLinesBesideEveryLineThere(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	writeFile(t, filepath.Join(w.root, ".ledger", ".gitattributes"), string(attributes.Union())+"*.md diff=markdown\n")

	if _, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, "")); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}

	if got, want := w.read(t, ".ledger/.gitattributes"), string(attributes.Union())+"*.md diff=markdown\n"+string(filter.Attributes()); got != want {
		t.Errorf(".ledger/.gitattributes reads %q, want %q", got, want)
	}
}

func TestEnableRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name     string
		keys     []string // the keys in the keys folder, by name
		key      string   // the key named, "" for none
		settings string   // .ledger.toml, where it isn't settingsText
		want     string
		wantFix  string
	}{
		{
			name:    "a keys folder with no key",
			want:    "there's no key in the keys folder, ",
			wantFix: "make one with ledger key new NAME, then ledger encrypt on",
		},
		{
			name:    "several keys and none named",
			keys:    []string{"laptop", "desk"},
			want:    "the keys folder holds 2 keys, desk, laptop, and encrypt on locks the project key for one",
			wantFix: "name it: ledger encrypt on --key NAME",
		},
		{
			name:    "a key named that isn't there",
			keys:    []string{"laptop"},
			key:     "desk",
			want:    "the keys folder holds no key named desk: it holds laptop",
			wantFix: "ledger encrypt on --key NAME, naming one of them",
		},
		{
			name:     "a record already encrypted",
			keys:     []string{"lee"},
			settings: settingsText + "encrypt = true\n",
			want:     "encryption is already on: .ledger.toml sets encrypt = true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			for _, name := range tt.keys {
				w.newKey(t, name)
			}
			if tt.settings != "" {
				writeFile(t, filepath.Join(w.root, ".ledger.toml"), tt.settings)
			}
			settingsBefore := w.read(t, ".ledger.toml")

			_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, tt.key))

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || !strings.HasPrefix(err.Error(), tt.want) || fixer.Fix() != tt.wantFix {
				t.Errorf("Enable(%q) error = %v; want %q, fix %q", tt.key, err, tt.want, tt.wantFix)
			}
			if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Enable(%q) refused made .ledger/access: %v; want nothing written", tt.key, err)
			}
			if got := w.read(t, ".ledger.toml"); got != settingsBefore {
				t.Errorf("Enable(%q) refused left .ledger.toml reading %q, want it as it was", tt.key, got)
			}
			if got := ran(w.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "add ") || strings.Contains(c, "--replace-all") }) {
				t.Errorf("Enable(%q) refused ran %q, want nothing staged or set", tt.key, got)
			}
		})
	}
}

// keep writes the file named name in .ledger/access, an access file as
// encryption turned off leaves it, or a request, keeping recipient alone.
func (w *world) keep(t *testing.T, name, recipient string) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".ledger", "access", name), "recipient: "+recipient+"\n")
	w.git.Stdout("add -- :(top,literal).ledger/access/"+name, "")
}

// turnedOff has w's settings set encrypt = false, as ledger encrypt off
// leaves them.
func (w *world) turnedOff(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".ledger.toml"), settingsText+"encrypt = false\n")
}

func TestEnableAgainLocksTheNewRingForEveryKeyKept(t *testing.T) {
	w := newWorld(t)
	w.turnedOff(t)
	lee, sam := w.newKey(t, "lee"), newIdentity(t)
	w.keep(t, leeID, lee.Recipient())
	w.keep(t, samID, sam.Recipient().String())

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() with Lee's and Sam's access files kept = %v, want encryption on", err)
	}

	for who, id := range map[string]age.Identity{leeID: lee.Identity(), samID: sam} {
		file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+who)))
		if err != nil {
			t.Fatalf("access/%s after Enable(): %v", who, err)
		}
		if ring, err := file.Open(id); err != nil || keyID(ring) != got.Key {
			t.Errorf("%s's key opens %v, %v from access/%s; want the ring of the project key made, %s", who, ring, err, who, got.Key)
		}
	}
	wrote := []string{".ledger/access/" + leeID, ".ledger/access/" + samID, ".ledger/.gitattributes", ".ledger.toml"}
	if got.For != "lee" || !slices.Equal(got.Kept, []record.Holder{samID}) || !slices.Equal(got.Wrote, wrote) {
		t.Errorf("Enable() = %+v; want it locked for lee, Sam kept, and %q written", got, wrote)
	}
}

func TestEnableAgainLocksTheNewRingForTheKeyNamedWhereNoKeptFileIsForIt(t *testing.T) {
	w := newWorld(t)
	w.turnedOff(t)
	lee, sam := w.newKey(t, "lee"), newIdentity(t)
	w.keep(t, samID, sam.Recipient().String())

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() with Sam's access file kept = %v, want encryption on", err)
	}

	file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+leeID)))
	if err != nil || file.Recipient() != lee.Recipient() {
		t.Fatalf("access/%s after Enable() reads %v; want one locked for lee's key", leeID, err)
	}
	if !slices.Equal(got.Kept, []record.Holder{samID}) || !slices.Equal(got.Wrote, []string{".ledger/access/" + samID, ".ledger/access/" + leeID, ".ledger/.gitattributes", ".ledger.toml"}) {
		t.Errorf("Enable() = %+v; want Sam kept, and Lee's access file written after it", got)
	}
}

func TestEnableAgainLeavesARequestKeptAsItIsLockingNothingForIt(t *testing.T) {
	w := newWorld(t)
	w.turnedOff(t)
	w.newKey(t, "lee")
	asking := newIdentity(t).Recipient().String()
	w.keep(t, samID+".request", asking)
	request := "recipient: " + asking + "\n"

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() with Sam's request kept = %v, want encryption on", err)
	}

	if after := w.read(t, ".ledger/access/"+samID+".request"); after != request {
		t.Errorf("Sam's request after Enable() reads %q, want it as it was, %q: only a grant gives access", after, request)
	}
	if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access", samID)); !errors.Is(err, fs.ErrNotExist) || len(got.Kept) != 0 {
		t.Errorf("Enable() kept %v, and access/%s: %v; want no access file for Sam", got.Kept, samID, err)
	}
	if !slices.Equal(got.Wrote, []string{".ledger/access/" + leeID, ".ledger/.gitattributes", ".ledger.toml"}) {
		t.Errorf("Enable() wrote %q, want Lee's access file alone of .ledger/access", got.Wrote)
	}
}

func TestEnableAgainRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		kept    string // the file kept in .ledger/access, by name, for another key than lee
		want    string
		wantFix string
	}{
		{
			name:    "Lee's access file, for another key",
			kept:    leeID,
			want:    ".ledger/access/" + leeID + ", your access file, kept from when encryption was last on, is for another key than your key lee",
			wantFix: "name its key with --key, or take it out with git rm .ledger/access/" + leeID + ", then ledger encrypt on",
		},
		{
			name: "Lee's request",
			kept: leeID + ".request",
			want: ".ledger/access/" + leeID + ".request, your request for access, is kept from when encryption was last on, " +
				"and turning it on gives you an access file in its place",
			wantFix: "take it out with git rm .ledger/access/" + leeID + ".request, then ledger encrypt on",
		},
		{
			name: "a file named for a key",
			kept: "Lee",
			want: ".ledger/access/Lee names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request",
			wantFix: "take it out with git rm .ledger/access/Lee, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them; " +
				"then run the command again",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.turnedOff(t)
			w.newKey(t, "lee")
			kept := "recipient: " + newIdentity(t).Recipient().String() + "\n"
			writeFile(t, filepath.Join(w.root, ".ledger", "access", tt.kept), kept)

			_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

			fixer, ok := errors.AsType[interface {
				error
				Fix() string
			}](err)
			if !ok || err.Error() != tt.want || fixer.Fix() != tt.wantFix {
				t.Errorf("Enable() with %s kept = %v; want %q, fix %q", tt.name, err, tt.want, tt.wantFix)
			}
			if got := w.read(t, ".ledger/access/"+tt.kept); got != kept {
				t.Errorf("access/%s after Enable() refused reads %q, want it as it was", tt.kept, got)
			}
			if files, _ := os.ReadDir(filepath.Join(w.root, ".ledger", "access")); len(files) != 1 {
				t.Errorf("Enable() refused left %d files in .ledger/access, want the one kept alone", len(files))
			}
			if got := ran(w.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "add ") }) {
				t.Errorf("Enable() refused ran %q, want nothing staged", got)
			}
		})
	}
}

// TestEnableRefusesWhileTurningEncryptionOffIsntCommitted: turned on again
// before the off is committed, the record would keep HEAD's ciphertext,
// under the old project key, which the new access files don't lock.
func TestEnableRefusesWhileTurningEncryptionOffIsntCommitted(t *testing.T) {
	w := newWorld(t)
	w.turnedOff(t)
	lee := w.newKey(t, "lee")
	w.keep(t, leeID, lee.Recipient())
	w.git.Stdout(headCommit, "head\n").Tree("head", map[string]string{".ledger.toml": settingsText + "encrypt = true\n"})
	settingsBefore, accessBefore := w.read(t, ".ledger.toml"), w.read(t, ".ledger/access/"+leeID)

	_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

	fixer, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	want := "turning encryption off isn't committed: HEAD's .ledger.toml sets encrypt = true"
	wantFix := "commit what ledger encrypt off staged, then ledger encrypt on; or put encryption back as it was: " +
		"git restore --source=HEAD --staged --worktree .ledger/.gitattributes .ledger/access .ledger.toml && git add --renormalize .ledger"
	if !ok || err.Error() != want || fixer.Fix() != wantFix {
		t.Errorf("Enable() with the off staged, not committed = %v; want %q, fix %q", err, want, wantFix)
	}
	if got := w.read(t, ".ledger.toml"); got != settingsBefore {
		t.Errorf(".ledger.toml after Enable() refused reads %q, want it as it was", got)
	}
	if got := w.read(t, ".ledger/access/"+leeID); got != accessBefore {
		t.Errorf("Lee's access file after Enable() refused reads %q, want it as it was", got)
	}
	if got := ran(w.git); slices.ContainsFunc(got, func(c string) bool { return strings.HasPrefix(c, "add ") }) {
		t.Errorf("Enable() refused ran %q, want nothing staged", got)
	}
}

func TestEnableRefusesHEADsSettingsThatDontParse(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	w.git.Stdout(headCommit, "head\n").Tree("head", map[string]string{".ledger.toml": settingsText + "encrypt = true\nencrypt = true\n"})
	settingsBefore := w.read(t, ".ledger.toml")

	_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

	fixer, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	want := "HEAD's .ledger.toml doesn't parse, so whether turning encryption off is committed can't be told: "
	if !ok || !strings.HasPrefix(err.Error(), want) || fixer.Fix() != "commit .ledger.toml as it is on disk, then ledger encrypt on" {
		t.Errorf("Enable() with HEAD's settings that don't parse = %v; want %q, and the fix to commit them", err, want)
	}
	if got := w.read(t, ".ledger.toml"); got != settingsBefore {
		t.Errorf(".ledger.toml after Enable() refused reads %q, want it as it was", got)
	}
}

func TestEnableRefusesAFileGitTracksGoneFromDisk(t *testing.T) {
	w := newWorld(t)
	w.newKey(t, "lee")
	w.git.Stdout(listDeleted, ".ledger/now.md\x00.ledger/specs/old.md\x00")

	_, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))

	fixer, ok := errors.AsType[interface {
		error
		Fix() string
	}](err)
	want := "git tracks files of the record gone from disk, which staging .ledger/ again would stop at: .ledger/now.md, .ledger/specs/old.md"
	wantFix := "restore them with git restore .ledger/now.md .ledger/specs/old.md, or stage their removal with git rm .ledger/now.md .ledger/specs/old.md, then ledger encrypt on"
	if !ok || err.Error() != want || fixer.Fix() != wantFix {
		t.Errorf("Enable() with tracked files gone from disk = %v; want %q, fix %q", err, want, wantFix)
	}
	if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Enable() refused made .ledger/access: %v; want nothing written", err)
	}
}

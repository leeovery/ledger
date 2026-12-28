package claudehooks_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

func TestLogIn(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"a write to the log", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":"/work/shop/.ledger/record.jsonl","content":"{}"}}`, true},
		{"an edit of the log by a relative path", `{"cwd":"/work/shop","tool_name":"Edit","tool_input":{"file_path":".ledger/record.jsonl"}}`, true},
		{"a path read from a folder inside .ledger", `{"cwd":"/work/shop/.ledger/sessions","tool_name":"Edit","tool_input":{"file_path":"../record.jsonl"}}`, true},
		{"a path that only reaches the log once cleaned", `{"cwd":"/","tool_name":"MultiEdit","tool_input":{"file_path":"/work/shop/.ledger/sessions/../record.jsonl"}}`, true},
		{"a relative path with no folder given", `{"tool_name":"Write","tool_input":{"file_path":"./.ledger/record.jsonl"}}`, true},
		{"a notebook edit of the log", `{"cwd":"/work/shop","tool_name":"NotebookEdit","tool_input":{"notebook_path":"/work/shop/.ledger/record.jsonl"}}`, true},
		{"the log named in another case", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":"/work/shop/.Ledger/Record.JSONL"}}`, true},
		{"a write whose content holds a broken surrogate", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":".ledger/record.jsonl","content":"\ud800"}}`, true},
		{"a write whose content isn't UTF-8", "{\"cwd\":\"/work/shop\",\"tool_name\":\"Write\",\"tool_input\":{\"file_path\":\".ledger/record.jsonl\",\"content\":\"\xff\"}}", true},
		{"a name given twice", `{"cwd":"/work/shop","session_id":"a","session_id":"b","tool_name":"Write","tool_input":{"file_path":".ledger/record.jsonl"}}`, true},
		{"a session file", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":"/work/shop/.ledger/sessions/2026-12-11.md"}}`, false},
		{"a log of the same name elsewhere", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":"/work/shop/record.jsonl"}}`, false},
		{"a folder named like the log's", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":"/work/shop/.ledger/record.jsonl/x"}}`, false},
		{"a path that leaves .ledger once cleaned", `{"cwd":"/work/shop","tool_name":"Write","tool_input":{"file_path":".ledger/../record.jsonl"}}`, false},
		{"a tool with no file", `{"cwd":"/work/shop","tool_name":"Bash","tool_input":{"command":"ls"}}`, false},
		{"input that isn't JSON", `{"tool_input":`, false},
		{"a file path that isn't a string", `{"tool_input":{"file_path":7}}`, false},
		{"nothing at all", ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, got := claudehooks.LogIn([]byte(tt.input)); got != tt.want {
				t.Errorf("LogIn(%s) names a log: %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

const (
	locate     = "rev-parse --path-format=absolute --show-toplevel --git-common-dir"
	gitPaths   = "rev-parse --git-path rebase-merge --git-path rebase-apply"
	mergeHead  = "rev-parse --verify --quiet --end-of-options MERGE_HEAD^{commit}"
	pickHead   = "rev-parse --verify --quiet --end-of-options CHERRY_PICK_HEAD^{commit}"
	revertHead = "rev-parse --verify --quiet --end-of-options REVERT_HEAD^{commit}"
	unmerged   = "ls-files --unmerged --full-name -z -- :/"
	aCommit    = "bb3bce3357bc55e7968c8a9bfea672264f410c28\n"
)

// aDecision is a log line making the decision id.
func aDecision(id string) string {
	return `{"type":"decision","id":"` + id + `","date":"2026-12-01","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"keys","title":"t","text":"t"}` + "\n"
}

// guarded is a repository set up for Ledger, its log loading, its git faked
// with no rebase or merge under way, and a write to its log as the hook's
// input.
type guarded struct {
	root  string
	git   *gittest.Runner
	input []byte
}

func newGuarded(t *testing.T) guarded {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout(locate, root+"\n"+filepath.Join(root, ".git")+"\n").
		Stdout(gitPaths, ".git/rebase-merge\n.git/rebase-apply\n").
		Exit(mergeHead, 1).
		Exit(pickHead, 1).
		Exit(revertHead, 1).
		Stdout(unmerged, "")
	input := fmt.Sprintf(`{"cwd":%q,"tool_name":"Edit","tool_input":{"file_path":".ledger/record.jsonl"}}`, root)
	return guarded{root: root, git: fake, input: []byte(input)}
}

func (g guarded) blocks(t *testing.T) bool {
	t.Helper()
	return g.refusal(t) != nil
}

func (g guarded) refusal(t *testing.T) error {
	t.Helper()
	return claudehooks.Guard{Git: g.git, Format: record.Format}.Refusal(t.Context(), g.input)
}

func TestGuardBlocksAnEditOfALogThatLoads(t *testing.T) {
	g := newGuarded(t)

	if err := g.refusal(t); !errors.Is(err, claudehooks.ErrAddOnly) {
		t.Errorf("Refusal(an edit of the log, nothing under way) = %v, want %v", err, claudehooks.ErrAddOnly)
	}
	if ran := g.git.Ran(); len(ran) == 0 || ran[0].Dir != g.root {
		t.Errorf("Refusal() ran git %+v, want it run in the log's repository, %s", ran, g.root)
	}
}

func TestGuardLetsTheLogBeMendedByHand(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // written in the repository before the edit
		git   func(fake *gittest.Runner)
	}{
		{name: "a rebase stopped on a conflict", files: map[string]string{".git/rebase-merge/head-name": "refs/heads/feature\n"}},
		{name: "a rebase that applies patches", files: map[string]string{".git/rebase-apply/next": "1\n"}},
		{name: "a merge under way", git: func(fake *gittest.Runner) { fake.Stdout(mergeHead, aCommit) }},
		{name: "a cherry-pick under way", git: func(fake *gittest.Runner) { fake.Stdout(pickHead, aCommit) }},
		{name: "a revert under way", git: func(fake *gittest.Runner) { fake.Stdout(revertHead, aCommit) }},
		{name: "the log unmerged in the index, as a squash merge or a stash pop leaves it", git: func(fake *gittest.Runner) {
			fake.Stdout(unmerged, "100644 "+strings.TrimSuffix(aCommit, "\n")+" 2\t.ledger/record.jsonl\x00")
		}},
		{name: "a log that doesn't load", files: map[string]string{".ledger/record.jsonl": "<<<<<<< HEAD\n"}},
		{name: "a log holding two entries with one id, as two branches merged can", files: map[string]string{
			".ledger/record.jsonl": aDecision("D7k2mx") + strings.Replace(aDecision("D7k2mx"), `"title":"t"`, `"title":"the branch's"`, 1),
		}},
		{name: "settings that don't read", files: map[string]string{".ledger.toml": "format = 1\n"}},
		{name: "a folder in no repository", git: func(fake *gittest.Runner) {
			fake.Seed(locate, git.Result{Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, &gittest.ExitError{Code: 128})
		}},
		{name: "git failing to say whether a rebase is under way", git: func(fake *gittest.Runner) { fake.Exit(gitPaths, 128) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGuarded(t)
			for name, text := range tt.files {
				write(t, filepath.Join(g.root, name), text)
			}
			if tt.git != nil {
				tt.git(g.git)
			}

			if g.blocks(t) {
				t.Errorf("Refusal(an edit of the log, %s) = true, want the edit let through", tt.name)
			}
		})
	}
}

func TestGuardBlocksAnEditOfALogHoldingALineTwice(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), aDecision("D7k2mx")+aDecision("D7k2mx"))

	if !g.blocks(t) {
		t.Errorf("Refusal(an edit of a log holding one line twice) = false, want true: the line is one entry, and the log loads")
	}
}

func TestGuardBlocksAnEditOfALogOfANewerFormat(t *testing.T) {
	tests := []struct {
		name     string
		settings string
	}{
		{"its settings all ones this Ledger knows", "format = 11\n"},
		{"a setting only a newer Ledger knows", "format = 11\nlenses = [\"x\"]\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newGuarded(t)
			write(t, filepath.Join(g.root, ".ledger.toml"), tt.settings)
			write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), `{"type":"lens","id":"L1"}`+"\n")

			want := "the record is written only by ledger add, never by editing .ledger/record.jsonl, and it is format 11, newer than this Ledger, " +
				"which can't add to it: upgrade Ledger, then use ledger add"
			if err := g.refusal(t); err == nil || err.Error() != want {
				t.Errorf("Refusal(an edit of a format 11 log, %s) = %v, want %q: a newer record is taken as sound", tt.name, err, want)
			}
		})
	}
}

func TestGuardLetsANewerFormatsLogBeMendedDuringARebase(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger.toml"), "format = 11\n")
	write(t, filepath.Join(g.root, ".git", "rebase-merge", "head-name"), "refs/heads/feature\n")

	if g.blocks(t) {
		t.Errorf("Refusal(an edit of a format 11 log mid-rebase) = true, want it let through")
	}
}

func TestGuardBlocksTheLogWhereAnotherFileIsUnmerged(t *testing.T) {
	g := newGuarded(t)
	g.git.Stdout(unmerged, "100644 "+strings.TrimSuffix(aCommit, "\n")+" 2\t.ledger/product.md\x00")

	if !g.blocks(t) {
		t.Errorf("Refusal(an edit of the log, the product page unmerged) = false, want true")
	}
}

func TestGuardRunsNoGitForAFileThatIsntTheLog(t *testing.T) {
	g := newGuarded(t)
	g.input = []byte(`{"cwd":"/work/shop","tool_name":"Edit","tool_input":{"file_path":".ledger/product.md"}}`)

	if g.blocks(t) || len(g.git.Ran()) != 0 {
		t.Errorf("Refusal(an edit of a page) = true, or ran git %+v; want it let through, asking nothing", g.git.Ran())
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// machine opens what its ring opens: with no ring, nothing, as a machine
// with no key.
type machine struct{ ring crypt.Ring }

func (machine) OpenTree(_ context.Context, _ string, t git.Tree) (git.Tree, project.Lock, error) {
	return t, project.Lock{}, errors.New("a tree out of git was opened")
}

func (m machine) OpenFile(_ context.Context, path string, stored []byte) ([]byte, project.Lock, error) {
	opened, left, _ := m.ring.Opened(stored)
	return opened, project.Lock{File: path, Left: left}, nil
}

// refusalOn is the guard's refusal, on a machine whose keys open as m
// does, of an edit of a log in an encrypted record.
func (g guarded) refusalOn(t *testing.T, m machine) error {
	t.Helper()
	write(t, filepath.Join(g.root, ".ledger.toml"), "format = 10\nencrypt = true\n")
	guard := claudehooks.Guard{Git: g.git, Format: record.Format, Keys: func(project.Project) project.Opener { return m }}
	return guard.Refusal(t.Context(), g.input)
}

// lockedRefusal is the guard's refusal, on a machine with no key, of an
// edit of a log in an encrypted record.
func (g guarded) lockedRefusal(t *testing.T) error {
	t.Helper()
	return g.refusalOn(t, machine{})
}

// stored is a line in stored form under key 0badc0de.
const stored = "L1:0badc0de:AAAAAAAAAAAAAAAAAAAAAA\n"

func TestGuardBlocksAnEditOfALogLockedOnThisMachineSayingHowToGetAccess(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), stored)

	err := g.lockedRefusal(t)

	want := "the record is written only by ledger add, never by editing .ledger/record.jsonl, and the record is locked on this machine: " +
		".ledger/record.jsonl:1 is sealed with key 0badc0de, which no key here opens"
	locked, ok := errors.AsType[*claudehooks.LockedError](err)
	if !ok || err.Error() != want || locked.Fix() != "ledger join --name NAME asks for access, with your key or one it makes, for someone with access to grant; where you have access, or have asked, with a key on another machine, bring that key into this one's keys folder" {
		t.Errorf("Refusal(an edit of a locked log) = %v; want a *LockedError, %q, saying how to get access", err, want)
	}
}

func TestGuardBlocksAnEditOfAnOlderLogLockedOnThisMachineSayingItsMigrationWaits(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), stored)
	write(t, filepath.Join(g.root, ".ledger.toml"), "format = 6\nowner = \"Lee\"\nencrypt = true\n")
	guard := claudehooks.Guard{Git: g.git, Format: 7, Keys: func(project.Project) project.Opener { return machine{} }}

	err := guard.Refusal(t.Context(), g.input)

	locked, ok := errors.AsType[*claudehooks.LockedError](err)
	if want := (project.AccessFix{Older: true}).Fix(); !ok || locked.Fix() != want {
		t.Errorf("Refusal(an edit of a format 6 log locked here, by a Ledger writing format 7) = %v; want a *LockedError whose fix is %q", err, want)
	}
}

func TestGuardLetsAnEncryptedLogThatFailsForAnotherReasonBeMended(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), "<<<<<<< HEAD\n")

	if err := g.lockedRefusal(t); err != nil {
		t.Errorf("Refusal(an edit of an encrypted log that doesn't load, none of it sealed) = %v, want the edit let through", err)
	}
}

func TestGuardLetsALockedLogBeMendedDuringARebase(t *testing.T) {
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), stored)
	write(t, filepath.Join(g.root, ".git", "rebase-merge", "head-name"), "refs/heads/feature\n")

	if err := g.lockedRefusal(t); err != nil {
		t.Errorf("Refusal(an edit of a locked log mid-rebase) = %v, want the edit let through", err)
	}
}

func TestGuardBlocksAnEditOfALogLeftSealedUnderAKeyTheMachineHolds(t *testing.T) {
	k, err := crypt.NewKey(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal(crypt.File{Plain: []byte(aDecision("D1"))})
	if err != nil {
		t.Fatal(err)
	}
	g := newGuarded(t)
	write(t, filepath.Join(g.root, ".ledger", "record.jsonl"), string(sealed))

	if err := g.refusalOn(t, machine{ring: ring}); !errors.Is(err, claudehooks.ErrAddOnly) {
		t.Errorf("Refusal(an edit of a log the machine's keys open) = %v, want %v: it loads, so nothing is mended by hand", err, claudehooks.ErrAddOnly)
	}
}
